// Package model holds domain types shared by merge tools and the UI bridge.
package model

// No OS, Wails, or Excel library dependencies.

// ToolID identifies a home-screen tool.
type ToolID string

const (
	ToolSheetCombine ToolID = "sheet-combine"
	ToolFileCombine  ToolID = "file-combine"
	ToolDataCompare  ToolID = "data-compare"
)

// FileStatus classifies an input file before or during merge.
type FileStatus string

const (
	FileOK      FileStatus = "ok"
	FileSkipped FileStatus = "skipped"
	FileFailed  FileStatus = "failed"
)

// HeaderMode controls how leading header rows are treated in sheet merge.
type HeaderMode string

const (
	HeaderEach  HeaderMode = "each"
	HeaderFirst HeaderMode = "first"
	HeaderNone  HeaderMode = "none"
)

// ColumnAlign controls multi-file column mapping when headers differ.
type ColumnAlign string

const (
	AlignByPosition ColumnAlign = "by-position"
	AlignByHeader   ColumnAlign = "by-header"
	AlignAbort      ColumnAlign = "abort"
)

// ItemStatus is the per-file outcome in a merge report.
type ItemStatus string

const (
	ItemSuccess ItemStatus = "success"
	ItemSkipped ItemStatus = "skipped"
	ItemFailed  ItemStatus = "failed"
)

// FileRef is a user-selected input file.
type FileRef struct {
	Path   string     `json:"path"`
	Name   string     `json:"name"`
	Size   int64      `json:"size"`
	Ext    string     `json:"ext"`
	Status FileStatus `json:"status"`
	Reason string     `json:"reason,omitempty"`
}

// SheetRef describes one worksheet in a workbook.
type SheetRef struct {
	Name   string `json:"name"`
	Rows   int    `json:"rows"`
	Cols   int    `json:"cols"`
	Empty  bool   `json:"empty"`
	Hidden bool   `json:"hidden"`
}

// SheetMergeOptions configures single-workbook multi-sheet merge.
type SheetMergeOptions struct {
	HeaderMode      HeaderMode `json:"headerMode"`
	AddSourceSheet  bool       `json:"addSourceSheet"`
	SkipEmpty       bool       `json:"skipEmpty"`
	OutputSheetName string     `json:"outputSheetName"`
}

// FileMergeOptions configures multi-file merge.
type FileMergeOptions struct {
	HeaderRows          int         `json:"headerRows"`
	SheetIndex          int         `json:"sheetIndex"`
	ColumnAlign         ColumnAlign `json:"columnAlign"`
	AddSourceFile       bool        `json:"addSourceFile"`
	KeepBaseOtherSheets bool        `json:"keepBaseOtherSheets"`
}

// ProgressEvent is emitted to the UI during long operations.
type ProgressEvent struct {
	Phase   string `json:"phase"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Label   string `json:"label"`
	Percent int    `json:"percent"`
}

// ItemReport is one file's outcome in MergeResult.
type ItemReport struct {
	File    string     `json:"file"`
	Status  ItemStatus `json:"status"`
	Rows    int        `json:"rows"`
	Message string     `json:"message,omitempty"`
}

// MergeResult is the outcome of a merge run.
type MergeResult struct {
	Success    bool         `json:"success"`
	Partial    bool         `json:"partial"`
	Message    string       `json:"message"`
	OutputPath string       `json:"outputPath"`
	FilesUsed  int          `json:"filesUsed"`
	Rows       int          `json:"rows"`
	Cols       int          `json:"cols"`
	DurationMs int64        `json:"durationMs"`
	Items      []ItemReport `json:"items"`
	// Sheets lists the worksheet each contributing file supplied, in merge order.
	Sheets []FileSheet `json:"sheets"`
}

// FileSheet records which worksheet a file contributed to a multi-file merge.
type FileSheet struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Sheet string `json:"sheet"`
	Index int    `json:"index"`
}

// SheetListResult is the UI payload for workbook sheet preview.
type SheetListResult struct {
	Sheets []SheetRef `json:"sheets"`
	Note   string     `json:"note,omitempty"`
}

// Update status values reported to the UI.
const (
	// UpdateUpToDate means the running version is the newest published one.
	UpdateUpToDate = "up-to-date"
	// UpdateAvailable means a newer release exists.
	UpdateAvailable = "available"
	// UpdateError means the check itself failed (offline, HTTP error, …).
	UpdateError = "error"
	// UpdateSkipped means no check was attempted or a failure was suppressed so
	// that an offline launch stays silent.
	UpdateSkipped = "skipped"
)

// UpdateCheckResult is returned by the settings "check updates" action.
type UpdateCheckResult struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Status         string `json:"status"` // up-to-date | available | error | skipped
	Message        string `json:"message"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	AssetSize      int64  `json:"assetSize,omitempty"`
	// CanAutoInstall is false when the release publishes no verifiable digest,
	// in which case the UI offers the download page instead.
	CanAutoInstall bool `json:"canAutoInstall"`
}

