// Package compare finds differences between worksheets.
//
// A run takes two or more sources, each one a {workbook, worksheet} pair, so
// the same run can compare sheets inside one file or sheets spread over
// several files. Rows are paired by a key column, which keeps a row inserted
// in one file from shifting every later row into a false difference; pairing
// by row position stays available for tables without a stable key. Columns are
// paired by header name or by position.
//
// Every difference ends up in one table carrying the cell address in each
// source, so a reader can jump to the exact cell to fix.
package compare

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"ExcelTools/core/model"

	"github.com/xuri/excelize/v2"
)

const (
	// maxCompareCols guards against a stray cell far to the right turning a
	// small table into 16k empty columns.
	maxCompareCols = 256
	// maxCompareRows is a sanity ceiling for a single worksheet.
	maxCompareRows = 200000
)

// Source is one worksheet taking part in a comparison.
type Source struct {
	Path  string
	Sheet string
}

// ProgressFunc receives progress updates.
type ProgressFunc func(ev model.ProgressEvent)

// grid is the normalised content of one worksheet.
type grid struct {
	src       Source
	sheet     string // resolved worksheet name
	width     int
	labels    []string          // header text per column, as written in the sheet
	hcells    []string          // canonical header key per column, for matching
	rows      [][]string        // raw rows for keys and reporting
	formatted map[[2]int]string // only cells whose displayed value differs
	rowNo     []int             // worksheet row number of each data row
	header    int               // 1-based worksheet row holding the header, 0 = none
}

type reader struct {
	books            map[string]*excelize.File
	ctx              context.Context
	cells, textBytes int
}

func newReader() *reader {
	return &reader{ctx: context.Background(), books: map[string]*excelize.File{}}
}

