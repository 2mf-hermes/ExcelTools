package compare

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ExcelTools/core/model"

	"github.com/xuri/excelize/v2"
)

const (
	// KeyAuto pairs rows by a key column; KeyPosition pairs row N with row N.
	KeyAuto     = "auto"
	KeyPosition = "position"

	// ColByHeader pairs columns by header text; ColByPosition by position.
	ColByHeader   = "by-header"
	ColByPosition = "by-position"

	defaultMaxUIDiffs = 5000
	// maxReportDiffs caps the difference rows written to the report.
	maxReportDiffs = 200000
)

// Options configures a comparison run.
type Options struct {
	Sources    []Source
	KeyMode    string
	KeyColumns []int
	HeaderRows int
	// HeaderRowsPerSource pins the header row of each source; 0 means detect.
	// It wins over HeaderRows, which covers the case where every file uses the same row.
	HeaderRowsPerSource []int
	ColumnMode          string
	IgnoreCase          bool
	// KeepSpaces keeps leading/trailing spaces and repeated spaces. The
	// default folds them, because they are invisible and only add noise.
	KeepSpaces bool
	OutputPath string
	MaxUIDiffs int
}

// unified is one column of the comparison table, mapped to each source.
// A -1 column means that source does not have it.
type unified struct {
	header  string
	key     string
	cols    []int
	kind    model.CompareDiffKind
	sources []int
	isKey   bool
}

type plan struct {
	header      int
	headerRow   int
	keyCols     [][]int
	unified     []unified
	missingCols int
}

