export namespace main {
	
	export class AIClassifyResult {
	    total: number;
	    changed: number;
	    batches: number;
	
	    static createFrom(source: any = {}) {
	        return new AIClassifyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.changed = source["changed"];
	        this.batches = source["batches"];
	    }
	}
	export class AISettings {
	    baseUrl: string;
	    model: string;
	    apiKey: string;
	    clearKey: boolean;
	    hasKey: boolean;
	    keyHint: string;
	
	    static createFrom(source: any = {}) {
	        return new AISettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseUrl = source["baseUrl"];
	        this.model = source["model"];
	        this.apiKey = source["apiKey"];
	        this.clearKey = source["clearKey"];
	        this.hasKey = source["hasKey"];
	        this.keyHint = source["keyHint"];
	    }
	}
	export class BackupFile {
	    name: string;
	    path: string;
	    size: number;
	    modified: string;
	
	    static createFrom(source: any = {}) {
	        return new BackupFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.modified = source["modified"];
	    }
	}
	export class BackupReport {
	    path: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new BackupReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.size = source["size"];
	    }
	}
	export class Shortcut {
	    id: number;
	    name: string;
	    exePath: string;
	    lnkPath: string;
	    args: string;
	    sourceType: string;
	    category: string;
	    runCount: number;
	    pinned: boolean;
	    addedAt: string;
	    lastRunAt: string;
	    hotkey: string;
	    aliases: string;
	
	    static createFrom(source: any = {}) {
	        return new Shortcut(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.exePath = source["exePath"];
	        this.lnkPath = source["lnkPath"];
	        this.args = source["args"];
	        this.sourceType = source["sourceType"];
	        this.category = source["category"];
	        this.runCount = source["runCount"];
	        this.pinned = source["pinned"];
	        this.addedAt = source["addedAt"];
	        this.lastRunAt = source["lastRunAt"];
	        this.hotkey = source["hotkey"];
	        this.aliases = source["aliases"];
	    }
	}
	export class BrokenReport {
	    items: Shortcut[];
	    total: number;
	    scanMs: number;
	    gone: number;
	
	    static createFrom(source: any = {}) {
	        return new BrokenReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Shortcut);
	        this.total = source["total"];
	        this.scanMs = source["scanMs"];
	        this.gone = source["gone"];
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
	export class CategoryLaunchReport {
	    launched: number;
	    skipped: number;
	    failed: string[];
	
	    static createFrom(source: any = {}) {
	        return new CategoryLaunchReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.launched = source["launched"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	    }
	}
	export class DataStats {
	    dbSize: number;
	    iconCacheRows: number;
	
	    static createFrom(source: any = {}) {
	        return new DataStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dbSize = source["dbSize"];
	        this.iconCacheRows = source["iconCacheRows"];
	    }
	}
	export class DuplicateItem {
	    id: number;
	    name: string;
	    exePath: string;
	    lnkPath: string;
	    sourceType: string;
	    category: string;
	    runCount: number;
	    score: number;
	    keep: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DuplicateItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.exePath = source["exePath"];
	        this.lnkPath = source["lnkPath"];
	        this.sourceType = source["sourceType"];
	        this.category = source["category"];
	        this.runCount = source["runCount"];
	        this.score = source["score"];
	        this.keep = source["keep"];
	    }
	}
	export class DuplicateGroup {
	    key: string;
	    items: DuplicateItem[];
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new DuplicateGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.items = this.convertValues(source["items"], DuplicateItem);
	        this.reason = source["reason"];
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
	export class DedupResult {
	    groups: DuplicateGroup[];
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new DedupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.groups = this.convertValues(source["groups"], DuplicateGroup);
	        this.total = source["total"];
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
	export class DesktopFenceReport {
	    moved: number;
	    boxes: number;
	    counts: Record<string, number>;
	    columns: number;
	
	    static createFrom(source: any = {}) {
	        return new DesktopFenceReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.moved = source["moved"];
	        this.boxes = source["boxes"];
	        this.counts = source["counts"];
	        this.columns = source["columns"];
	    }
	}
	export class weatherDay {
	    date: string;
	    weekday: string;
	    code: number;
	    high: number;
	    low: number;
	    rain: number;
	
	    static createFrom(source: any = {}) {
	        return new weatherDay(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.weekday = source["weekday"];
	        this.code = source["code"];
	        this.high = source["high"];
	        this.low = source["low"];
	        this.rain = source["rain"];
	    }
	}
	export class weatherNow {
	    code: number;
	    temperature: number;
	    apparent: number;
	    humidity: number;
	    windSpeed: number;
	    day: boolean;
	
	    static createFrom(source: any = {}) {
	        return new weatherNow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.temperature = source["temperature"];
	        this.apparent = source["apparent"];
	        this.humidity = source["humidity"];
	        this.windSpeed = source["windSpeed"];
	        this.day = source["day"];
	    }
	}
	export class WeatherSnapshot {
	    city: string;
	    cityKey: string;
	    current: weatherNow;
	    today: weatherDay;
	    tomorrow: weatherDay;
	    updatedAt: string;
	    updatedSec: number;
	    timezone: string;
	    stale: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new WeatherSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.city = source["city"];
	        this.cityKey = source["cityKey"];
	        this.current = this.convertValues(source["current"], weatherNow);
	        this.today = this.convertValues(source["today"], weatherDay);
	        this.tomorrow = this.convertValues(source["tomorrow"], weatherDay);
	        this.updatedAt = source["updatedAt"];
	        this.updatedSec = source["updatedSec"];
	        this.timezone = source["timezone"];
	        this.stale = source["stale"];
	        this.error = source["error"];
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
	export class DesktopWidgetSettings {
	    clock: boolean;
	    calendar: boolean;
	    weather: boolean;
	    position: string;
	    weatherAt: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new DesktopWidgetSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clock = source["clock"];
	        this.calendar = source["calendar"];
	        this.weather = source["weather"];
	        this.position = source["position"];
	        this.weatherAt = source["weatherAt"];
	        this.label = source["label"];
	    }
	}
	export class FenceWidget {
	    kind: string;
	    title: string;
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	    col: number;
	    row: number;
	    cols: number;
	    rows: number;
	
	    static createFrom(source: any = {}) {
	        return new FenceWidget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	        this.col = source["col"];
	        this.row = source["row"];
	        this.cols = source["cols"];
	        this.rows = source["rows"];
	    }
	}
	export class DesktopIcon {
	    index: number;
	    name: string;
	    x: number;
	    y: number;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new DesktopIcon(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.kind = source["kind"];
	    }
	}
	export class FenceGrid {
	    spacingX: number;
	    spacingY: number;
	    originX: number;
	    originY: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new FenceGrid(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.spacingX = source["spacingX"];
	        this.spacingY = source["spacingY"];
	        this.originX = source["originX"];
	        this.originY = source["originY"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class FenceBox {
	    kind: string;
	    title: string;
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new FenceBox(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	        this.count = source["count"];
	    }
	}
	export class DesktopFenceState {
	    supported: boolean;
	    enabled: boolean;
	    columns: number;
	    iconCount: number;
	    autoArrange: boolean;
	    kinds: Record<string, number>;
	    boxes: FenceBox[];
	    hasLayout: boolean;
	    hasBackup: boolean;
	    backupAt: string;
	    stray: number;
	    grid: FenceGrid;
	    icons: DesktopIcon[];
	    plan: FenceBox[];
	    widgets: FenceWidget[];
	    widgetSettings: DesktopWidgetSettings;
	    widgetWeather?: WeatherSnapshot;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new DesktopFenceState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.columns = source["columns"];
	        this.iconCount = source["iconCount"];
	        this.autoArrange = source["autoArrange"];
	        this.kinds = source["kinds"];
	        this.boxes = this.convertValues(source["boxes"], FenceBox);
	        this.hasLayout = source["hasLayout"];
	        this.hasBackup = source["hasBackup"];
	        this.backupAt = source["backupAt"];
	        this.stray = source["stray"];
	        this.grid = this.convertValues(source["grid"], FenceGrid);
	        this.icons = this.convertValues(source["icons"], DesktopIcon);
	        this.plan = this.convertValues(source["plan"], FenceBox);
	        this.widgets = this.convertValues(source["widgets"], FenceWidget);
	        this.widgetSettings = this.convertValues(source["widgetSettings"], DesktopWidgetSettings);
	        this.widgetWeather = this.convertValues(source["widgetWeather"], WeatherSnapshot);
	        this.error = source["error"];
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
	
	
	
	
	export class ExportReport {
	    path: string;
	    shortcuts: number;
	    categories: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExportReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.shortcuts = source["shortcuts"];
	        this.categories = source["categories"];
	        this.cancelled = source["cancelled"];
	    }
	}
	
	
	
	export class FileHit {
	    name: string;
	    path: string;
	    full: string;
	    isFolder: boolean;
	    isDrive: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.full = source["full"];
	        this.isFolder = source["isFolder"];
	        this.isDrive = source["isDrive"];
	    }
	}
	export class FileSearchResult {
	    items: FileHit[];
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new FileSearchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], FileHit);
	        this.total = source["total"];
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
	export class GenerateReport {
	    outputPath: string;
	    created: number;
	    added: number;
	    failures: string[];
	
	    static createFrom(source: any = {}) {
	        return new GenerateReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputPath = source["outputPath"];
	        this.created = source["created"];
	        this.added = source["added"];
	        this.failures = source["failures"];
	    }
	}
	export class HotCornerSettings {
	    enabled: boolean;
	    delayMs: number;
	    actions: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new HotCornerSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.delayMs = source["delayMs"];
	        this.actions = source["actions"];
	    }
	}
	export class ImportReport {
	    added: number;
	    skipped: number;
	    categories: number;
	    cancelled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.skipped = source["skipped"];
	        this.categories = source["categories"];
	        this.cancelled = source["cancelled"];
	    }
	}
	export class MaintenanceReport {
	    sizeBefore: number;
	    sizeAfter: number;
	    integrity: string;
	
	    static createFrom(source: any = {}) {
	        return new MaintenanceReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sizeBefore = source["sizeBefore"];
	        this.sizeAfter = source["sizeAfter"];
	        this.integrity = source["integrity"];
	    }
	}
	export class OpenWindow {
	    title: string;
	    exe: string;
	    hwnd: number;
	
	    static createFrom(source: any = {}) {
	        return new OpenWindow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.exe = source["exe"];
	        this.hwnd = source["hwnd"];
	    }
	}
	export class OutputShortcut {
	    name: string;
	    target: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new OutputShortcut(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.target = source["target"];
	        this.path = source["path"];
	    }
	}
	export class Overview {
	    dbPath: string;
	    total: number;
	    categories: string[];
	    accent: string;
	    runtimeNote: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new Overview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dbPath = source["dbPath"];
	        this.total = source["total"];
	        this.categories = source["categories"];
	        this.accent = source["accent"];
	        this.runtimeNote = source["runtimeNote"];
	        this.version = source["version"];
	    }
	}
	export class ScanExeInfo {
	    path: string;
	    name: string;
	    size: number;
	    relPath: string;
	
	    static createFrom(source: any = {}) {
	        return new ScanExeInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.relPath = source["relPath"];
	    }
	}
	export class ScanOptions {
	    customPath: string;
	    includeStartMenu: boolean;
	    includeUWP: boolean;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.customPath = source["customPath"];
	        this.includeStartMenu = source["includeStartMenu"];
	        this.includeUWP = source["includeUWP"];
	        this.limit = source["limit"];
	    }
	}
	export class ScanResult {
	    name: string;
	    exePath: string;
	    lnkPath: string;
	    args: string;
	    selectedExes: string[];
	    allExes: ScanExeInfo[];
	    sourceType: string;
	    rootPath: string;
	    category: string;
	    status: string;
	    selected: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.exePath = source["exePath"];
	        this.lnkPath = source["lnkPath"];
	        this.args = source["args"];
	        this.selectedExes = source["selectedExes"];
	        this.allExes = this.convertValues(source["allExes"], ScanExeInfo);
	        this.sourceType = source["sourceType"];
	        this.rootPath = source["rootPath"];
	        this.category = source["category"];
	        this.status = source["status"];
	        this.selected = source["selected"];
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
	export class SettingsBundle {
	    settings: Record<string, string>;
	    rules: Record<string, string>;
	    lists: Record<string, Array<string>>;
	    paths: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new SettingsBundle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = source["settings"];
	        this.rules = source["rules"];
	        this.lists = source["lists"];
	        this.paths = source["paths"];
	    }
	}
	
	export class ShortcutFilter {
	    category: string;
	    query: string;
	    sortBy: string;
	
	    static createFrom(source: any = {}) {
	        return new ShortcutFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.category = source["category"];
	        this.query = source["query"];
	        this.sortBy = source["sortBy"];
	    }
	}
	export class SystemCommand {
	    id: string;
	    name: string;
	    group: string;
	    hint: string;
	    aliases: string;
	    confirm: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SystemCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.group = source["group"];
	        this.hint = source["hint"];
	        this.aliases = source["aliases"];
	        this.confirm = source["confirm"];
	    }
	}
	export class TargetCheck {
	    ok: boolean;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new TargetCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.reason = source["reason"];
	    }
	}
	export class TaskbarPinState {
	    supported: boolean;
	    pinned: boolean;
	    canPin: boolean;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskbarPinState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.pinned = source["pinned"];
	        this.canPin = source["canPin"];
	        this.reason = source["reason"];
	    }
	}
	export class UpdateInfo {
	    current: string;
	    latest: string;
	    hasUpdate: boolean;
	    notes: string;
	    title: string;
	    pageUrl: string;
	    publishedAt: string;
	    assetSize: number;
	    checkedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.hasUpdate = source["hasUpdate"];
	        this.notes = source["notes"];
	        this.title = source["title"];
	        this.pageUrl = source["pageUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.assetSize = source["assetSize"];
	        this.checkedAt = source["checkedAt"];
	    }
	}
	export class UpdateState {
	    current: string;
	    staged: boolean;
	    autoCheck: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UpdateState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.staged = source["staged"];
	        this.autoCheck = source["autoCheck"];
	    }
	}
	
	export class WebSearch {
	    id: number;
	    name: string;
	    keywords: string[];
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new WebSearch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.keywords = source["keywords"];
	        this.url = source["url"];
	    }
	}
	export class weatherCity {
	    name: string;
	    admin?: string;
	    country?: string;
	    lat: number;
	    lon: number;
	    key: string;
	
	    static createFrom(source: any = {}) {
	        return new weatherCity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.admin = source["admin"];
	        this.country = source["country"];
	        this.lat = source["lat"];
	        this.lon = source["lon"];
	        this.key = source["key"];
	    }
	}
	

}

