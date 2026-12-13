package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAppComparePreviewAndSave(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xlsx")
	b := filepath.Join(dir, "b.xlsx")
	mkBook(t, a, map[string][][]string{
		"名冊": {
			{"工號", "姓名", "月薪"},
			{"A001", "王小明", "42000"},
			{"A002", "陳大文", "65000"},
		},
	}, "名冊")
	mkBook(t, b, map[string][][]string{
		"名冊": {
			{"工號", "姓名", "月薪"},
			{"A001", "王小明", "43000"},
			{"A002", "陳大文", "65000"},
			{"A003", "林小華", "51000"},
		},
	}, "名冊")

	app := NewApp()
	app.ctx = context.Background()
	app.emit = func(context.Context, string, ...interface{}) {}
	req := CompareRequest{
		Sources: []CompareSourceInput{
			{Path: a, Sheet: "名冊"},
			{Path: b, Sheet: "名冊"},
		},
	}

	prev, err := app.ComparePreview(req)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if prev.OutputPath != "" {
		t.Fatalf("preview wrote %s", prev.OutputPath)
	}
	if prev.DiffCount != 2 || prev.MissingRows != 1 {
		t.Fatalf("diffs=%d missing=%d, want 2/1", prev.DiffCount, prev.MissingRows)
	}
	// Three matched columns over two common rows; the pairing key and the
	// row only present in b are not counted as compared cells.
	if prev.CellsCompared != 4 {
		t.Fatalf("cells=%d, want 4", prev.CellsCompared)
	}

	req.OutputDir = dir
	res, err := app.CompareRun(req)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Success || res.OutputPath == "" {
		t.Fatalf("run result: %+v", res)
	}
	if _, err := os.Stat(res.OutputPath); err != nil {
		t.Fatalf("report missing: %v", err)
	}
	if filepath.Ext(res.OutputPath) != ".xlsx" {
		t.Fatalf("ext %s", res.OutputPath)
	}
}

func TestAppCompareRejectsThinInput(t *testing.T) {
	app := NewApp()
	app.ctx = context.Background()
	app.emit = func(context.Context, string, ...interface{}) {}
	if _, err := app.ComparePreview(CompareRequest{}); err == nil {
		t.Fatal("expected error for no sources")
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a.xlsx")
	mkBook(t, a, map[string][][]string{"s": {{"k"}, {"1"}}}, "s")
	if _, err := app.ComparePreview(CompareRequest{
		Sources: []CompareSourceInput{{Path: a, Sheet: "s"}},
	}); err == nil {
		t.Fatal("expected error for a single source")
	}
	if _, err := app.ComparePreview(CompareRequest{
		Sources: []CompareSourceInput{
			{Path: a, Sheet: "s"},
			{Path: filepath.Join(dir, "missing.xlsx"), Sheet: "s"},
		},
	}); err == nil {
		t.Fatal("expected error for an unreadable file")
	}
}