// Run compares the sources and, when OutputPath is set, writes the report.
func Run(ctx context.Context, opts Options, progress ProgressFunc) (*model.CompareResult, error) {
	started := time.Now()
	keyMode, colMode, err := normaliseModes(opts)
	if err != nil {
		return nil, err
	}
	if len(opts.Sources) < 2 {
		return nil, fmt.Errorf("E_EMPTY: pick at least two worksheets")
	}
	for _, s := range opts.Sources {
		if strings.TrimSpace(s.Path) == "" {
			return nil, fmt.Errorf("E_EMPTY: a source has no file")
		}
	}

	if len(opts.Sources) > 64 {
		return nil, fmt.Errorf("E_LIMIT: use at most 64 sources")
	}
	rd := newReader()
	rd.ctx = ctx
	defer rd.closeAll()

	grids := make([]*grid, len(opts.Sources))
	for i, src := range opts.Sources {
		if err := ctxErr(ctx); err != nil {
			return nil, err
		}
		emit(progress, "reading", i+1, len(opts.Sources), src.Sheet)
		per := opts
		if i < len(opts.HeaderRowsPerSource) && opts.HeaderRowsPerSource[i] > 0 {
			per.HeaderRows = opts.HeaderRowsPerSource[i]
		}
		g, err := rd.load(src, per)
		if err != nil {
			return nil, err
		}
		grids[i] = g
		if i+1 == len(grids) || opts.Sources[i+1].Path != src.Path {
			rd.closeAll()
			clear(rd.books)
		}
	}

	p := buildPlan(grids, opts, colMode)
	keyCols, keyColErr := resolveKeys(grids, p, opts, keyMode)
	if keyColErr != nil && len(opts.KeyColumns) > 0 {
		return nil, keyColErr
	}
	if keyColErr != nil {
		// No usable key anywhere: fall back to row positions so the run still
		// produces a comparison instead of failing.
		keyMode = KeyPosition
		keyCols = positionKeys(len(grids))
	}
	p.keyCols = keyCols
	p = withKeyFirst(p)

	labels := sourceLabels(grids, p)
	emit(progress, "comparing", len(grids), len(grids), "")

	keys := rowKeys(grids, p, opts, keyMode)

	rowIndex := map[string]int{}
	rowKeyList := make([]string, 0, 256)
	rowRefs := make([]int, 0, 256)
	rowIn := make([][]int, 0, 256)
	for si, g := range grids {
		for ri := range g.rows {
			k := keys(si, g, ri)
			slot, ok := rowIndex[k]
			if !ok {
				if len(rowKeyList) >= 4000000/len(grids) {
					return nil, fmt.Errorf("E_LIMIT: split row groups")
				}
				slot = len(rowKeyList)
				rowIndex[k] = slot
				rowKeyList = append(rowKeyList, k)
				rowRefs = append(rowRefs, si)
				rowIn = append(rowIn, newIntRow(len(grids)))
			}
			rowIn[slot][si] = ri
		}
	}
	totalRows := len(rowKeyList)

	res := &model.CompareResult{
		Success:    true,
		KeyMode:    keyMode,
		ColumnMode: colMode,
		HeaderRows: p.headerRow,
		TotalRows:  totalRows,
		TotalCols:  len(p.unified),
	}
	res.KeyColumn = 0
	if keyMode == KeyAuto && len(keyCols) > 0 && len(keyCols[0]) > 0 {
		res.KeyColumn = keyCols[0][0]
		res.KeyHeader = keyHeader(p, grids, keyMode)
	}
	res.MissingCols = p.missingCols
	srcDiffs := make([]int, len(grids))

	limit := opts.MaxUIDiffs
	if limit <= 0 {
		limit = defaultMaxUIDiffs
	}
	diffs := make([]model.CompareDiff, 0, min(limit, 64))
	var reportDiffs []model.CompareDiff
	previewBytes, reportBytes := 0, 0
	addDiff := func(d model.CompareDiff) {
		res.DiffCount++
		size := 128 + 64*len(grids) + len(d.RowLabel) + len(d.Column)
		for i, v := range d.Values {
			size += len(v) + len(d.Cells[i])
		}
		if len(diffs) < limit && previewBytes+size <= 4<<20 {
			diffs = append(diffs, d)
			previewBytes += size
		} else {
			limit = len(diffs)
		}
		if opts.OutputPath != "" {
			if len(reportDiffs) < maxReportDiffs && reportBytes+size <= 96<<20 && !res.Truncated {
				reportDiffs = append(reportDiffs, d)
				reportBytes += size
			} else {
				res.Truncated = true
			}
		}
		for _, si := range involvedSources(d) {
			srcDiffs[si]++
		}
	}

	// Column-level differences are reported once, independent of rows.
	for _, u := range p.unified {
		if u.kind != model.DiffMissingCol {
			continue
		}
		d := model.CompareDiff{
			Kind:     model.DiffMissingCol,
			RowNo:    p.headerRow,
			RowLabel: u.header,
			Column:   u.header,
			Values:   make([]string, len(grids)),
			Cells:    make([]string, len(grids)),
			Present:  make([]bool, len(grids)),
		}
		for si := range grids {
			d.Cells[si] = headerCell(grids[si].sheet, u.cols[si], p.headerRow, grids[si].header)
			if u.cols[si] >= 0 {
				d.Present[si] = true
			}
		}
		addDiff(d)
	}

	sameRows := 0
	missingRows := 0
	diffRowSlots := map[int]bool{}
	for slot := range rowIn {
		if slot&1023 == 0 {
			if err := ctxErr(ctx); err != nil {
				return nil, err
			}
			emit(progress, "comparing", slot, len(rowIn), "")
		}
		ins := rowIn[slot]
		rowLabel := rowLabelOf(rowKeyList[slot], rowIn[slot], p, grids, opts, keyMode)
		refSlot := firstPresent(ins)
		refRowNo := grids[refSlot].rowNo[ins[refSlot]]

		if !allPresent(ins) {
			d := model.CompareDiff{
				Kind:     model.DiffMissingRow,
				RowNo:    refRowNo,
				RowLabel: rowLabel,
				Column:   keyHeader(p, grids, keyMode),
				Values:   make([]string, len(grids)),
				Cells:    make([]string, len(grids)),
				Present:  make([]bool, len(grids)),
			}
			for si, ri := range ins {
				if ri < 0 {
					continue
				}
				d.Present[si] = true
				d.Values[si] = rowLabel
				if keyMode == KeyAuto && keyColOf(p.keyCols, si) > 0 {
					d.Cells[si] = cellRef(grids[si].sheet, keyColOf(p.keyCols, si), grids[si].rowNo[ri])
				} else {
					d.Cells[si] = fmt.Sprintf("%s!A%d", grids[si].sheet, grids[si].rowNo[ri])
				}
			}
			addDiff(d)
			missingRows++
			diffRowSlots[slot] = true
			continue
		}

		rowDiff := false
		for _, u := range p.unified {
			if u.kind != model.DiffValue || u.isKey {
				continue
			}
			first := u.sources[0]
			want := valueAt(grids[first], ins[first], u.cols[first], opts)
			res.CellsCompared++
			differs := false
			for _, si := range u.sources[1:] {
				got := valueAt(grids[si], ins[si], u.cols[si], opts)
				if got != want {
					differs = true
					break
				}
			}
			if !differs {
				continue
			}
			res.DiffCells++
			rowDiff = true
			d := model.CompareDiff{
				Kind:     model.DiffValue,
				RowNo:    refRowNo,
				RowLabel: rowLabel,
				Column:   u.header,
				Values:   make([]string, len(grids)),
				Cells:    make([]string, len(grids)),
				Present:  make([]bool, len(grids)),
			}
			for si := range grids {
				if u.cols[si] < 0 {
					continue
				}
				d.Present[si] = true
				d.Values[si] = displayValue(grids[si].rows[ins[si]][u.cols[si]-1])
				d.Cells[si] = cellRef(grids[si].sheet, u.cols[si], grids[si].rowNo[ins[si]])
			}
			addDiff(d)
		}
		if rowDiff {
			diffRowSlots[slot] = true
			continue
		}
		sameRows++
	}

	res.SameRows = sameRows
	res.DiffRows = len(diffRowSlots)
	res.MissingRows = missingRows
	res.DurationMs = time.Since(started).Milliseconds()

	for i, g := range grids {
		rep := model.CompareSourceReport{
			Alias:     labels[i],
			File:      g.src.Path,
			Sheet:     g.sheet,
			Rows:      len(g.rows),
			Cols:      g.width,
			Header:    g.header,
			KeyColumn: keyColOf(p.keyCols, i),
			DiffCount: srcDiffs[i],
		}
		for c := 0; c < g.width; c++ {
			letter, _ := excelize.ColumnNumberToName(c + 1)
			rep.Columns = append(rep.Columns, model.CompareColumnReport{
				Header: g.labels[c],
				Index:  c + 1,
				Letter: letter,
			})
		}
		res.Sources = append(res.Sources, rep)
	}

	emit(progress, "writing", 1, 1, opts.OutputPath)
	if opts.OutputPath != "" {
		rep := &reportData{
			res:      res,
			plan:     p,
			grids:    grids,
			rowIn:    rowIn,
			rowKeys:  rowKeyList,
			rowRefs:  rowRefs,
			labels:   labels,
			diffs:    reportDiffs,
			diffRows: diffRowSlots,
			reader:   rd,
			opts:     opts,
		}
		if err := writeReport(ctx, opts.OutputPath, rep); err != nil {
			return nil, err
		}
		res.OutputPath = opts.OutputPath
	}

	res.Truncated = res.Truncated || len(diffs) < res.DiffCount
	res.Diffs = diffs
	res.DurationMs = time.Since(started).Milliseconds()
	emit(progress, "done", 1, 1, "")
	return res, nil
}

