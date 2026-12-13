package compare

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ExcelTools/core/model"

	"github.com/xuri/excelize/v2"
)

// book writes a workbook with the sheets given, in order.
func book(t *testing.T, path string, order []string, sheets map[string][][]interface{}) {
	t.Helper()
	f := excelize.NewFile()
	for i, name := range order {
		if i == 0 {
			if err := f.SetSheetName(f.GetSheetName(0), name); err != nil {
				t.Fatalf("rename: %v", err)
			}
		} else if _, err := f.NewSheet(name); err != nil {
			t.Fatalf("new sheet: %v", err)
		}
		for r, row := range sheets[name] {
			cell, _ := excelize.CoordinatesToCellName(1, r+1)
			if err := f.SetSheetRow(name, cell, &row); err != nil {
				t.Fatalf("write %s row %d: %v", name, r+1, err)
			}
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	_ = f.Close()
}

func roster(rows ...[]interface{}) [][]interface{} {
	head := []interface{}{"工號", "姓名", "部門", "月薪"}
	return append([][]interface{}{head}, rows...)
}

func row4(id, name, dept string, salary int) []interface{} {
	return []interface{}{id, name, dept, salary}
}

// twoFiles builds the pair reused by several tests: same header, one changed
// cell, one row only on each side.
func twoFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xlsx")
	b := filepath.Join(dir, "b.xlsx")
	book(t, a, []string{"名冊"}, map[string][][]interface{}{
		"名冊": roster(
			row4("A001", "王小明", "業務部", 42000),
			row4("A002", "陳大文", "工程部", 65000),
			row4("A003", "林小美", "人資部", 38000),
			row4("A004", "張三", "財務部", 51000),
		),
	})
	book(t, b, []string{"名冊"}, map[string][][]interface{}{
		"名冊": roster(
			row4("A001", "王小明", "業務部", 42000),
			row4("A002", "陳大文", "會計部", 65000),
			row4("A003", "林小美", "人資部", 38000),
			row4("A005", "李四", "工程部", 58000),
		),
	})
	return a, b
}

func run(t *testing.T, opts Options) *model.CompareResult {
	t.Helper()
	res, err := Run(context.Background(), opts, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func TestRunFindsValueDiffAndMissingRows(t *testing.T) {
	a, b := twoFiles(t)
	res := run(t, Options{
		Sources: []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
	})

	if res.KeyMode != KeyAuto || res.KeyColumn != 1 {
		t.Fatalf("key: mode=%s col=%d", res.KeyMode, res.KeyColumn)
	}
	if res.TotalRows != 5 {
		t.Errorf("total rows = %d, want 5", res.TotalRows)
	}
	if res.SameRows != 2 || res.DiffRows != 3 {
		t.Errorf("same=%d diff=%d, want 2/3", res.SameRows, res.DiffRows)
	}
	if res.MissingRows != 2 {
		t.Errorf("missing rows = %d, want 2", res.MissingRows)
	}
	if res.DiffCells != 1 {
		t.Errorf("diff cells = %d, want 1", res.DiffCells)
	}
	if len(res.Diffs) != 3 {
		t.Fatalf("diffs = %d, want 3", len(res.Diffs))
	}

	var value *model.CompareDiff
	for i := range res.Diffs {
		if res.Diffs[i].Kind == model.DiffValue {
			value = &res.Diffs[i]
		}
	}
	if value == nil {
		t.Fatal("no value diff")
	}
	if value.Column != "部門" {
		t.Errorf("column = %q, want 部門", value.Column)
	}
	if value.Values[0] != "工程部" || value.Values[1] != "會計部" {
		t.Errorf("values = %q / %q", value.Values[0], value.Values[1])
	}
	if value.Cells[0] != "名冊!C3" || value.Cells[1] != "名冊!C3" {
		t.Errorf("cells = %q / %q, want 名冊!C3", value.Cells[0], value.Cells[1])
	}
	if value.RowLabel != "A002" || value.RowNo != 3 {
		t.Errorf("row label = %q row = %d", value.RowLabel, value.RowNo)
	}
}

func TestRunWritesReport(t *testing.T) {
	a, b := twoFiles(t)
	out := filepath.Join(t.TempDir(), "report.xlsx")
	res := run(t, Options{
		Sources:    []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
		OutputPath: out,
	})
	if res.OutputPath != out {
		t.Fatalf("output path = %q", res.OutputPath)
	}

	f, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatalf("open report: %v", err)
	}
	defer func() { _ = f.Close() }()

	names := f.GetSheetList()
	if len(names) != 3 || names[0] != sheetSummary {
		t.Fatalf("sheets = %v", names)
	}
	rows, err := f.GetRows(sheetDetail)
	if err != nil {
		t.Fatalf("read detail: %v", err)
	}
	// header + 3 differences
	if len(rows) != 4 {
		t.Fatalf("detail rows = %d, want 4", len(rows))
	}
	if rows[1][1] != "欄位缺漏" && rows[1][1] != "值不同" {
		t.Errorf("first diff type = %q", rows[1][1])
	}
	found := false
	for _, r := range rows[1:] {
		if r[1] == "值不同" && strings.Contains(strings.Join(r, "|"), "會計部") {
			found = true
		}
	}
	if !found {
		t.Error("value difference missing from the report")
	}
	if _, err := f.GetRows(sheetMap); err != nil {
		t.Errorf("column map: %v", err)
	}
}

func TestRunMapsReorderedColumnsByHeader(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xlsx")
	b := filepath.Join(dir, "b.xlsx")
	book(t, a, []string{"名冊"}, map[string][][]interface{}{
		"名冊": roster(
			row4("A001", "王小明", "業務部", 42000),
			row4("A002", "陳大文", "工程部", 65000),
		),
	})
	// Same data, columns moved, and the key column is no longer first.
	book(t, b, []string{"名冊"}, map[string][][]interface{}{
		"名冊": {
			{"姓名", "月薪", "工號", "部門"},
			{"王小明", 42000, "A001", "業務部"},
			{"陳大文", 65000, "A002", "工程部"},
		},
	})

	res := run(t, Options{
		Sources: []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
	})
	if res.DiffCount != 0 {
		t.Fatalf("diffs = %d, want 0: %+v", res.DiffCount, res.Diffs)
	}
	if res.SameRows != 2 || res.TotalCols != 4 {
		t.Errorf("same=%d cols=%d, want 2/4", res.SameRows, res.TotalCols)
	}

	res = run(t, Options{
		Sources:    []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
		ColumnMode: ColByPosition,
	})
	if res.DiffCount == 0 {
		t.Error("position mode should report the moved columns as differences")
	}
}

func TestRunPairsByPosition(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xlsx")
	b := filepath.Join(dir, "b.xlsx")
	rows := [][]interface{}{
		{"工號", "姓名"},
		{"A001", "王小明"},
		{"A002", "陳大文"},
		{"A003", "林小美"},
	}
	inserted := [][]interface{}{
		{"工號", "姓名"},
		{"A001", "王小明"},
		{"A009", "新同事"},
		{"A002", "陳大文"},
		{"A003", "林小美"},
	}
	book(t, a, []string{"名冊"}, map[string][][]interface{}{"名冊": rows})
	book(t, b, []string{"名冊"}, map[string][][]interface{}{"名冊": inserted})

	byKey := run(t, Options{
		Sources: []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
	})
	if byKey.MissingRows != 1 || byKey.DiffCells != 0 {
		t.Errorf("key mode: missing=%d cells=%d, want 1/0", byKey.MissingRows, byKey.DiffCells)
	}

	byPos := run(t, Options{
		Sources: []Source{{Path: a, Sheet: "名冊"}, {Path: b, Sheet: "名冊"}},
		KeyMode: KeyPosition,
	})
	if byPos.DiffCells == 0 {
		t.Error("position mode should report the shifted rows")
	}
	if byPos.DiffRows == 0 {
		t.Error("position mode should report at least one differing row")
	}
}

func TestRunSameFileTwoSheets(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "book.xlsx")
	book(t, p, []string{"Q1", "Q2"}, map[string][][]interface{}{
		"Q1": roster(row4("A001", "王小明", "業務部", 42000)),
		"Q2": roster(row4("A001", "王小明", "業務部", 43000)),
	})
	res := run(t, Options{
		Sources: []Source{{Path: p, Sheet: "Q1"}, {Path: p, Sheet: "Q2"}},
	})
	if res.DiffCount != 1 || res.Diffs[0].Values[0] != "42000" || res.Diffs[0].Values[1] != "43000" {
		t.Fatalf("diffs = %+v", res.Diffs)
	}
	if res.Diffs[0].Cells[0] != "Q1!D2" || res.Diffs[0].Cells[1] != "Q2!D2" {
		t.Errorf("cells = %v", res.Diffs[0].Cells)
	}
}

func TestRunRejectsSingleSource(t *testing.T) {
	_, err := Run(context.Background(), Options{Sources: []Source{{Path: "a.xlsx"}}}, nil)
	if err == nil || !strings.Contains(err.Error(), "E_EMPTY") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunMissingSheet(t *testing.T) {
	a, _ := twoFiles(t)
	_, err := Run(context.Background(), Options{Sources: []Source{
		{Path: a, Sheet: "名冊"},
		{Path: a, Sheet: "不存在"},
	}}, nil)
	if err == nil || !strings.Contains(err.Error(), "E_NO_SHEET") {
		t.Fatalf("err = %v", err)
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