func (r *reader) open(path string) (*excelize.File, error) {
	if f, ok := r.books[path]; ok {
		return f, nil
	}
	f, err := excelize.OpenFile(path, excelize.Options{UnzipSizeLimit: 512 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return nil, err
	}
	r.books[path] = f
	return f, nil
}

func (r *reader) closeAll() {
	for _, f := range r.books {
		_ = f.Close()
	}
}

// load reads one worksheet into a grid. An empty sheet name means "pick one":
// the first visible sheet that actually holds a table, so a cover sheet in
// front of the data does not stop a run.
func (r *reader) load(src Source, opts Options) (*grid, error) {
	f, err := r.open(src.Path)
	if err != nil {
		return nil, fmt.Errorf("E_FORMAT: open %s: %s", filepath.Base(src.Path), shortErr(err))
	}

	sheet := strings.TrimSpace(src.Sheet)
	if sheet != "" {
		if idx, ierr := f.GetSheetIndex(sheet); ierr != nil || idx < 0 {
			return nil, fmt.Errorf("E_NO_SHEET: %s / %s", filepath.Base(src.Path), sheet)
		}
		return r.parse(f, src, sheet, opts)
	}

	names := f.GetSheetList()
	if len(names) == 0 {
		return nil, fmt.Errorf("E_NO_SHEET: %s", filepath.Base(src.Path))
	}
	var firstErr error
	for _, visibleOnly := range []bool{true, false} {
		for _, name := range names {
			if vis, verr := f.GetSheetVisible(name); visibleOnly && (verr != nil || !vis) {
				continue
			}
			g, gerr := r.parse(f, src, name, opts)
			if gerr == nil {
				return g, nil
			}
			if !strings.HasPrefix(gerr.Error(), "E_EMPTY:") {
				return nil, gerr
			}
			if firstErr == nil {
				firstErr = gerr
			}
		}
	}
	return nil, firstErr
}

// parse turns one worksheet into a grid.
func (r *reader) parse(f *excelize.File, src Source, sheet string, opts Options) (*grid, error) {
	// Stop before building a dense rectangle. Count worksheet coordinates (including
	// gaps) for the row limit, but retain only non-empty rows.
	it, err := f.Rows(sheet)
	if err != nil {
		return nil, fmt.Errorf("E_FORMAT: read worksheet: %w", err)
	}
	defer it.Close()
	var raw [][]string
	var numbers []int
	width, header, line, bytes := 0, opts.HeaderRows, 0, 0
	for it.Next() {
		line++
		if line%256 == 0 {
			if err := ctxErr(r.ctx); err != nil {
				return nil, err
			}
		}
		row, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return nil, fmt.Errorf("E_FORMAT: row %d: %w", line, e)
		}
		if !rowHasAny(row) {
			continue
		}
		for len(row) > 0 && strings.TrimSpace(row[len(row)-1]) == "" {
			row = row[:len(row)-1]
		}
		if line > maxCompareRows || len(row) > maxCompareCols {
			return nil, fmt.Errorf("E_LIMIT: worksheet exceeds %d rows or %d columns", maxCompareRows, maxCompareCols)
		}
		if header == 0 {
			header = line
		}
		width = max(width, len(row))
		for _, s := range row {
			bytes += len(s)
		}
		if r.cells+(len(raw)+1)*width > 4000000 || r.textBytes+bytes > 128<<20 {
			return nil, fmt.Errorf("E_LIMIT: split input (4M cells or 128 MiB text per comparison)")
		}
		raw = append(raw, row)
		numbers = append(numbers, line)
	}
	if err := it.Error(); err != nil {
		return nil, fmt.Errorf("E_FORMAT: read worksheet: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("E_EMPTY: no data")
	}
	g := &grid{src: src, sheet: sheet, width: width, header: header}
	g.labels = make([]string, width)
	for i, row := range raw {
		if numbers[i] == header {
			for c, v := range row {
				g.labels[c] = strings.TrimSpace(v)
			}
		}
		if numbers[i] <= header {
			continue
		}
		if len(row) < width {
			row = append(row, make([]string, width-len(row))...)
		}
		g.rows = append(g.rows, row)
		g.rowNo = append(g.rowNo, numbers[i])
	}
	if len(g.rows) == 0 {
		return nil, fmt.Errorf("E_EMPTY: %s / %s has no data rows", filepath.Base(src.Path), sheet)
	}
	r.cells += len(raw) * width
	r.textBytes += bytes
	// A second streaming pass avoids loading the entire worksheet object graph
	// through random GetCellValue calls. Keep raw keys and raw report values.
	formatted, err := f.Rows(sheet)
	if err != nil {
		return nil, err
	}
	defer formatted.Close()
	g.formatted = make(map[[2]int]string)
	line = 0
	ri := 0
	for formatted.Next() {
		line++
		if line%256 == 0 {
			if err := ctxErr(r.ctx); err != nil {
				return nil, err
			}
		}
		row, e := formatted.Columns()
		if e != nil {
			return nil, fmt.Errorf("E_FORMAT: display row %d: %w", line, e)
		}
		if ri >= len(g.rows) || line != g.rowNo[ri] {
			continue
		}
		for c, rawValue := range g.rows[ri] {
			v := ""
			if c < len(row) {
				v = row[c]
			}
			if rawValue != v {
				r.textBytes += len(v) + 64
				if r.textBytes > 128<<20 {
					return nil, fmt.Errorf("E_LIMIT: split formatted data")
				}
				g.formatted[[2]int{ri, c}] = v
			}
		}
		ri++
	}
	if err := formatted.Error(); err != nil {
		return nil, err
	}
	if ri != len(g.rows) {
		return nil, fmt.Errorf("E_FORMAT: incomplete formatted rows")
	}
	return g, nil
}

func rowHasAny(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return true
		}
	}
	return false
}

// canonicalHeaders builds the match key of every column. Empty header cells
// fall back to their position, and duplicates get an occurrence suffix so a
// second "金額" column still maps to the right place.
func canonicalHeaders(labels []string, ignoreCase bool) []string {
	out := make([]string, len(labels))
	seen := map[string]int{}
	for i, label := range labels {
		key := foldText(label, ignoreCase)
		if key == "" {
			key = fmt.Sprintf("\x00c%d", i+1)
		}
		count := seen[key]
		seen[key] = count + 1
		// Prefix every occurrence, including the first. A literal x#2 can
		// never alias the second x, even after case folding.
		key = fmt.Sprintf("%d:%s", count, key)
		out[i] = key
	}
	return out
}

// foldText normalises a header or key for matching.
func foldText(s string, ignoreCase bool) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\u3000", " ")
	s = strings.TrimSpace(s)
	if ignoreCase {
		s = strings.ToLower(s)
	}
	return s
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 140 {
		return s[:137] + "..."
	}
	return s
}
