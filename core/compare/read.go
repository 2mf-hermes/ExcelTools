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
	src    Source
	sheet  string // resolved worksheet name
	width  int
	labels []string   // header text per column, as written in the sheet
	hcells []string   // canonical header key per column, for matching
	rows   [][]string // data rows, each exactly width long
	rowNo  []int      // worksheet row number of each data row
	header int        // 1-based worksheet row holding the header, 0 = none
}

type reader struct {
	books map[string]*excelize.File
}

func newReader() *reader {
	return &reader{books: map[string]*excelize.File{}}
}

func (r *reader) open(path string) (*excelize.File, error) {
	if f, ok := r.books[path]; ok {
		return f, nil
	}
	f, err := excelize.OpenFile(path)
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

// text returns the formatted value of a cell, the way Excel shows it, so a
// date reads as a date rather than as its serial number.
func (r *reader) text(src Source, sheet string, row, col int) (string, error) {
	f := r.books[src.Path]
	if f == nil {
		return "", fmt.Errorf("E_FORMAT: workbook is not open")
	}
	addr, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return "", err
	}
	return f.GetCellValue(sheet, addr)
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
			if firstErr == nil {
				firstErr = gerr
			}
		}
	}
	return nil, firstErr
}

// parse turns one worksheet into a grid.
func (r *reader) parse(f *excelize.File, src Source, sheet string, opts Options) (*grid, error) {
	raw, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("E_FORMAT: read %s: %s", sheet, shortErr(err))
	}
	if len(raw) > maxCompareRows {
		raw = raw[:maxCompareRows]
	}

	width := 0
	for _, row := range raw {
		if len(row) > width {
			width = len(row)
		}
	}
	if width > maxCompareCols {
		width = maxCompareCols
	}
	// A single stray cell far right would otherwise pad the table with empty
	// columns and inflate every later comparison.
	for width > 0 {
		empty := true
		for _, row := range raw {
			if width-1 < len(row) && strings.TrimSpace(row[width-1]) != "" {
				empty = false
				break
			}
		}
		if !empty {
			break
		}
		width--
	}
	if width == 0 || len(raw) == 0 {
		return nil, fmt.Errorf("E_EMPTY: %s / %s", filepath.Base(src.Path), sheet)
	}

	header := 0
	if opts.HeaderRows >= 1 {
		if opts.HeaderRows <= len(raw) {
			header = opts.HeaderRows
		}
	} else {
		for i, row := range raw {
			if rowHasAny(row) {
				header = i + 1
				break
			}
		}
	}

	g := &grid{src: src, sheet: sheet, width: width, header: header}
	g.labels = make([]string, width)
	if header > 0 {
		hrow := raw[header-1]
		for c := 0; c < width && c < len(hrow); c++ {
			g.labels[c] = strings.TrimSpace(hrow[c])
		}
	}

	start := header // 0-based index of the first data row
	for i := start; i < len(raw); i++ {
		row := make([]string, width)
		n := len(raw[i])
		if n > width {
			n = width
		}
		copy(row, raw[i][:n])
		if !rowHasAny(row) {
			continue
		}
		g.rows = append(g.rows, row)
		g.rowNo = append(g.rowNo, i+1)
	}
	if len(g.rows) == 0 {
		return nil, fmt.Errorf("E_EMPTY: %s / %s has no data rows", filepath.Base(src.Path), sheet)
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
		if count > 0 {
			key = fmt.Sprintf("%s#%d", key, count+1)
		}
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
