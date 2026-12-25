<div align="center">

# 📊 ExcelTools

ExcelTools combines Excel sheets on Windows. Merging works offline and leaves the original files unchanged.

[![Version](https://img.shields.io/badge/version-0.5.0--m9-blue.svg)](https://github.com/2mf-hermes/ExcelTools/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25.0-00ADD8.svg?logo=go&logoColor=white)](https://go.dev/)
[![React](https://img.shields.io/badge/React-19-61DAFB.svg?logo=react&logoColor=black)](https://react.dev/)
[![Wails](https://img.shields.io/badge/Wails-v2-DF0000.svg)](https://wails.io/)
[![Platform](https://img.shields.io/badge/platform-Windows-0078D6.svg?logo=windows&logoColor=white)](#getting-started)

[繁體中文](README.md) ｜ [简体中文](README.zh-CN.md) ｜ [English](README.en.md)

</div>

## Features

- **Sheet combine** — combine several sheets from one workbook into one sheet.
- **File combine** — select a sheet from each workbook and match columns by header or position.
- **Sheet selection** — choose a sheet per file, or use one rule for all files: skip blank sheets automatically or use the Nth sheet.
- **Data compare** — compare two sheets in the same workbook, or sheets from different workbooks. Differences come back as one table with the row, column, both values, and the cell on each side.
- **Five languages** — 繁體中文, 简体中文, English, 日本語, and 한국어.
- **Three themes** — light, dark, and system.

Say you have a workbook for each month and want one table with all the sales data. Add the workbooks in File Combine. If Sales is the second tab in most files, choose sheet 2 as the default and pick the Sales tab separately in any file that uses a different order.

## Screenshots

<div align="center">
<img src="docs/screenshots/main-window-en.png" alt="ExcelTools main window" width="720" />
<br/><sub>Tool home</sub>

<br/><br/>

<img src="docs/screenshots/combine-file-en.png" alt="File combine and sheet selection" width="720" />
<br/><sub>File combine: one shared rule or a sheet selected per file</sub>

<br/><br/>

<img src="docs/screenshots/compare-en.png" alt="Data compare result" width="720" />
<br/><sub>Data compare: summary, row-by-row differences, and cell locations</sub>
</div>

## Privacy and update connections

| Item | Details |
|------|---------|
| Excel files | Read and written locally. Files are not uploaded, and source files are not overwritten. |
| Update check | Queries the latest Release from `api.github.com` at startup; you can turn this off in Settings. |
| Update download | Starts only after you confirm, then checks the SHA-256 digest published with the Release. |
| Connection security | Update requests use HTTPS; URLs and redirect hosts are checked at each hop. |
| Telemetry | None. The app does not collect analytics or use remote configuration or a CDN. |

If you start the app offline, the update check fails without an error dialog. You can still merge files. After you confirm an update, the app verifies the download and restarts. It skips automatic installation if the SHA-256 digest is missing or does not match. If the previous version’s `.old` backup is still locked after restart, the app retries deletion every 500 ms for up to 15 seconds.

## Getting started

### Use a release build

Download the Windows portable build from [Releases](https://github.com/2mf-hermes/ExcelTools/releases), extract it, and run `ExcelTools.exe`. No installation is required. The same executable is also in [`build/bin`](build/bin). Settings are stored in `%AppData%\ExcelTools\settings.json`.

### Run from source

Requirements: Go 1.25.0 or later, Node.js 20.19+ (20.x) or 22.12+, and Wails CLI v2. NSIS 3.x is also required to build an NSIS installer.

```powershell
git clone https://github.com/2mf-hermes/ExcelTools.git
cd ExcelTools
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails dev
```

### Build and test

```powershell
# Run Go tests, check i18n keys, and create the portable zip
powershell -File scripts/package-windows.ps1

# Build directly
wails build

# Build an installer when NSIS is available
wails build -nsis

# Test
go test ./...
cd frontend; npm run test:i18n
```

`wails build` writes the executable to `build/bin/ExcelTools.exe`. The packaging script puts the portable ZIP in `dist/`. Neither output directory is tracked in Git.

## Contributing

Issues and pull requests are welcome. Run the tests under Build and test before opening a pull request, and describe what changed and how you checked it.

## License and third-party components

This project is released under the MIT License. The Nunito font in the UI is distributed under the SIL Open Font License 1.1; the full text is in [`OFL.txt`](frontend/src/assets/fonts/OFL.txt).

## License

[MIT License](LICENSE)
