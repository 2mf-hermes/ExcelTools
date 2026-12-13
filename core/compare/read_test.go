package compare

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoSheetSkipsCoverAndHidden(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "book.xlsx")
	book(t, p, []string{"封面", "資料", "隱藏"}, map[string][][]interface{}{
		"封面": {{"2025 年報"}},
		"資料": roster(row4("A001", "王小明", "業務部", 42000)),
		"隱藏": roster(row4("A002", "陳大文", "工程部", 65000)),
	})

	r := newReader()
	defer r.closeAll()
	f, err := r.open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetSheetVisible("隱藏", false); err != nil {
		t.Fatal(err)
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	r.closeAll()
	r = newReader()
	defer r.closeAll()

	g, err := r.load(Source{Path: p}, Options{})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if g.sheet != "資料" {
		t.Fatalf("picked %q, want 資料", g.sheet)
	}
}

func TestHeaderRowOverride(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "book.xlsx")
	book(t, p, []string{"報表"}, map[string][][]interface{}{
		"報表": {
			{"月報"},
			{"製表日 2025-01-01"},
			{"工號", "姓名"},
			{"A001", "王小明"},
			{"A002", "陳大文"},
		},
	})
	r := newReader()
	defer r.closeAll()

	g, err := r.load(Source{Path: p, Sheet: "報表"}, Options{HeaderRows: 3})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if g.header != 3 || g.labels[0] != "工號" {
		t.Fatalf("header=%d labels=%v", g.header, g.labels)
	}
	if len(g.rows) != 2 || g.rowNo[0] != 4 {
		t.Fatalf("rows=%d first=%d", len(g.rows), g.rowNo[0])
	}
}

func TestNormaliseFoldsInvisibleDifferences(t *testing.T) {
	opts := Options{}
	cases := [][2]string{
		{" abc ", "abc"},
		{"a  b", "a b"},
		{"x\u00a0y", "x\u00a0y"},
		{"a\r\nb", "a\nb"},
		{"Apple", "apple"},
	}
	for _, c := range cases[:4] {
		if normaliseValue(c[0], opts) != normaliseValue(c[1], opts) {
			t.Errorf("%q and %q should fold equal", c[0], c[1])
		}
	}
	if normaliseValue("Apple", opts) == normaliseValue("apple", opts) {
		t.Error("case should matter by default")
	}
	if normaliseValue("Apple", Options{IgnoreCase: true}) != normaliseValue("apple", Options{IgnoreCase: true}) {
		t.Error("IgnoreCase should fold case")
	}
	if !strings.Contains(displayValue("  "), "空白") {
		t.Error("whitespace-only value should be shown as blank marker")
	}
}
