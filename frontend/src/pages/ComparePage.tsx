import { useCallback, useEffect, useMemo, useState } from "react";
import {
  CancelCompare,
  ClassifyPaths,
  ComparePreview,
  CompareRun,
  PickExcelFiles,
  RevealInExplorer,
} from "../../wailsjs/go/main/App";
import { main, type model } from "../../wailsjs/go/models";
import { DropZone } from "../components/DropZone";
import { SectionBlock, ToolHero } from "../components/ToolLayout";
import {
  IconChecklist,
  IconCompare,
  IconPlay,
  IconResult,
  IconSliders,
} from "../components/ToolIcons";
import { t, type Locale } from "../i18n";
import { EventsOn, OnFileDrop, OnFileDropOff } from "../../wailsjs/runtime/runtime";
import { useSheetLists, type SheetMap } from "./useSheetLists";
import "./compare.css";

type Props = { locale: Locale };
type KeyMode = "auto" | "position";
type ColumnMode = "by-header" | "by-position";
/** Mirrors model.CompareDiffKind (a Go string alias, so never emitted to models.ts). */
type DiffKind = "value" | "missing-row" | "missing-col";
type KindFilter = "all" | DiffKind;

/** One worksheet taking part in the run, in user order. */
type Picked = { id: number; path: string; name: string; sheet: string };
/** Either a ComparePreview (no file written) or a CompareRun (report saved). */
type Result = { data: model.CompareResult; exported: string };

type ProgressEvent = { phase: string; current: number; total: number; label: string; percent: number };

const PAGE_SIZE = 50;
const MAX_HEADER_ROWS = 10;
let seq = 1;

function baseName(p: string): string {
  const i = Math.max(p.lastIndexOf("\\"), p.lastIndexOf("/"));
  return i >= 0 ? p.slice(i + 1) : p;
}

function isAbsolute(p: string): boolean {
  return /^[a-zA-Z]:[\\/]/.test(p) || p.startsWith("\\\\") || p.startsWith("/");
}

/** Column letters A..Z, AA.. used for the key-column picker. */
function colLetters(n: number): string[] {
  const out: string[] = [];
  for (let i = 1; i <= Math.max(n, 1); i++) {
    let s = "";
    for (let k = i; k > 0; k = Math.floor((k - 1) / 26)) {
      s = String.fromCharCode(65 + ((k - 1) % 26)) + s;
    }
    out.push(s);
  }
  return out;
}

function mergeRefs(prev: model.FileRef[], next: model.FileRef[]): model.FileRef[] {
  const map = new Map(prev.map((f) => [f.path, f]));
  for (const f of next) map.set(f.path, f);
  return Array.from(map.values());
}

