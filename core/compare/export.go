package compare

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"ExcelTools/core/model"
	"ExcelTools/platform/fs"

	"github.com/xuri/excelize/v2"
)

// reportData is everything the report writer needs after a run.
type reportData struct {
	res      *model.CompareResult
	plan     *plan
	grids    []*grid
	rowIn    [][]int
	rowKeys  []string
	rowRefs  []int
	labels   []string
	diffs    []model.CompareDiff
	diffRows map[int]bool
	reader   *reader
	opts     Options
}

const (
	sheetSummary = "比對摘要"
	sheetDetail  = "差異明細"
	sheetMap     = "欄位對應"
)

// writeReport builds the report workbook and moves it into place atomically.
func writeReport(ctx context.Context, path string, rd *reportData) error {
	if err := ctxErr(ctx); err != nil {
		return err
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	first := f.GetSheetName(0)
	if err := f.SetSheetName(first, sheetSummary); err != nil {
		return fmt.Errorf("E_INTERNAL: rename sheet: %s", shortErr(err))
	}
	if err := writeSummary(f, rd); err != nil {
		return err
	}
	if err := writeDetails(f, rd); err != nil {
		return err
	}
	if err := writeColumnMap(f, rd); err != nil {
		return err
	}
	f.SetActiveSheet(0)

	dir := filepath.Dir(path)
	tmp, err := fs.TempPathIn(dir, "exceltools-compare-*.xlsx")
	if err != nil {
		return fmt.Errorf("E_PERM: create temp: %s", shortErr(err))
	}
	if err := f.SaveAs(tmp); err != nil {
		_ = fs.RemoveIfExists(tmp)
		return fmt.Errorf("E_PERM: save report: %s", shortErr(err))
	}
	if err := ctxErr(ctx); err != nil {
		_ = fs.RemoveIfExists(tmp)
		return err
	}
	if err := fs.RenameOver(tmp, path); err != nil {
		_ = fs.RemoveIfExists(tmp)
		return fmt.Errorf("E_PERM: finalize report: %s", shortErr(err))
	}
	return nil
}

type styleSet struct {
	title   int
	section int
	head    int
	label   int
	warn    int
	diff    int
	border  int
}

func buildStyles(f *excelize.File) styleSet {
	mk := func(s *excelize.Style) int {
		id, err := f.NewStyle(s)
		if err != nil {
			return 0
		}
		return id
	}
	thin := []excelize.Border{
		{Type: "left", Color: "#D9D9D9", Style: 1},
		{Type: "right", Color: "#D9D9D9", Style: 1},
		{Type: "top", Color: "#D9D9D9", Style: 1},
		{Type: "bottom", Color: "#D9D9D9", Style: 1},
	}
	return styleSet{
		title: mk(&excelize.Style{
			Font: &excelize.Font{Bold: true, Size: 15, Color: "#1F3864"},
		}),
		section: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#2F5597"}},
			Alignment: &excelize.Alignment{Vertical: "center"},
		}),
		head: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#1F4E79"}},
			Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
			Border:    thin,
		}),
		label: mk(&excelize.Style{
			Font: &excelize.Font{Bold: true},
		}),
		warn: mk(&excelize.Style{
			Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#FFF2CC"}},
			Border: thin,
		}),
		diff: mk(&excelize.Style{
			Font:   &excelize.Font{Color: "#C00000"},
			Border: thin,
		}),
		border: mk(&excelize.Style{Border: thin}),
	}
}