// UpdateInstallResult reports the outcome of an automatic install attempt.
type UpdateInstallResult struct {
	Status  string `json:"status"` // installed | error
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// UpdateProgress is the payload of the "update:progress" event.
type UpdateProgress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	Pct   int   `json:"pct"`
}

// AppInfo is static metadata for the home/about surface.
type AppInfo struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	// LocalOnly means user documents are never uploaded: all processing happens
	// on this machine. The update check is the single outbound request and is
	// disableable; see UpdateCheck.
	LocalOnly bool `json:"localOnly"`
	// UpdateCheck reports whether this build can check for updates.
	UpdateCheck bool `json:"updateCheck"`
}

// Settings is the persisted local preference file shape.
type Settings struct {
	Language string `json:"language"`
	Theme    string `json:"theme"`
	// AutoCheckUpdates controls the version check at launch. It is the only
	// outbound request the app makes, so it is user-controlled.
	AutoCheckUpdates bool              `json:"autoCheckUpdates"`
	Defaults         map[string]string `json:"defaults"`
}

// DefaultSettings returns factory preferences.
func DefaultSettings() Settings {
	return Settings{
		Language:         "system",
		Theme:            "system",
		AutoCheckUpdates: true,
		Defaults: map[string]string{
			"outputDirMode":       "same-as-source",
			"headerMode":          string(HeaderEach),
			"columnAlign":         string(AlignByHeader),
			"skipEmptySheets":     "true",
			"addSourceColumn":     "true",
			"keepBaseOtherSheets": "true",
		},
	}
}

// CompareDiffKind classifies one difference found between sources.
type CompareDiffKind string

const (
	// DiffValue means the same row and column hold different values.
	DiffValue CompareDiffKind = "value"
	// DiffMissingRow means the row exists in some sources but not in all.
	DiffMissingRow CompareDiffKind = "missing-row"
	// DiffMissingCol means the column exists in some sources but not in all.
	DiffMissingCol CompareDiffKind = "missing-col"
)

// CompareDiff is one row of the aggregated difference table. Values and
// Cells are index-aligned with CompareResult.Sources, so the table keeps the
// same column order no matter how many sources take part.
type CompareDiff struct {
	Kind CompareDiffKind `json:"kind"`
	// RowNo is the worksheet row number in the reference source, or in the
	// first source that holds the row when it is missing elsewhere.
	RowNo int `json:"rowNo"`
	// RowLabel is the text used to pair the row (key value or row number).
	RowLabel string `json:"rowLabel"`
	// Column is the unified column label shown in the UI.
	Column string `json:"column"`
	// Values holds the value of each source, formatted as Excel shows it.
	Values []string `json:"values"`
	// Cells holds "Sheet!D12" per source; empty where the cell is absent.
	Cells []string `json:"cells"`
	// Present marks the sources that hold this row and column.
	Present []bool `json:"present"`
}

// CompareSourceReport describes one source taking part in a run.
type CompareSourceReport struct {
	Alias  string `json:"alias"`
	File   string `json:"file"`
	Sheet  string `json:"sheet"`
	Rows   int    `json:"rows"`
	Cols   int    `json:"cols"`
	Header int    `json:"header"`
	// KeyColumn is the 1-based column used to pair rows; 0 in position mode.
	KeyColumn int `json:"keyColumn"`
	// DiffCount is how many differences touch this source.
	DiffCount int `json:"diffCount"`
	// Columns lists the worksheet's columns for the header-mapping table.
	Columns []CompareColumnReport `json:"columns"`
}

// CompareColumnReport maps one unified column back to a source column.
type CompareColumnReport struct {
	Header string `json:"header"`
	Index  int    `json:"index"`
	Letter string `json:"letter"`
}

// CompareResult is the outcome of a comparison run.
type CompareResult struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	OutputPath string `json:"outputPath"`
	KeyMode    string `json:"keyMode"`
	// KeyHeader is the header text of the pairing column, empty when unnamed.
	KeyHeader  string `json:"keyHeader"`
	KeyColumn  int    `json:"keyColumn"`
	HeaderRows int    `json:"headerRows"`
	ColumnMode string `json:"columnMode"`

	Sources []CompareSourceReport `json:"sources"`

	TotalRows   int `json:"totalRows"`
	TotalCols   int `json:"totalCols"`
	SameRows    int `json:"sameRows"`
	DiffRows    int `json:"diffRows"`
	MissingRows int `json:"missingRows"`
	MissingCols int `json:"missingCols"`

	CellsCompared int `json:"cellsCompared"`
	DiffCells     int `json:"diffCells"`

	// Diffs is capped for the UI (see Truncated); the report file always
	// holds the full table.
	Diffs      []CompareDiff `json:"diffs"`
	DiffCount  int           `json:"diffCount"`
	Truncated  bool          `json:"truncated"`
	DurationMs int64         `json:"durationMs"`
}