export function ComparePage({ locale }: Props) {
  const tr = useCallback((key: string) => t(locale, key), [locale]);

  const [staged, setStaged] = useState<model.FileRef[]>([]);
  const [picks, setPicks] = useState<Picked[]>([]);
  const [sheetsByPath, setSheetsByPath] = useState<SheetMap>({});
  const [sheetErrors, setSheetErrors] = useState<Record<string, string>>({});
  const [addPath, setAddPath] = useState("");
  const [addSheet, setAddSheet] = useState("");
  const [busy, setBusy] = useState(false);

  const [keyMode, setKeyMode] = useState<KeyMode>("auto");
  const [keyColumn, setKeyColumn] = useState(0);
  const [columnMode, setColumnMode] = useState<ColumnMode>("by-header");
  const [headerRows, setHeaderRows] = useState(0);
  const [ignoreCase, setIgnoreCase] = useState(false);
  const [keepSpaces, setKeepSpaces] = useState(false);

  const [running, setRunning] = useState(false);
  const [progress, setProgress] = useState<ProgressEvent | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [page, setPage] = useState(0);
  const [kindFilter, setKindFilter] = useState<KindFilter>("all");

  const onSheetsLoaded = useCallback(
    (path: string, sheets: model.SheetRef[] | null, err?: string) => {
      if (sheets) setSheetsByPath((prev) => ({ ...prev, [path]: sheets }));
      else setSheetErrors((prev) => ({ ...prev, [path]: err ?? "?" }));
    },
    [],
  );
  useSheetLists(
    useMemo(() => staged.filter((f) => f.status === "ok").map((f) => f.path), [staged]),
    sheetsByPath,
    onSheetsLoaded,
  );

  const remember = useCallback((refs: model.FileRef[]) => {
    setStaged((prev) => mergeRefs(prev, refs));
  }, []);

  const stagePaths = useCallback(
    async (paths: string[]) => {
      const absolute = (paths ?? []).filter(isAbsolute);
      if (!absolute.length) {
        setError(tr("errorFormat"));
        return;
      }
      setBusy(true);
      setError(null);
      try {
        remember(await ClassifyPaths(absolute));
      } catch (e) {
        setError(String(e));
      } finally {
        setBusy(false);
      }
    },
    [remember, tr],
  );

  const onPickFiles = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      const refs = await PickExcelFiles();
      if (refs?.length) remember(refs);
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }, [remember]);

  useEffect(() => {
    try {
      OnFileDrop((_x: number, _y: number, paths: string[]) => {
        if (paths?.length) void stagePaths(paths);
      }, true);
      return () => {
        try {
          OnFileDropOff();
        } catch {
          /* ignore */
        }
      };
    } catch {
      /* not inside the desktop shell */
    }
    // stagePaths is stable enough; re-binding on every render would drop events.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    try {
      EventsOn("compare:progress", (data) => {
        const ev = data as ProgressEvent;
        if (ev) setProgress(ev);
      });
    } catch {
      /* not inside the desktop shell */
    }
  }, []);

  /** Default sheet of a file: the first one that has rows, else the first one. */
  const defaultSheet = useCallback(
    (path: string) => {
      const sheets = sheetsByPath[path] ?? [];
      return (sheets.find((s) => !s.empty) ?? sheets[0])?.name ?? "";
    },
    [sheetsByPath],
  );

  // Fill the sheet as soon as the list arrives, so a pick is never sheet-less.
  const [pendingDefaults, setPendingDefaults] = useState<number[]>([]);
  useEffect(() => {
    const open = pendingDefaults.filter((id) => {
      const p = picks.find((x) => x.id === id);
      return p && !p.sheet && (sheetsByPath[p.path]?.length ?? 0) > 0;
    });
    if (!open.length) return;
    setPicks((prev) =>
      prev.map((p) => (open.includes(p.id) ? { ...p, sheet: defaultSheet(p.path) } : p)),
    );
    setPendingDefaults((prev) => prev.filter((id) => !open.includes(id)));
  }, [pendingDefaults, picks, sheetsByPath, defaultSheet]);

  const addPick = useCallback((path: string, sheet: string) => {
    const id = seq++;
    setPicks((prev) => [...prev, { id, path, name: baseName(path), sheet }]);
    if (!sheet) setPendingDefaults((prev) => [...prev, id]);
    setResult(null);
  }, []);

  const pickFile = (path: string) => {
    setAddPath(path);
    setAddSheet(defaultSheet(path));
  };

  const chooseFile = async (path: string) => {
    pickFile(path);
    if (!picks.some((p) => p.path === path)) addPick(path, defaultSheet(path));
  };

  const removePick = (id: number) => {
    setPicks((prev) => prev.filter((p) => p.id !== id));
    setResult(null);
  };

  const movePick = (id: number, delta: number) => {
    setPicks((prev) => {
      const i = prev.findIndex((p) => p.id === id);
      const j = i + delta;
      if (i < 0 || j < 0 || j >= prev.length) return prev;
      const next = [...prev];
      [next[i], next[j]] = [next[j], next[i]];
      return next;
    });
  };

  const onSheetChange = (id: number, sheet: string) => {
    setPicks((prev) => prev.map((p) => (p.id === id ? { ...p, sheet } : p)));
    setResult(null);
  };

  const request = main.CompareRequest.createFrom({
    sources: picks.map((p) => ({ path: p.path, sheet: p.sheet, headerRows })),
    keyMode,
    keyColumn,
    columnMode,
    ignoreCase,
    keepSpaces,
    outputDir: "",
    save: false,
  });

  const run = async (save: boolean) => {
    if (picks.length < 2) {
      setError(tr("cmpNeedTwo"));
      return;
    }
    setRunning(true);
    setError(null);
    setResult(null);
    try {
      const data = save ? await CompareRun(request) : await ComparePreview(request);
      if (!data.success) {
        const msg = data.message || "E_COMPARE";
        setError(msg.startsWith("E_LIMIT") ? `${tr("cmpLimit")} (${msg})` : msg.startsWith("E_COMPARE") ? `${tr("cmpFailed")} (${msg})` : msg);
        if (!save) setResult(null);
      } else {
        setResult({ data, exported: save ? data.outputPath : "" });
        setPage(0);
        setKindFilter("all");
      }
    } catch (e) {
      setError(String(e));
    } finally {
      setRunning(false);
      setProgress(null);
    }
  };

  const resetAll = () => {
    setPicks([]);
    setStaged([]);
    setResult(null);
    setError(null);
  };

  const addSheets = sheetsByPath[addPath] ?? [];
  const addSheetsKnown = addPath !== "" && !sheetErrors[addPath] && addSheets.length > 0;
  const stagedOk = staged.filter((f) => f.status === "ok");

  const data = result?.data ?? null;
  const sources = data?.sources ?? [];
  const diffs = useMemo(() => {
    const all = data?.diffs ?? [];
    return kindFilter === "all" ? all : all.filter((d) => d.kind === kindFilter);
  }, [data, kindFilter]);
  const pageCount = Math.max(1, Math.ceil(diffs.length / PAGE_SIZE));
  const pageRows = diffs.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE);

  const letters = useMemo(() => colLetters(Math.max(data?.totalCols ?? 0, 12)), [data]);
  const kindText = (kind: string) =>
    kind === "missing-row"
      ? tr("cmpKindMissingRow")
      : kind === "missing-col"
        ? tr("cmpKindMissingCol")
        : tr("cmpKindValue");
  const kindClass = (kind: string) =>
    kind === "value" ? "chip chip-skip" : "chip chip-fail";
  const text = (v: string | undefined) => (v === undefined || v === "" ? tr("cmpBlank") : v);

  return (
    <div>
      <ToolHero
        icon={<IconCompare />}
        iconClass="tool-icon-compare"
        title={tr("toolCompareTitle")}
        lead={tr("toolCompareDesc")}
      />

      <SectionBlock icon={<IconChecklist />} label={tr("cmpStepSources")}>
        <div className="panel">
          <DropZone
            title={tr("cmpAddSource")}
            hint={tr("cmpSourcesHint")}
            multiple
            disabled={busy || running}
            onPaths={(paths) => void stagePaths(paths)}
            onPickClick={() => void onPickFiles()}
          >
            <button
              type="button"
              className="btn"
              disabled={busy}
              onClick={() => void onPickFiles()}
            >
              {t(locale, "chooseFile")}
            </button>
          </DropZone>

          {stagedOk.length > 0 && (
            <div className="cmp-src" style={{ marginTop: "var(--space-3)" }}>
              <select
                className="select-control cmp-src-ref"
                value={addPath}
                aria-label={t(locale, "fileListTitle")}
                onChange={(e) => pickFile(e.target.value)}
              >
                <option value="">— {t(locale, "fileListTitle")} —</option>
                {stagedOk.map((f) => (
                  <option key={f.path} value={f.path}>
                    {f.name}
                  </option>
                ))}
              </select>
              <select
                className="select-control"
                value={addSheet}
                disabled={!addSheetsKnown}
                aria-label={tr("cmpPickSheet")}
                onChange={(e) => setAddSheet(e.target.value)}
              >
                {!addSheetsKnown ? (
                  <option value="">
                    {addPath && sheetErrors[addPath] ? sheetErrors[addPath] : t(locale, "sheetsLoading")}
                  </option>
                ) : (
                  addSheets.map((s) => (
                    <option key={s.name} value={s.name}>
                      {s.name} · {s.rows} {t(locale, "rows")}
                      {s.empty ? ` · ${t(locale, "emptySheet")}` : ""}
                      {s.hidden ? ` · ${t(locale, "hiddenSheet")}` : ""}
                    </option>
                  ))
                )}
              </select>
              <button
                type="button"
                className="btn"
                disabled={!addSheetsKnown || busy || running}
                onClick={() => addPick(addPath, addSheet)}
              >
                + {tr("cmpAddSource")}
              </button>
            </div>
          )}

          {picks.length === 0 ? (
            <div className="empty-state" style={{ marginTop: "var(--space-3)" }}>
              <strong>{tr("cmpNeedTwo")}</strong>
              <span>{tr("cmpSourcesHint")}</span>
            </div>
          ) : (
            <table className="list-table" style={{ marginTop: "var(--space-3)" }}>
              <thead>
                <tr>
                  <th style={{ width: 96 }}>{tr("cmpColIndex")}</th>
                  <th>{t(locale, "fileListTitle")}</th>
                  <th style={{ width: 260 }}>{t(locale, "usedSheet")}</th>
                  <th style={{ width: 132 }} />
                </tr>
              </thead>
              <tbody>
                {picks.map((p, i) => (
                  <tr key={p.id}>
                    <td>
                      <span className={i === 0 ? "chip chip-ok" : "chip"}>
                        {i === 0
                          ? tr("cmpSourceBase")
                          : t(locale, "cmpSourceLabel", { n: i + 1 })}
                      </span>
                    </td>
                    <td className="col-name">{p.name}</td>
                    <td>
                      <select
                        className="select-control"
                        value={p.sheet}
                        disabled={running || !(sheetsByPath[p.path]?.length ?? 0)}
                        aria-label={tr("cmpPickSheet")}
                        onChange={(e) => onSheetChange(p.id, e.target.value)}
                      >
                        {!p.sheet && <option value="">{t(locale, "sheetsLoading")}</option>}
                        {(sheetsByPath[p.path] ?? []).map((s) => (
                          <option key={s.name} value={s.name}>
                            {s.name}
                            {s.empty ? ` · ${t(locale, "emptySheet")}` : ""}
                          </option>
                        ))}
                      </select>
                    </td>
                    <td>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        aria-label={t(locale, "moveUp")}
                        disabled={i === 0 || running}
                        onClick={() => movePick(p.id, -1)}
                      >
                        ↑
                      </button>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        aria-label={t(locale, "moveDown")}
                        disabled={i === picks.length - 1 || running}
                        onClick={() => movePick(p.id, 1)}
                      >
                        ↓
                      </button>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        aria-label={t(locale, "removeFile")}
                        disabled={running}
                        onClick={() => removePick(p.id)}
                      >
                        ×
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </SectionBlock>

      <SectionBlock icon={<IconSliders />} label={tr("cmpOptions")}>
        <div className="panel">
          <label className="field-row">
            <span>{tr("cmpKeyMode")}</span>
            <select
              className="select-control"
              value={keyMode}
              onChange={(e) => setKeyMode(e.target.value as KeyMode)}
            >
              <option value="auto">{tr("cmpKeyAuto")}</option>
              <option value="position">{tr("cmpKeyPosition")}</option>
            </select>
          </label>
          {keyMode === "auto" && (
            <label className="field-row">
              <span>{tr("cmpKeyColumn")}</span>
              <select
                className="select-control"
                value={keyColumn}
                onChange={(e) => setKeyColumn(Number(e.target.value))}
              >
                <option value={0}>{tr("cmpKeyAutoPick")}</option>
                {letters.map((letter, i) => (
                  <option key={letter} value={i + 1}>
                    {letter}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="field-row">
            <span>{tr("cmpColumnMode")}</span>
            <select
              className="select-control"
              value={columnMode}
              onChange={(e) => setColumnMode(e.target.value as ColumnMode)}
            >
              <option value="by-header">{tr("cmpColByHeader")}</option>
              <option value="by-position">{tr("cmpColByPosition")}</option>
            </select>
          </label>
          <label className="field-row">
            <span>{tr("cmpHeaderRows")}</span>
            <select
              className="select-control"
              value={headerRows}
              onChange={(e) => setHeaderRows(Number(e.target.value))}
            >
              <option value={0}>{tr("cmpHeaderAuto")}</option>
              {Array.from({ length: MAX_HEADER_ROWS }, (_, i) => i + 1).map((n) => (
                <option key={n} value={n}>
                  {t(locale, "cmpHeaderRowN", { n })}
                </option>
              ))}
            </select>
          </label>
          <label className="field-row">
            <input
              type="checkbox"
              checked={ignoreCase}
              onChange={(e) => setIgnoreCase(e.target.checked)}
            />
            <span>{tr("cmpIgnoreCase")}</span>
          </label>
          <label className="field-row">
            <input
              type="checkbox"
              checked={keepSpaces}
              onChange={(e) => setKeepSpaces(e.target.checked)}
            />
            <span>{tr("cmpKeepSpaces")}</span>
          </label>

          {running && (
            <div aria-live="polite" style={{ marginTop: "var(--space-3)" }}>
              <div className="progress-track">
                <div
                  className="progress-bar"
                  style={{ width: `${progress?.percent ?? 0}%` }}
                />
              </div>
              <p className="footer-note">
                {progress?.label ? `${progress.label} · ${progress.percent}%` : tr("cmpComparing")}
              </p>
            </div>
          )}
          <div className="btn-row" style={{ marginTop: "var(--space-3)" }}>
            <button
              type="button"
              className="btn btn-primary"
              disabled={running || picks.length < 2}
              onClick={() => void run(false)}
            >
              <IconPlay /> {running ? tr("cmpComparing") : tr("cmpRun")}
            </button>
            {running && (
              <button
                type="button"
                className="btn btn-danger"
                onClick={() => {
                  void CancelCompare().catch(() => undefined);
                }}
              >
                {t(locale, "cancel")}
              </button>
            )}
            <button
              type="button"
              className="btn btn-quiet"
              onClick={resetAll}
              disabled={running}
            >
              {tr("cmpAnother")}
            </button>
          </div>
          {error && (
            <p className="alert" role="alert" style={{ marginTop: "var(--space-2)" }}>
              {error}
            </p>
          )}
        </div>
      </SectionBlock>

      {data && (
        <SectionBlock icon={<IconResult />} label={tr("cmpSummary")}>
          <div className="panel">
            <div className="cmp-stats">
              {(
                [
                  ["cmpStatRows", data.totalRows, ""],
                  ["cmpStatSame", data.sameRows, "is-same"],
                  ["cmpStatDiff", data.diffRows, "is-diff"],
                  ["cmpStatMissingRows", data.missingRows, "is-missing"],
                  ["cmpStatMissingCols", data.missingCols, "is-missing"],
                  ["cmpStatCells", data.diffCells, "is-diff"],
                ] as const
              ).map(([label, value, cls]) => (
                <div key={label} className={`cmp-stat ${cls}`}>
                  <span className="cmp-stat-label">{tr(label)}</span>
                  <span className="cmp-stat-value">{value}</span>
                </div>
              ))}
            </div>

            <dl className="kv">
              <dt>{tr("cmpKeyMode")}</dt>
              <dd>
                {data.keyMode === "position"
                  ? tr("cmpKeyRow")
                  : `${tr("cmpKeyColumn")} ${data.keyColumn > 0 ? letters[data.keyColumn - 1] : "—"}${
                      data.keyHeader ? ` · ${data.keyHeader}` : ""
                    }`}
              </dd>
              <dt>{tr("cmpColumnMode")}</dt>
              <dd>{data.columnMode === "by-position" ? tr("cmpColByPosition") : tr("cmpColByHeader")}</dd>
              <dt>{tr("cmpStatCells")}</dt>
              <dd>{data.cellsCompared}</dd>
              <dt>{t(locale, "timeUsed")}</dt>
              <dd>{(data.durationMs / 1000).toFixed(2)}s</dd>
            </dl>

            <table className="list-table" style={{ marginTop: "var(--space-2)" }}>
              <thead>
                <tr>
                  <th style={{ width: 56 }}>{tr("cmpColIndex")}</th>
                  <th>{t(locale, "fileListTitle")}</th>
                  <th>{t(locale, "usedSheet")}</th>
                  <th style={{ width: 130 }}>{tr("cmpSrcCols")}</th>
                  <th style={{ width: 120 }}>{tr("cmpColColumn")}</th>
                  <th style={{ width: 110 }}>{tr("cmpStatDiff")}</th>
                </tr>
              </thead>
              <tbody>
                {sources.map((s, i) => (
                  <tr key={`${s.file}-${s.sheet}-${i}`}>
                    <td>
                      {i === 0
                        ? tr("cmpSourceBase")
                        : t(locale, "cmpSourceLabel", { n: i + 1 })}
                    </td>
                    <td className="col-name">{s.file}</td>
                    <td>{s.sheet}</td>
                    <td>
                      {s.rows} / {s.cols}
                    </td>
                    <td>{s.keyColumn > 0 ? `${s.keyColumn}` : "—"}</td>
                    <td>{s.diffCount}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {data.missingCols > 0 && <p className="footer-note">{tr("cmpMissingColNote")}</p>}

            <div className="btn-row" style={{ marginTop: "var(--space-3)" }}>
              <button
                type="button"
                className="btn btn-primary"
                disabled={running}
                onClick={() => void run(true)}
              >
                {t(locale, "exportReport")}
              </button>
              {result?.exported && (
                <button
                  type="button"
                  className="btn"
                  onClick={() => void RevealInExplorer(result.exported)}
                >
                  {t(locale, "reveal")}
                </button>
              )}
            </div>
            {result?.exported && (
              <>
                <dl className="kv">
                  <dt>{t(locale, "outputPath")}</dt>
                  <dd>{result.exported}</dd>
                </dl>
                <p className="footer-note">{tr("cmpReportSheets")}</p>
              </>
            )}
          </div>

          <div className="panel">
            <div className="section-block-head">
              <span className="section-block-label">
                {tr("cmpDiffTable")} · {data.diffCount}
              </span>
            </div>
            {data.diffCount === 0 ? (
              <div className="empty-state">
                <strong>{tr("cmpNoDiff")}</strong>
              </div>
            ) : (
              <>
                <div className="cmp-legend">
                  {(
                    [
                      ["all", "cmpDiffTable"],
                      ["value", "cmpKindValue"],
                      ["missing-row", "cmpKindMissingRow"],
                      ["missing-col", "cmpKindMissingCol"],
                    ] as const
                  ).map(([k, label]) => (
                    <button
                      key={k}
                      type="button"
                      className={kindFilter === k ? "chip chip-ok" : "chip"}
                      aria-pressed={kindFilter === k}
                      onClick={() => {
                        setKindFilter(k);
                        setPage(0);
                      }}
                    >
                      {tr(label)}
                    </button>
                  ))}
                </div>
                <div className="cmp-table-wrap">
                  <table className="list-table">
                    <thead>
                      <tr>
                        <th style={{ width: 56 }}>{tr("cmpColIndex")}</th>
                        <th style={{ width: 100 }}>{tr("cmpColKind")}</th>
                        <th>{tr("cmpColRow")}</th>
                        <th>{tr("cmpColColumn")}</th>
                        {sources.map((s, i) => (
                          <th key={`v-${i}`}>{s.sheet}</th>
                        ))}
                        {sources.map((s, i) => (
                          <th key={`l-${i}`}>{t(locale, "cellLocation")}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {pageRows.map((d, i) => (
                        <tr
                          key={`${d.kind}-${d.rowNo}-${d.column}-${i}`}
                          className={d.kind === "value" ? "is-value" : "is-missing"}
                        >
                          <td>{page * PAGE_SIZE + i + 1}</td>
                          <td>
                            <span className={kindClass(d.kind)}>{kindText(d.kind)}</span>
                          </td>
                          <td>
                            <span className="cmp-ab">{d.rowLabel || d.rowNo}</span>#{d.rowNo}
                          </td>
                          <td>{d.column || "—"}</td>
                          {sources.map((_s, si) => (
                            <td
                              key={`v-${i}-${si}`}
                              className="cmp-value"
                              title={d.values?.[si] ?? ""}
                            >
                              {d.present?.[si] ? text(d.values?.[si]) : tr("cmpAbsent")}
                            </td>
                          ))}
                          {sources.map((_s, si) => (
                            <td key={`l-${i}-${si}`} className="reason">
                              {d.present?.[si] && d.cells?.[si] ? d.cells[si] : tr("cmpAbsent")}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                <div className="cmp-pager">
                  <button
                    type="button"
                    className="btn btn-quiet"
                    disabled={page === 0}
                    onClick={() => setPage((p) => Math.max(0, p - 1))}
                  >
                    {tr("cmpPrev")}
                  </button>
                  <span className="reason">
                    {t(locale, "cmpPaging", {
                      from: diffs.length ? page * PAGE_SIZE + 1 : 0,
                      to: Math.min(diffs.length, (page + 1) * PAGE_SIZE),
                      total: diffs.length,
                    })}
                    {" · "}
                    {page + 1} / {pageCount}
                  </span>
                  <button
                    type="button"
                    className="btn btn-quiet"
                    disabled={page + 1 >= pageCount}
                    onClick={() => setPage((p) => Math.min(pageCount - 1, p + 1))}
                  >
                    {tr("cmpNext")}
                  </button>
                </div>
                {data.truncated && (
                  <p className="footer-note">
                    {t(locale, "cmpTruncatedNote", { n: data.diffs?.length ?? 0 })}
                  </p>
                )}
              </>
            )}
          </div>
        </SectionBlock>
      )}
    </div>
  );
}