func writeSummary(f *excelize.File, rd *reportData) error {
	st := buildStyles(f)
	rows := [][]interface{}{}

	add := func(vals ...interface{}) { rows = append(rows, vals) }
	blank := func() { rows = append(rows, []interface{}{}) }

	add("資料比對報告")
	blank()
	add("產出時間", time.Now().Format("2006-01-02 15:04:05"))
	add("耗時", fmt.Sprintf("%.1f 秒", float64(rd.res.DurationMs)/1000))
	blank()

	add("比對來源")
	headRow := len(rows) + 1
	add("代號", "檔案", "工作表", "資料列", "欄位數", "標題列")
	for _, s := range rd.res.Sources {
		add(s.Alias, filepath.Base(s.File), s.Sheet, s.Rows, s.Cols, colLabel(s.Header))
	}
	blank()

	add("比對設定")
	keyMode := "主鍵欄"
	if rd.res.KeyMode == KeyPosition {
		keyMode = "列位置"
	}
	add("列配對方式", keyMode)
	if rd.res.KeyMode == KeyAuto {
		name := rd.res.KeyHeader
		if name == "" {
			name = fmt.Sprintf("第 %d 欄", rd.res.KeyColumn)
		}
		add("主鍵欄", fmt.Sprintf("%s（%s）", name, colLabel(rd.res.KeyColumn)))
	}
	colMode := "依欄名"
	if rd.res.ColumnMode == ColByPosition {
		colMode = "依位置"
	}
	add("欄位對應方式", colMode)
	add("忽略大小寫", yesNo(rd.opts.IgnoreCase))
	add("忽略前後空白", yesNo(!rd.opts.KeepSpaces))
	blank()

	add("比對結果")
	add("資料列合計", rd.res.TotalRows)
	add("完全相同", rd.res.SameRows)
	add("有差異", rd.res.DiffRows)
	add("列缺漏", rd.res.MissingRows)
	add("欄位缺漏", rd.res.MissingCols)
	add("比對儲存格", rd.res.CellsCompared)
	add("差異儲存格", rd.res.DiffCells)
	blank()
	if rd.res.Truncated {
		add("注意", fmt.Sprintf("差異過多，明細僅列出前 %d 筆；可縮小範圍或先修正主要差異後再比對一次。", len(rd.diffs)))
		blank()
	}
	add("說明", "「差異明細」每一列代表一處不同；「位置」欄指出各來源的活頁簿儲存格，可直接前往修改。")

	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(sheetSummary, cell, &row); err != nil {
			return fmt.Errorf("E_PERM: write summary: %s", shortErr(err))
		}
	}

	// Title and the section banners.
	_ = f.SetCellStyle(sheetSummary, "A1", "A1", st.title)
	for _, at := range sectionRows(rows) {
		ref := fmt.Sprintf("A%d:F%d", at, at)
		_ = f.SetCellStyle(sheetSummary, ref, ref, st.section)
	}
	_ = f.MergeCell(sheetSummary, "A1", "F1")
	_ = f.SetRowHeight(sheetSummary, 1, 26)
	_ = f.SetColWidth(sheetSummary, "A", "A", 18)
	_ = f.SetColWidth(sheetSummary, "B", "B", 42)
	_ = f.SetColWidth(sheetSummary, "C", "C", 18)
	_ = f.SetColWidth(sheetSummary, "D", "F", 12)
	// Header row of the source table, two lines below its banner.
	_ = f.SetCellStyle(sheetSummary, fmt.Sprintf("A%d:F%d", headRow, headRow), fmt.Sprintf("A%d:F%d", headRow, headRow), st.head)
	for r := headRow + 1; r <= headRow+len(rd.res.Sources); r++ {
		_ = f.SetCellStyle(sheetSummary, fmt.Sprintf("A%d:F%d", r, r), fmt.Sprintf("A%d:F%d", r, r), st.border)
	}
	return nil
}

// sectionRows finds the banner rows: a populated cell whose next row is a
// table header, plus the fixed titles.
func sectionRows(rows [][]interface{}) []int {
	var out []int
	for i, row := range rows {
		if len(row) != 1 {
			continue
		}
		text, ok := row[0].(string)
		if !ok {
			continue
		}
		switch text {
		case "比對來源", "比對設定", "比對結果":
			out = append(out, i+1)
		}
	}
	return out
}

