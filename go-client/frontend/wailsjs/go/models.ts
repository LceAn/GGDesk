export namespace main {
	
	export class AIClassifyPreset {
	    id: string;
	    name: string;
	    prompt: string;
	    defaultPrompt: string;

	    static createFrom(source: any = {}) {
	        return new AIClassifyPreset(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.prompt = source["prompt"];
	        this.defaultPrompt = source["defaultPrompt"];
	    }
	}
	export class AIClassifyOptions {
	    preset: string;
	    presets: AIClassifyPreset[];
	    promptLimit: number;
	    cacheEntries: number;

	    static createFrom(source: any = {}) {
	        return new AIClassifyOptions(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preset = source["preset"];
	        this.presets = this.convertValues(source["presets"], AIClassifyPreset);
	        this.promptLimit = source["promptLimit"];
	        this.cacheEntries = source["cacheEntries"];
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

	export class AIClassifyResult {
	    total: number;
	    changed: number;
	    batches: number;
	    cached: number;
	
	    static createFrom(source: any = {}) {
	        return new AIClassifyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.changed = source["changed"];
	        this.batches = source["batches"];
	        this.cached = source["cached"];
	    }
	}
	export class AIReviewItem {
	    index: number;
	    name: string;
	    program: string;

	    static createFrom(source: any = {}) {
	        return new AIReviewItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.program = source["program"];
	    }
	}
	export class AIReviewSuggestion {
	    index: number;
	    reason: string;

	    static createFrom(source: any = {}) {
	        return new AIReviewSuggestion(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.reason = source["reason"];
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
	export class ArchiveBatch {
	    id: string;
	    createdAt: number;
	    outputPath: string;
	    count: number;
	    bytes: number;
	    issue?: string;

	    static createFrom(source: any = {}) {
	        return new ArchiveBatch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.createdAt = source["createdAt"];
	        this.outputPath = source["outputPath"];
	        this.count = source["count"];
	        this.bytes = source["bytes"];
	        this.issue = source["issue"];
	    }
	}
	export class ArchiveFile {
	    name: string;
	    size: number;
	    sha256: string;

	    static createFrom(source: any = {}) {
	        return new ArchiveFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.size = source["size"];
	        this.sha256 = source["sha256"];
	    }
	}
	export class ArchiveRestoreReport {
	    restored: number;
	    skipped: string[];
	    failures: string[];

	    static createFrom(source: any = {}) {
	        return new ArchiveRestoreReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.restored = source["restored"];
	        this.skipped = source["skipped"];
	        this.failures = source["failures"];
	    }
	}
	export class AudioState {
	    volume: number;
	    muted: boolean;

	    static createFrom(source: any = {}) {
	        return new AudioState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.volume = source["volume"];
	        this.muted = source["muted"];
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
	export class BluetoothDevice {
	    name: string;
	    kind: string;
	    battery: number;

	    static createFrom(source: any = {}) {
	        return new BluetoothDevice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.battery = source["battery"];
	    }
	}
	export class BluetoothSnapshot {
	    devices: BluetoothDevice[];
	    unavailable: boolean;

	    static createFrom(source: any = {}) {
	        return new BluetoothSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.devices = this.convertValues(source["devices"], BluetoothDevice);
	        this.unavailable = source["unavailable"];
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
	export class Bookmark {
	    title: string;
	    url: string;
	    folder: string;

	    static createFrom(source: any = {}) {
	        return new Bookmark(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.url = source["url"];
	        this.folder = source["folder"];
	    }
	}
	export class BookmarkFilter {
	    query: string;
	    folder: string;
	    unfiled: boolean;
	    offset: number;
	    includeFolders: boolean;

	    static createFrom(source: any = {}) {
	        return new BookmarkFilter(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.query = source["query"];
	        this.folder = source["folder"];
	        this.unfiled = source["unfiled"];
	        this.offset = source["offset"];
	        this.includeFolders = source["includeFolders"];
	    }
	}
	export class BookmarkImportResult {
	    added: number;
	    updated: number;
	    skipped: number;

	    static createFrom(source: any = {}) {
	        return new BookmarkImportResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.added = source["added"];
	        this.updated = source["updated"];
	        this.skipped = source["skipped"];
	    }
	}
	export class BookmarkPage {
	    items: Bookmark[];
	    folders: string[];
	    total: number;
	    count: number;
	    offset: number;

	    static createFrom(source: any = {}) {
	        return new BookmarkPage(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Bookmark);
	        this.folders = source["folders"];
	        this.total = source["total"];
	        this.count = source["count"];
	        this.offset = source["offset"];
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
	export class BookmarkPreview {
	    file: string;
	    format: string;
	    items: Bookmark[];
	    existing: number[];
	    invalid: number;
	    duplicates: number;

	    static createFrom(source: any = {}) {
	        return new BookmarkPreview(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.format = source["format"];
	        this.items = this.convertValues(source["items"], Bookmark);
	        this.existing = source["existing"];
	        this.invalid = source["invalid"];
	        this.duplicates = source["duplicates"];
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
	export class ClipboardEntry {
	    id?: string;
	    text: string;
	    timeMs: number;

	    static createFrom(source: any = {}) {
	        return new ClipboardEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.text = source["text"];
	        this.timeMs = source["timeMs"];
	    }
	}
	export class ClipboardSnapshot {
	    status: string;
	    items: ClipboardEntry[];
	    skipped: number;

	    static createFrom(source: any = {}) {
	        return new ClipboardSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.items = this.convertValues(source["items"], ClipboardEntry);
	        this.skipped = source["skipped"];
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
	export class CollectionItem {
	    shortcut: Shortcut;
	    folder: string;
	    tagIDs: string[];

	    static createFrom(source: any = {}) {
	        return new CollectionItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shortcut = this.convertValues(source["shortcut"], Shortcut);
	        this.folder = source["folder"];
	        this.tagIDs = source["tagIDs"];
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
	export class CollectionTag {
	    id: string;
	    name: string;

	    static createFrom(source: any = {}) {
	        return new CollectionTag(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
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
	export class DesktopTileOption {
	    scale?: number;
	    style?: string;
	    visible?: boolean;
	    locked?: boolean;
	    placed?: boolean;
	    x?: number;
	    y?: number;

	    static createFrom(source: any = {}) {
	        return new DesktopTileOption(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scale = source["scale"];
	        this.style = source["style"];
	        this.visible = source["visible"];
	        this.locked = source["locked"];
	        this.placed = source["placed"];
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class DesktopPanelSettings {
	    source: string;
	    sources?: Record<string, string>;
	    tiles: Record<string, DesktopTileOption>;
	
	    static createFrom(source: any = {}) {
	        return new DesktopPanelSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.sources = source["sources"];
	        this.tiles = this.convertValues(source["tiles"], DesktopTileOption, true);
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
	    bluetooth: boolean;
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
	        this.bluetooth = source["bluetooth"];
	        this.position = source["position"];
	        this.weatherAt = source["weatherAt"];
	        this.label = source["label"];
	    }
	}
	export class FenceWidget {
	    style: string;
	    template: string;
	    kind: string;
	    title: string;
	    locked: boolean;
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
	        this.style = source["style"];
	        this.template = source["template"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.locked = source["locked"];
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
	    cols: number;
	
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
	        this.cols = source["cols"];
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
	    planIcons: DesktopIcon[];
	    planWidgets: FenceWidget[];
	    widgets: FenceWidget[];
	    widgetSettings: DesktopWidgetSettings;
	    widgetWeather?: WeatherSnapshot;
	    widgetBluetooth?: BluetoothSnapshot;
	    panels: DesktopPanelSettings;
	    panelCounts: Record<string, number>;
	    panelErrors: Record<string, string>;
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
	        this.planIcons = this.convertValues(source["planIcons"], DesktopIcon);
	        this.planWidgets = this.convertValues(source["planWidgets"], FenceWidget);
	        this.widgets = this.convertValues(source["widgets"], FenceWidget);
	        this.widgetSettings = this.convertValues(source["widgetSettings"], DesktopWidgetSettings);
	        this.widgetWeather = this.convertValues(source["widgetWeather"], WeatherSnapshot);
	        this.widgetBluetooth = this.convertValues(source["widgetBluetooth"], BluetoothSnapshot);
	        this.panels = this.convertValues(source["panels"], DesktopPanelSettings);
	        this.panelCounts = source["panelCounts"];
	        this.panelErrors = source["panelErrors"];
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
	
	export class desktopXY {
	    X: number;
	    Y: number;

	    static createFrom(source: any = {}) {
	        return new desktopXY(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.X = source["X"];
	        this.Y = source["Y"];
	    }
	}
	export class desktopEntry {
	    name: string;
	    path: string;
	    kind: string;
	    category?: string;
	    position?: desktopXY;
	    id: number;
	    added: boolean;

	    static createFrom(source: any = {}) {
	        return new desktopEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.category = source["category"];
	        this.position = this.convertValues(source["position"], desktopXY);
	        this.id = source["id"];
	        this.added = source["added"];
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
	export class DesktopMigrationPreview {
	    token: string;
	    wasHidden: boolean;
	    total: number;
	    existing: number;
	    counts: Record<string, number>;
	    entries: desktopEntry[];

	    static createFrom(source: any = {}) {
	        return new DesktopMigrationPreview(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.wasHidden = source["wasHidden"];
	        this.total = source["total"];
	        this.existing = source["existing"];
	        this.counts = source["counts"];
	        this.entries = this.convertValues(source["entries"], desktopEntry);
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
	export class DesktopMigrationState {
	    active: boolean;
	    available: number;
	    pending: boolean;
	    wasHidden: boolean;
	    total: number;
	    added: number;
	    createdAt: string;
	    token: string;

	    static createFrom(source: any = {}) {
	        return new DesktopMigrationState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.available = source["available"];
	        this.pending = source["pending"];
	        this.wasHidden = source["wasHidden"];
	        this.total = source["total"];
	        this.added = source["added"];
	        this.createdAt = source["createdAt"];
	        this.token = source["token"];
	    }
	}

	export class DesktopRestoreReport {
	    removed: number;
	    kept: number;

	    static createFrom(source: any = {}) {
	        return new DesktopRestoreReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.removed = source["removed"];
	        this.kept = source["kept"];
	    }
	}


	
	
	export class EdgeBarSettings {
	    enabled: boolean;
	    side: string;
	    delayMs: number;
	    source: string;
	    category: string;

	    static createFrom(source: any = {}) {
	        return new EdgeBarSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.side = source["side"];
	        this.delayMs = source["delayMs"];
	        this.source = source["source"];
	        this.category = source["category"];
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
	    failedIndices: number[];
	    archived?: number;
	    archiveId?: string;
	    archiveError?: string;
	
	    static createFrom(source: any = {}) {
	        return new GenerateReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.outputPath = source["outputPath"];
	        this.created = source["created"];
	        this.added = source["added"];
	        this.failures = source["failures"];
	        this.failedIndices = source["failedIndices"];
	        this.archived = source["archived"];
	        this.archiveId = source["archiveId"];
	        this.archiveError = source["archiveError"];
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
	export class NoteEntry {
	    id: string;
	    kind: string;
	    text: string;
	    pinned: boolean;
	    done: boolean;
	    due: string;
	    revision: number;
	    updatedAt: number;

	    static createFrom(source: any = {}) {
	        return new NoteEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.pinned = source["pinned"];
	        this.done = source["done"];
	        this.due = source["due"];
	        this.revision = source["revision"];
	        this.updatedAt = source["updatedAt"];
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
	    desktop: DesktopMigrationState;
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
	        this.desktop = this.convertValues(source["desktop"], DesktopMigrationState);
	        this.dbPath = source["dbPath"];
	        this.total = source["total"];
	        this.categories = source["categories"];
	        this.accent = source["accent"];
	        this.runtimeNote = source["runtimeNote"];
	        this.version = source["version"];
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
	export class PluginEntry {
	    info: plugin.Info;
	    update?: plugin.Info;
	    installed: boolean;
	    enabled: boolean;
	    catalog: boolean;
	    offline: boolean;
	    issue?: string;
	    tiles?: plugin.Tile[];
	    searches?: plugin.Search[];

	    static createFrom(source: any = {}) {
	        return new PluginEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.info = this.convertValues(source["info"], plugin.Info);
	        this.update = this.convertValues(source["update"], plugin.Info);
	        this.installed = source["installed"];
	        this.enabled = source["enabled"];
	        this.catalog = source["catalog"];
	        this.offline = source["offline"];
	        this.issue = source["issue"];
	        this.tiles = this.convertValues(source["tiles"], plugin.Tile);
	        this.searches = this.convertValues(source["searches"], plugin.Search);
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
	export class PortableIconStats {
	    entries: number;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new PortableIconStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = source["entries"];
	        this.bytes = source["bytes"];
	    }
	}
	export class PortableRules {
	    version: number;
	    rules: Record<string, string>;
	    lists: Record<string, Array<string>>;
	
	    static createFrom(source: any = {}) {
	        return new PortableRules(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.rules = source["rules"];
	        this.lists = source["lists"];
	    }
	}
	export class PortableRulesPreview {
	    file: string;
	    token: string;
	    before: PortableRules;
	    after: PortableRules;
	
	    static createFrom(source: any = {}) {
	        return new PortableRulesPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.token = source["token"];
	        this.before = this.convertValues(source["before"], PortableRules);
	        this.after = this.convertValues(source["after"], PortableRules);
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
	export class PortableRulesSummary {
	    version: number;
	    rules: number;
	    lists: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new PortableRulesSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.rules = source["rules"];
	        this.lists = source["lists"];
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
	    requestId: string;
	    customPath: string;
	    includeStartMenu: boolean;
	    includeUWP: boolean;
	    includeDesktop: boolean;
	    includeLinks: boolean;
	    preferredExes: Record<string, string>;
	    limit: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.customPath = source["customPath"];
	        this.includeStartMenu = source["includeStartMenu"];
	        this.includeUWP = source["includeUWP"];
	        this.includeDesktop = source["includeDesktop"];
	        this.includeLinks = source["includeLinks"];
	        this.preferredExes = source["preferredExes"];
	        this.limit = source["limit"];
	    }
	}
	export class ScanProgress {
	    requestId: string;
	    phase: string;
	    found: number;
	    current: string;
	    done: boolean;
	    cancelled: boolean;
	    skipped: number;
	    merged: number;
	    limited: boolean;
	    warning?: string;

	    static createFrom(source: any = {}) {
	        return new ScanProgress(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requestId = source["requestId"];
	        this.phase = source["phase"];
	        this.found = source["found"];
	        this.current = source["current"];
	        this.done = source["done"];
	        this.cancelled = source["cancelled"];
	        this.skipped = source["skipped"];
	        this.merged = source["merged"];
	        this.limited = source["limited"];
	        this.warning = source["warning"];
	    }
	}
	export class ScanResult {
	    name: string;
	    exePath: string;
	    lnkPath: string;
	    args: string;
	    selectedExes: string[];
	    allExes: ScanExeInfo[];
	    canIgnoreDir: boolean;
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
	        this.canIgnoreDir = source["canIgnoreDir"];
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
	export class ScanReport {
	    items: ScanResult[];
	    progress: ScanProgress;

	    static createFrom(source: any = {}) {
	        return new ScanReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], ScanResult);
	        this.progress = this.convertValues(source["progress"], ScanProgress);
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
	
	export class ShortcutCollections {
	    tags: CollectionTag[];
	    items: CollectionItem[];

	    static createFrom(source: any = {}) {
	        return new ShortcutCollections(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tags = this.convertValues(source["tags"], CollectionTag);
	        this.items = this.convertValues(source["items"], CollectionItem);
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
	export class ShortcutFilter {
	    desktopOnly: boolean;
	    category: string;
	    query: string;
	    sortBy: string;
	
	    static createFrom(source: any = {}) {
	        return new ShortcutFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.desktopOnly = source["desktopOnly"];
	        this.category = source["category"];
	        this.query = source["query"];
	        this.sortBy = source["sortBy"];
	    }
	}
	export class ShortcutStyle {
	    id: number;
	    hasIcon: boolean;
	    directory: string;

	    static createFrom(source: any = {}) {
	        return new ShortcutStyle(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hasIcon = source["hasIcon"];
	        this.directory = source["directory"];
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
	export class SystemMetrics {
	    cpu: number;
	    memory: number;
	    usedMB: number;
	    totalMB: number;
	    minutes: number;

	    static createFrom(source: any = {}) {
	        return new SystemMetrics(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cpu = source["cpu"];
	        this.memory = source["memory"];
	        this.usedMB = source["usedMB"];
	        this.totalMB = source["totalMB"];
	        this.minutes = source["minutes"];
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
	export class UsageRank {
	    name: string;
	    category: string;
	    count: number;
	    last: string;
	    id: number;

	    static createFrom(source: any = {}) {
	        return new UsageRank(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.category = source["category"];
	        this.count = source["count"];
	        this.last = source["last"];
	        this.id = source["id"];
	    }
	}
	export class UsageSummary {
	    total: number;
	    used: number;
	    week: number;
	    launches: number;
	    applications: UsageRank[];
	    categories: UsageRank[];

	    static createFrom(source: any = {}) {
	        return new UsageSummary(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.used = source["used"];
	        this.week = source["week"];
	        this.launches = source["launches"];
	        this.applications = this.convertValues(source["applications"], UsageRank);
	        this.categories = this.convertValues(source["categories"], UsageRank);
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

export namespace plugin {

	export class Info {
	    tool?: string;
	    id: string;
	    version: string;
	    name: string;
	    author: string;
	    summary: string;
	    sha256: string;
	    permissions: string[];
	    titles: string[];
	    sites?: string[];
	    size: number;

	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.id = source["id"];
	        this.version = source["version"];
	        this.name = source["name"];
	        this.author = source["author"];
	        this.summary = source["summary"];
	        this.sha256 = source["sha256"];
	        this.permissions = source["permissions"];
	        this.titles = source["titles"];
	        this.sites = source["sites"];
	        this.size = source["size"];
	    }
	}
	export class Search {
	    title: string;
	    keyword: string;
	    url: string;

	    static createFrom(source: any = {}) {
	        return new Search(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.keyword = source["keyword"];
	        this.url = source["url"];
	    }
	}
	export class Tile {
	    id: string;
	    title: string;
	    type: string;
	    extensions?: string[];
	    date?: string;
	    utcOffset?: number;

	    static createFrom(source: any = {}) {
	        return new Tile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.type = source["type"];
	        this.extensions = source["extensions"];
	        this.date = source["date"];
	        this.utcOffset = source["utcOffset"];
	    }
	}

}