func normaliseModes(opts Options) (string, string, error) {
	keyMode := strings.TrimSpace(opts.KeyMode)
	if keyMode == "" {
		keyMode = KeyAuto
	}
	if keyMode != KeyAuto && keyMode != KeyPosition {
		return "", "", fmt.Errorf("E_INTERNAL: unknown key mode %q", opts.KeyMode)
	}
	colMode := strings.TrimSpace(opts.ColumnMode)
	if colMode == "" {
		colMode = ColByHeader
	}
	if colMode != ColByHeader && colMode != ColByPosition {
		return "", "", fmt.Errorf("E_INTERNAL: unknown column mode %q", opts.ColumnMode)
	}
	return keyMode, colMode, nil
}

func buildPlan(grids []*grid, opts Options, colMode string) *plan {
	p := &plan{keyCols: make([][]int, len(grids))}
	// Every source may sit on a different header row; the report shows the
	// first one that has a header.
	p.headerRow = grids[0].header
	for _, g := range grids {
		if g.header > 0 {
			p.headerRow = g.header
			break
		}
	}
	p.header = p.headerRow

	if colMode == ColByPosition {
		width := 0
		for _, g := range grids {
			if g.width > width {
				width = g.width
			}
		}
		for c := 0; c < width; c++ {
			u := unified{header: fmt.Sprintf("%d", c+1), key: fmt.Sprintf("\x00c%d", c+1), kind: model.DiffValue}
			for si, g := range grids {
				if c < g.width {
					u.cols = append(u.cols, c+1)
					u.sources = append(u.sources, si)
					if c < len(g.labels) && g.labels[c] != "" && u.header == fmt.Sprintf("%d", c+1) {
						u.header = g.labels[c]
					}
				} else {
					u.cols = append(u.cols, -1)
				}
			}
			if len(u.sources) < len(grids) {
				u.kind = model.DiffMissingCol
				p.missingCols++
			}
			p.unified = append(p.unified, u)
		}
		return p
	}

	// By header: the reference column order wins, extra columns follow in the
	// order they first appear in a later source.
	index := map[string]int{}
	for si, g := range grids {
		hc := canonicalHeaders(g.labels, opts.IgnoreCase)
		g.hcells = hc
		for c, key := range hc {
			pos, ok := index[key]
			if !ok {
				pos = len(p.unified)
				index[key] = pos
				label := g.labels[c]
				if label == "" {
					label = fmt.Sprintf("第 %d 欄", c+1)
				}
				p.unified = append(p.unified, unified{
					header: label,
					key:    key,
					cols:   make([]int, len(grids)),
					kind:   model.DiffValue,
				})
				for k := range p.unified[pos].cols {
					p.unified[pos].cols[k] = -1
				}
			}
			p.unified[pos].cols[si] = c + 1
			p.unified[pos].sources = append(p.unified[pos].sources, si)
		}
	}
	for i := range p.unified {
		if len(p.unified[i].sources) < len(grids) {
			p.unified[i].kind = model.DiffMissingCol
			p.missingCols++
		}
	}
	return p
}