func writeDetails(f *excelize.File, rd *reportData) error {
	if _, err := f.NewSheet(sheetDetail); err != nil {
		return fmt.Errorf("E_INTERNAL: add sheet: %s", shortErr(err))
	}
	st := buildStyles(f)
	n := len(rd.grids)

	header := []interface{}{"#", "差異類型", "列號", "列", "欄位"}
	for _, s := range rd.res.Sources {
		header = append(header, s.Alias)
	}
	for _, s := range rd.res.Sources {
		header = append(header, s.Alias+" 位置")
	}
	if err := f.SetSheetRow(sheetDetail, "A1", &header); err != nil {
		return fmt.Errorf("E_PERM: write header: %s", shortErr(err))
	}
	lastCol, _ := excelize.ColumnNumberToName(len(header))
	_ = f.SetCellStyle(sheetDetail, "A1", lastCol+"1", st.head)
	_ = f.SetRowHeight(sheetDetail, 1, 30)

	for i, d := range rd.diffs {
		row := make([]interface{}, 0, len(header))
		row = append(row, i+1, kindLabel(d.Kind), rowNoOrBlank(d), d.RowLabel, d.Column)
		for si := 0; si < n; si++ {
			if si < len(d.Values) && d.Present != nil && si < len(d.Present) && d.Present[si] {
				row = append(row, d.Values[si])
				continue
			}
			row = append(row, "—")
		}
		for si := 0; si < n; si++ {
			if si < len(d.Cells) {
				row = append(row, d.Cells[si])
				continue
			}
			row = append(row, "")
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow(sheetDetail, cell, &row); err != nil {
			return fmt.Errorf("E_PERM: write detail: %s", shortErr(err))
		}
		style := st.border
		if d.Kind != model.DiffValue {
			style = st.warn
		}
		_ = f.SetCellStyle(sheetDetail, fmt.Sprintf("A%d:%s%d", i+2, lastCol, i+2), fmt.Sprintf("A%d:%s%d", i+2, lastCol, i+2), style)
	}

	if err := f.SetPanes(sheetDetail, &excelize.Panes{
		Freeze: true, Split: true, XSplit: 1, YSplit: 1, TopLeftCell: "B2", ActivePane: "bottomRight",
	}); err != nil {
		return fmt.Errorf("E_INTERNAL: freeze: %s", shortErr(err))
	}
	_ = f.AutoFilter(sheetDetail, fmt.Sprintf("A1:%s1", lastCol), nil)
	_ = f.SetColWidth(sheetDetail, "A", "A", 6)
	_ = f.SetColWidth(sheetDetail, "B", "B", 11)
	_ = f.SetColWidth(sheetDetail, "C", "C", 7)
	_ = f.SetColWidth(sheetDetail, "D", "E", 20)
	for i := 0; i < n*2; i++ {
		col, _ := excelize.ColumnNumberToName(6 + i)
		_ = f.SetColWidth(sheetDetail, col, col, 22)
	}
	return nil
}

func writeColumnMap(f *excelize.File, rd *reportData) error {
	if _, err := f.NewSheet(sheetMap); err != nil {
		return fmt.Errorf("E_INTERNAL: add sheet: %s", shortErr(err))
	}
	st := buildStyles(f)
	n := len(rd.grids)
	header := []interface{}{"比對表欄位"}
	for _, s := range rd.res.Sources {
		header = append(header, s.Alias+" 欄名", s.Alias+" 位置")
	}
	if err := f.SetSheetRow(sheetMap, "A1", &header); err != nil {
		return fmt.Errorf("E_PERM: write header: %s", shortErr(err))
	}
	lastCol, _ := excelize.ColumnNumberToName(len(header))
	_ = f.SetCellStyle(sheetMap, "A1", lastCol+"1", st.head)

	for i, u := range rd.plan.unified {
		row := []interface{}{u.header}
		for si := 0; si < n; si++ {
			if si < len(u.cols) && u.cols[si] > 0 {
				name := ""
				if u.cols[si]-1 < len(rd.grids[si].labels) {
					name = rd.grids[si].labels[u.cols[si]-1]
				}
				if name == "" {
					name = "（無標題）"
				}
				row = append(row, name, colLabel(u.cols[si]))
				continue
			}
			row = append(row, "（缺）", "")
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow(sheetMap, cell, &row); err != nil {
			return fmt.Errorf("E_PERM: write column map: %s", shortErr(err))
		}
	}
	_ = f.SetPanes(sheetMap, &excelize.Panes{Freeze: true, Split: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	_ = f.SetColWidth(sheetMap, "A", "A", 26)
	for i := 0; i < n*2; i++ {
		col, _ := excelize.ColumnNumberToName(2 + i)
		_ = f.SetColWidth(sheetMap, col, col, 18)
	}
	return nil
}

func kindLabel(k model.CompareDiffKind) string {
	switch k {
	case model.DiffMissingRow:
		return "列缺漏"
	case model.DiffMissingCol:
		return "欄位缺漏"
	default:
		return "值不同"
	}
}

func rowNoOrBlank(d model.CompareDiff) interface{} {
	if d.RowNo <= 0 {
		return ""
	}
	return d.RowNo
}

func colLabel(n int) string {
	if n <= 0 {
		return ""
	}
	name, _ := excelize.ColumnNumberToName(n)
	return name
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

var _ = strings.TrimSpace
