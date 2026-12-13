export namespace main {
	
	export class CompareSourceInput {
	    path: string;
	    sheet: string;
	    headerRows: number;
	
	    static createFrom(source: any = {}) {
	        return new CompareSourceInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.sheet = source["sheet"];
	        this.headerRows = source["headerRows"];
	    }
	}
	export class CompareRequest {
	    sources: CompareSourceInput[];
	    keyMode: string;
	    keyColumn: number;
	    columnMode: string;
	    ignoreCase: boolean;
	    keepSpaces: boolean;
	    outputDir: string;
	    save: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CompareRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sources = this.convertValues(source["sources"], CompareSourceInput);
	        this.keyMode = source["keyMode"];
	        this.keyColumn = source["keyColumn"];
	        this.columnMode = source["columnMode"];
	        this.ignoreCase = source["ignoreCase"];
	        this.keepSpaces = source["keepSpaces"];
	        this.outputDir = source["outputDir"];
	        this.save = source["save"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SheetOverride {
	    path: string;
	    name: string;
	    index: number;
	
	    static createFrom(source: any = {}) {
	        return new SheetOverride(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.index = source["index"];
	    }
	}
	export class MergeFilesRequest {
	    paths: string[];
	    headerRows: number;
	    sheetMode: string;
	    sheetIndex: number;
	    sheetOverrides: SheetOverride[];
	    columnAlign: string;
	    addSourceFile: boolean;
	    keepBaseOtherSheets: boolean;
	    keepBlankRows: boolean;
	    outputDir: string;
	
	    static createFrom(source: any = {}) {
	        return new MergeFilesRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.headerRows = source["headerRows"];
	        this.sheetMode = source["sheetMode"];
	        this.sheetIndex = source["sheetIndex"];
	        this.sheetOverrides = this.convertValues(source["sheetOverrides"], SheetOverride);
	        this.columnAlign = source["columnAlign"];
	        this.addSourceFile = source["addSourceFile"];
	        this.keepBaseOtherSheets = source["keepBaseOtherSheets"];
	        this.keepBlankRows = source["keepBlankRows"];
	        this.outputDir = source["outputDir"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MergeSheetsRequest {
	    sourcePath: string;
	    sheetNames: string[];
	    headerMode: string;
	    addSourceSheet: boolean;
	    skipEmpty: boolean;
	    outputSheetName: string;
	    sourceColumnLabel: string;
	    outputPath: string;
	
	    static createFrom(source: any = {}) {
	        return new MergeSheetsRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourcePath = source["sourcePath"];
	        this.sheetNames = source["sheetNames"];
	        this.headerMode = source["headerMode"];
	        this.addSourceSheet = source["addSourceSheet"];
	        this.skipEmpty = source["skipEmpty"];
	        this.outputSheetName = source["outputSheetName"];
	        this.sourceColumnLabel = source["sourceColumnLabel"];
	        this.outputPath = source["outputPath"];
	    }
	}

}

export namespace model {
	
	export class AppInfo {
	    name: string;
	    version: string;
	    platform: string;
	    localOnly: boolean;
	    updateCheck: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.platform = source["platform"];
	        this.localOnly = source["localOnly"];
	        this.updateCheck = source["updateCheck"];
	    }
	}
	export class CompareColumnReport {
	    header: string;
	    index: number;
	    letter: string;
	
	    static createFrom(source: any = {}) {
	        return new CompareColumnReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.header = source["header"];
	        this.index = source["index"];
	        this.letter = source["letter"];
	    }
	}
	export class CompareDiff {
	    kind: string;
	    rowNo: number;
	    rowLabel: string;
	    column: string;
	    values: string[];
	    cells: string[];
	    present: boolean[];
	
	    static createFrom(source: any = {}) {
	        return new CompareDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.rowNo = source["rowNo"];
	        this.rowLabel = source["rowLabel"];
	        this.column = source["column"];
	        this.values = source["values"];
	        this.cells = source["cells"];
	        this.present = source["present"];
	    }
	}
	export class CompareSourceReport {
	    alias: string;
	    file: string;
	    sheet: string;
	    rows: number;
	    cols: number;
	    header: number;
	    keyColumn: number;
	    diffCount: number;
	    columns: CompareColumnReport[];
	
	    static createFrom(source: any = {}) {
	        return new CompareSourceReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.file = source["file"];
	        this.sheet = source["sheet"];
	        this.rows = source["rows"];
	        this.cols = source["cols"];
	        this.header = source["header"];
	        this.keyColumn = source["keyColumn"];
	        this.diffCount = source["diffCount"];
	        this.columns = this.convertValues(source["columns"], CompareColumnReport);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CompareResult {
	    success: boolean;
	    message: string;
	    outputPath: string;
	    keyMode: string;
	    keyHeader: string;
	    keyColumn: number;
	    headerRows: number;
	    columnMode: string;
	    sources: CompareSourceReport[];
	    totalRows: number;
	    totalCols: number;
	    sameRows: number;
	    diffRows: number;
	    missingRows: number;
	    missingCols: number;
	    cellsCompared: number;
	    diffCells: number;
	    diffs: CompareDiff[];
	    diffCount: number;
	    truncated: boolean;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new CompareResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.message = source["message"];
	        this.outputPath = source["outputPath"];
	        this.keyMode = source["keyMode"];
	        this.keyHeader = source["keyHeader"];
	        this.keyColumn = source["keyColumn"];
	        this.headerRows = source["headerRows"];
	        this.columnMode = source["columnMode"];
	        this.sources = this.convertValues(source["sources"], CompareSourceReport);
	        this.totalRows = source["totalRows"];
	        this.totalCols = source["totalCols"];
	        this.sameRows = source["sameRows"];
	        this.diffRows = source["diffRows"];
	        this.missingRows = source["missingRows"];
	        this.missingCols = source["missingCols"];
	        this.cellsCompared = source["cellsCompared"];
	        this.diffCells = source["diffCells"];
	        this.diffs = this.convertValues(source["diffs"], CompareDiff);
	        this.diffCount = source["diffCount"];
	        this.truncated = source["truncated"];
	        this.durationMs = source["durationMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class FileRef {
	    path: string;
	    name: string;
	    size: number;
	    ext: string;
	    status: string;
	    reason?: string;
	
	    static createFrom(source: any = {}) {
	        return new FileRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.ext = source["ext"];
	        this.status = source["status"];
	        this.reason = source["reason"];
	    }
	}
	export class FileSheet {
	    path: string;
	    name: string;
	    sheet: string;
	    index: number;
	
	    static createFrom(source: any = {}) {
	        return new FileSheet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.sheet = source["sheet"];
	        this.index = source["index"];
	    }
	}
	export class ItemReport {
	    file: string;
	    status: string;
	    rows: number;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new ItemReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.status = source["status"];
	        this.rows = source["rows"];
	        this.message = source["message"];
	    }
	}
	export class MergeResult {
	    success: boolean;
	    partial: boolean;
	    message: string;
	    outputPath: string;
	    filesUsed: number;
	    rows: number;
	    cols: number;
	    durationMs: number;
	    items: ItemReport[];
	    sheets: FileSheet[];
	
	    static createFrom(source: any = {}) {
	        return new MergeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.partial = source["partial"];
	        this.message = source["message"];
	        this.outputPath = source["outputPath"];
	        this.filesUsed = source["filesUsed"];
	        this.rows = source["rows"];
	        this.cols = source["cols"];
	        this.durationMs = source["durationMs"];
	        this.items = this.convertValues(source["items"], ItemReport);
	        this.sheets = this.convertValues(source["sheets"], FileSheet);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    language: string;
	    theme: string;
	    autoCheckUpdates: boolean;
	    defaults: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.language = source["language"];
	        this.theme = source["theme"];
	        this.autoCheckUpdates = source["autoCheckUpdates"];
	        this.defaults = source["defaults"];
	    }
	}
	export class SheetRef {
	    name: string;
	    rows: number;
	    cols: number;
	    empty: boolean;
	    hidden: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SheetRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.rows = source["rows"];
	        this.cols = source["cols"];
	        this.empty = source["empty"];
	        this.hidden = source["hidden"];
	    }
	}
	export class SheetListResult {
	    sheets: SheetRef[];
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new SheetListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sheets = this.convertValues(source["sheets"], SheetRef);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class UpdateCheckResult {
	    currentVersion: string;
	    latestVersion: string;
	    status: string;
	    message: string;
	    releaseNotes?: string;
	    releaseUrl?: string;
	    assetName?: string;
	    assetSize?: number;
	    canAutoInstall: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.status = source["status"];
	        this.message = source["message"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.assetName = source["assetName"];
	        this.assetSize = source["assetSize"];
	        this.canAutoInstall = source["canAutoInstall"];
	    }
	}
	export class UpdateInstallResult {
	    status: string;
	    code?: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.code = source["code"];
	        this.message = source["message"];
	    }
	}

}