// withKeyFirst moves the key column to the front so the comparison table reads
// key, then the remaining columns.
func withKeyFirst(p *plan) *plan {
	if len(p.keyCols) == 0 || len(p.keyCols[0]) == 0 {
		return p
	}
	kc := p.keyCols[0][0]
	for i := range p.unified {
		if p.unified[i].cols[0] == kc {
			u := p.unified[i]
			u.isKey = true
			out := []unified{u}
			out = append(out, p.unified[:i]...)
			out = append(out, p.unified[i+1:]...)
			p.unified = out
			return p
		}
	}
	return p
}

func resolveKeys(grids []*grid, p *plan, opts Options, keyMode string) ([][]int, error) {
	if keyMode == KeyPosition {
		return positionKeys(len(grids)), nil
	}
	if len(opts.KeyColumns) > 0 {
		out := make([][]int, len(grids))
		for si, g := range grids {
			for _, c := range opts.KeyColumns {
				if c >= 1 && c <= g.width {
					out[si] = append(out[si], c)
				}
			}
			if len(out[si]) == 0 {
				return nil, fmt.Errorf("E_KEY: key column %v not found in %s", opts.KeyColumns, g.sheet)
			}
		}
		return out, nil
	}

	// Auto: the first column, in comparison order, that is unique and never
	// empty in every source that has it. Working on the unified columns means
	// a reordered sheet still yields the same key as its neighbour.
	for _, u := range p.unified {
		if u.kind == model.DiffMissingCol {
			continue
		}
		out := make([][]int, len(grids))
		ok := true
		for si, g := range grids {
			if u.cols[si] < 1 || u.cols[si] > g.width || !columnIsKey(g, u.cols[si], opts) {
				ok = false
				break
			}
			out[si] = []int{u.cols[si]}
		}
		if ok {
			return out, nil
		}
	}
	return nil, fmt.Errorf("E_KEY: no column has unique values in every source")
}

func columnIsKey(g *grid, col int, opts Options) bool {
	if len(g.rows) == 0 {
		return false
	}
	seen := make(map[string]struct{}, min(1024, len(g.rows)))
	for _, row := range g.rows {
		v := strings.TrimSpace(row[col-1])
		if v == "" {
			return false
		}
		if opts.IgnoreCase {
			v = strings.ToLower(v)
		}
		if _, dup := seen[v]; dup {
			return false
		}
		seen[v] = struct{}{}
	}
	return true
}

func positionKeys(n int) [][]int {
	out := make([][]int, n)
	for i := range out {
		out[i] = []int{0}
	}
	return out
}

