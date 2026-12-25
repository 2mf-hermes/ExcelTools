package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ExcelTools/core/compare"
	"ExcelTools/core/model"
	"ExcelTools/core/validate"
	"ExcelTools/platform/fs"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const compareProgressEvent = "compare:progress"

type compareJob struct {
	cancel context.CancelFunc
	mu     sync.Mutex
	active bool
}

func (a *App) beginCompareJob() (context.Context, error) {
	a.cmpJob.mu.Lock()
	defer a.cmpJob.mu.Unlock()
	if a.cmpJob.active {
		return nil, fmt.Errorf("E_INTERNAL: a comparison is already running")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cmpJob.cancel = cancel
	a.cmpJob.active = true
	return ctx, nil
}

func (a *App) endCompareJob() {
	a.cmpJob.mu.Lock()
	defer a.cmpJob.mu.Unlock()
	if a.cmpJob.cancel != nil {
		a.cmpJob.cancel()
		a.cmpJob.cancel = nil
	}
	a.cmpJob.active = false
}

// CancelCompare cancels the running comparison, if any.
func (a *App) CancelCompare() bool {
	a.cmpJob.mu.Lock()
	defer a.cmpJob.mu.Unlock()
	if a.cmpJob.active && a.cmpJob.cancel != nil {
		a.cmpJob.cancel()
		return true
	}
	return false
}

// CompareSourceInput is one worksheet taking part in a comparison.
type CompareSourceInput struct {
	Path  string `json:"path"`
	Sheet string `json:"sheet"`
	// HeaderRows is the 1-based header row in this file; 0 detects it.
	HeaderRows int `json:"headerRows"`
}

// CompareRequest is the UI payload for the data comparison tool.
type CompareRequest struct {
	Sources []CompareSourceInput `json:"sources"`
	// KeyMode is "auto" or "position"; empty means "auto".
	KeyMode string `json:"keyMode"`
	// KeyColumn pins the pairing column (1-based) in every source; 0 = auto.
	KeyColumn int `json:"keyColumn"`
	// ColumnMode is "by-header" or "by-position".
	ColumnMode string `json:"columnMode"`
	IgnoreCase bool   `json:"ignoreCase"`
	KeepSpaces bool   `json:"keepSpaces"`
	// OutputDir is where the report goes; empty uses the desktop.
	OutputDir string `json:"outputDir"`
	// Save writes the report workbook; a preview skips it.
	Save bool `json:"save"`
}

// ComparePreview compares the sources without writing a workbook, so the UI
// can show the table before the user decides to keep a report.
func (a *App) ComparePreview(req CompareRequest) (*model.CompareResult, error) {
	return a.runCompare(req, false)
}

// CompareRun compares the sources and writes the report workbook.
func (a *App) CompareRun(req CompareRequest) (*model.CompareResult, error) {
	return a.runCompare(req, true)
}

func (a *App) runCompare(req CompareRequest, save bool) (result *model.CompareResult, failure error) {
	phase := "validation"
	defer func() {
		if recover() != nil {
			result = &model.CompareResult{Success: false, Message: "E_COMPARE: " + phase}
			failure = nil
		}
	}()
	sources, err := compareSources(req)
	if err != nil {
		return nil, err
	}
	keyMode := strings.TrimSpace(req.KeyMode)
	switch keyMode {
	case "", compare.KeyAuto, compare.KeyPosition:
	default:
		return nil, fmt.Errorf("E_INTERNAL: unknown key mode")
	}
	colMode := strings.TrimSpace(req.ColumnMode)
	switch colMode {
	case "", compare.ColByHeader, compare.ColByPosition:
	default:
		return nil, fmt.Errorf("E_INTERNAL: unknown column mode")
	}
	if req.KeyColumn < 0 {
		return nil, fmt.Errorf("E_INTERNAL: invalid key column")
	}

	ctx, err := a.beginCompareJob()
	if err != nil {
		return nil, err
	}
	defer a.endCompareJob()

	opts := compare.Options{
		Sources:    sources,
		KeyMode:    keyMode,
		ColumnMode: colMode,
		IgnoreCase: req.IgnoreCase,
		KeepSpaces: req.KeepSpaces,
	}
	for _, s := range req.Sources {
		opts.HeaderRowsPerSource = append(opts.HeaderRowsPerSource, s.HeaderRows)
	}
	if req.KeyColumn > 0 {
		opts.KeyColumns = []int{req.KeyColumn}
	}
	if save {
		out := strings.TrimSpace(req.OutputDir)
		if out == "" {
			out = filepath.Dir(sources[0].Path)
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return nil, fmt.Errorf("E_FORMAT: cannot create %s", out)
		}
		name := "資料比對_" + time.Now().Format("20060102_150405") + ".xlsx"
		opts.OutputPath = fs.UniquePath(filepath.Join(out, name))
	}

	progress := func(ev model.ProgressEvent) {
		phase = ev.Phase
		if a.ctx == nil {
			return
		}
		if a.emit != nil {
			a.emit(a.ctx, compareProgressEvent, ev)
			return
		}
		wailsruntime.EventsEmit(a.ctx, compareProgressEvent, ev)
	}

	res, cerr := compare.Run(ctx, opts, progress)
	if cerr != nil {
		msg := cerr.Error()
		if res == nil {
			res = &model.CompareResult{}
		}
		res.Success = false
		res.Message = msg
		// A cancelled run is not a failure the user needs to see.
		if ctx.Err() != nil {
			res.Message = "E_CANCELED: canceled"
			res.Success = false
			return res, nil
		}
		// Return the result with its message; the UI shows it in place of a
		// generic "error invoking remote method" wrapper.
		return res, nil
	}
	if save {
		// Preview asked for no file; when a report was written the result
		// path must reach the UI so it can reveal the file.
		res.OutputPath = opts.OutputPath
	}
	res.Success = true
	return res, nil
}

// compareSources validates the picked worksheet list.
func compareSources(req CompareRequest) ([]compare.Source, error) {
	if len(req.Sources) < 2 {
		return nil, fmt.Errorf("E_EMPTY: pick at least two worksheets")
	}
	out := make([]compare.Source, 0, len(req.Sources))
	for _, s := range req.Sources {
		p := strings.TrimSpace(s.Path)
		if p == "" {
			return nil, fmt.Errorf("E_EMPTY: a source has no file")
		}
		if !validate.ExtSupported(p) {
			return nil, fmt.Errorf("E_FORMAT: unsupported extension: %s", filepath.Base(p))
		}
		if !fs.IsReadableFile(p) {
			return nil, fmt.Errorf("E_FORMAT: cannot read %s", filepath.Base(p))
		}
		out = append(out, compare.Source{Path: p, Sheet: strings.TrimSpace(s.Sheet)})
	}
	return out, nil
}