// rowKeys returns the function that pairs rows across sources.
func rowKeys(grids []*grid, p *plan, opts Options, keyMode string) func(si int, g *grid, ri int) string {
	if keyMode == KeyPosition {
		return func(_ int, _ *grid, ri int) string { return fmt.Sprintf("\x00r%d", ri) }
	}
	return func(si int, g *grid, ri int) string {
		row := g.rows[ri]
		parts := make([]string, 0, len(p.keyCols[si]))
		for _, c := range p.keyCols[si] {
			v := strings.TrimSpace(row[c-1])
			if opts.IgnoreCase {
				v = strings.ToLower(v)
			}
			parts = append(parts, v)
		}
		return strings.Join(parts, "\x1f")
	}
}

func rowLabelOf(key string, ins []int, p *plan, grids []*grid, opts Options, keyMode string) string {
	if keyMode == KeyPosition {
		return fmt.Sprintf("%d", ins[firstPresent(ins)]+1)
	}
	return strings.ReplaceAll(key, "\x1f", " / ")
}

func keyHeader(p *plan, grids []*grid, keyMode string) string {
	if keyMode == KeyPosition || len(p.keyCols) == 0 || len(p.keyCols[0]) == 0 {
		return "Row"
	}
	i := keyIndexOf(p, p.keyCols[0][0])
	if i >= 0 && p.unified[i].header != "" {
		return p.unified[i].header
	}
	return fmt.Sprintf("第 %d 欄", p.keyCols[0][0])
}

func keyIndexOf(p *plan, col int) int {
	for i := range p.unified {
		if p.unified[i].cols[0] == col {
			return i
		}
	}
	return -1
}

func keyColOf(keys [][]int, si int) int {
	if si >= len(keys) || len(keys[si]) == 0 {
		return 0
	}
	return keys[si][0]
}

// valueAt returns the comparison form of a cell.
func valueAt(g *grid, ri, col int, opts Options) string {
	v, ok := g.formatted[[2]int{ri, col - 1}]
	if !ok {
		v = g.rows[ri][col-1]
	}
	return normaliseValue(v, opts)
}

// normaliseValue folds differences that are not meaningful to a reader.
func normaliseValue(v string, opts Options) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	if !opts.KeepSpaces {
		v = strings.TrimSpace(v)
		for strings.Contains(v, "  ") {
			v = strings.ReplaceAll(v, "  ", " ")
		}
	}
	if opts.IgnoreCase {
		v = strings.ToLower(v)
	}
	return v
}

// displayValue keeps the cell as the user typed it for the report, but makes a
// whitespace-only cell, which would otherwise read as an empty string, visible.
func displayValue(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\u00a0", " ")
	if v != "" && strings.TrimSpace(v) == "" {
		return "（空白）"
	}
	return v
}

func sourceLabels(grids []*grid, p *plan) []string {
	labels := make([]string, len(grids))
	count := map[string]int{}
	for i, g := range grids {
		label := g.sheet
		count[label]++
		if dups := count[label]; dups > 1 {
			label = fmt.Sprintf("%s (%d)", label, dups)
		}
		labels[i] = label
	}
	return labels
}

func involvedSources(d model.CompareDiff) []int {
	out := make([]int, 0, len(d.Present))
	for i, ok := range d.Present {
		if ok {
			out = append(out, i)
		}
	}
	return out
}

func allPresent(ins []int) bool {
	for _, v := range ins {
		if v < 0 {
			return false
		}
	}
	return true
}

func firstPresent(ins []int) int {
	for i, v := range ins {
		if v >= 0 {
			return i
		}
	}
	return 0
}

func newIntRow(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	return out
}

func cellRef(sheet string, col, row int) string {
	name, _ := excelize.CoordinatesToCellName(col, row)
	return sheet + "!" + name
}

func headerCell(sheet string, col, headerRow, ownHeader int) string {
	if col < 0 {
		return ""
	}
	if ownHeader < 1 {
		ownHeader = headerRow
	}
	name, _ := excelize.CoordinatesToCellName(col, ownHeader)
	if name == "" {
		return sheet
	}
	return sheet + "!" + name
}

func ctxErr(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("E_CANCEL: cancelled")
	}
	return nil
}

func emit(progress ProgressFunc, phase string, cur, total int, label string) {
	if progress == nil {
		return
	}
	pct := 0
	if total > 0 {
		pct = cur * 100 / total
	}
	if pct > 100 {
		pct = 100
	}
	progress(model.ProgressEvent{Phase: phase, Current: cur, Total: total, Label: label, Percent: pct})
}
