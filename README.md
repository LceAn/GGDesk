# GGDesk

[![CI](https://github.com/LceAn/GGDesk/actions/workflows/test.yml/badge.svg)](https://github.com/LceAn/GGDesk/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.25+](https://img.shields.io/badge/go-1.25%2B-00ADD8.svg)](#development)
[![Platform: Windows 10/11 x64](https://img.shields.io/badge/platform-Windows%2010%2F11%20x64-0078D6.svg)](#requirements)

English · [简体中文](README.zh-CN.md)

GGDesk is a desktop shortcut launcher for Windows: it scans the Start Menu, the Apps list, and custom folders, sorts programs into categories, gives them their native icons, and brings them up from a global hotkey. The search box also evaluates expressions, finds files, switches windows, and runs commands. Built with Go + Wails v2 (WebView2) and framework-free native JavaScript, it ships as a single executable with no installer.

The earlier Python / Qt implementation is kept in `legacy/` as a migration reference only; all new development happens in `go-client/`.

![GGDesk launcher](go-client/launcher-preview.png)

## Features

- **Launch page** — app grid with native icons (exe, `.lnk`, and Apps list sources with tiered fallback and multi-level caching), single-click launch, a right-click menu for run as administrator, open file location, copy target path or name, pin to front, pin to taskbar, move to category, rename, alias, edit target path, per-shortcut hotkey, properties, and undoable removal. Search matches pinyin, initials, and concatenated forms; aliases, category filters with counts, five sort orders (name, frequent, lifetime count, date added, manual drag), icon-only mode, one-click launch of a whole category, switch to an already running window, and drag-and-drop of exe / lnk files.
- **Search box direct actions** — the first result acts immediately on Enter: arithmetic, unit conversion, opening URLs, keyword search, file search, window switching, and running commands (see the table under [Usage](#usage)).
- **System command library** — 81 built-in commands across power, common tools, administrative tools, Control Panel items, and Windows Settings pages. Destructive commands such as shutdown and restart ask for confirmation first.
- **Desktop fences** — groups desktop icons into four titled fences (shortcuts, folders, files, system), drawn above the wallpaper and below the icons. The original positions are saved and can be restored in one click; the desktop page shows a full-width thumbnail, per-fence icon lists, column limits, and a visibility toggle.
- **Desktop widgets** — a clock (time, weekday and date, lunar date), a perpetual calendar (Monday-first month, today marked with a dot, festivals under the date) and weather (now, today and tomorrow, feels-like, humidity, wind). They sit in free icon cells at the bottom-left or bottom-right, drawn on the same layer as the fences without moving any icon. Weather comes from Open-Meteo (no key), cached for 15 minutes; the desktop page has matching previews, toggles, corner, city search and a refresh button.
- **Hot corners, taskbar, and updates** — resting the mouse in a screen corner triggers an action (summon GGDesk, show desktop, lock, and more), configured per corner. Pin or unpin shortcuts on the taskbar. The updater checks GitHub Releases after startup, verifies SHA-256 before installing, and restarts.
- **Window, tray, and hotkeys** — frameless window with acrylic backdrop, system or manual light / dark theme, configurable global hotkey (default `Ctrl+Alt+G`), per-shortcut hotkeys, a tray menu that can pause all hotkeys, close-to-tray, hide on focus loss, Esc to dismiss, launch at login, start hidden, and several summon positions.
- **Scanning and cleanup** — streaming scan of the Start Menu, Apps list, and custom folders with live progress and cancel; a rule engine (blocklist, ignored directories, size, programming runtimes, low-quality paths) with per-rule toggles; smart main-program candidate selection; smart categorization using local keywords or any OpenAI-compatible model; duplicate detection limited to multiple entries of the same program; broken-entry detection and cleanup.
- **Local data management** — SQLite in WAL mode, soft delete with undo, automatic and manual backups, VACUUM and integrity check, JSON export / import for machine migration, category ordering, and `.lnk` generation.

## Requirements

- Windows 10 or Windows 11 (x64) and the WebView2 runtime (included in Windows 11).
- Desktop fences, hot corners, taskbar pinning, and auto-update have been developed and verified on Windows 11 only; see [Known Limitations](#known-limitations).

## Quick Start

1. Download `GGDeskGo.exe` from [Releases](https://github.com/LceAn/GGDesk/releases) when a release is available, or build it yourself (see [Development](#development)).
2. Run it, then go to **Settings -> Scan programs** and scan the Start Menu and Apps list; tick the entries you want on the launch page.
3. Press `Ctrl+Alt+G` (default, configurable) to summon the window. Right-click the tray icon to exit completely.
4. To tidy up desktop icons, open **Desktop fences** from the title bar (or the guide card on the home page), preview the layout, and click **Arrange desktop icons**. Icons are grouped into titled fences and can be restored to their original positions at any time.

Data and configuration follow the executable: GGDesk walks up from the executable directory and the working directory looking for `data/user_data.db` or `config/config.ini`; if neither is found, it falls back to `%LOCALAPPDATA%\GGDesk`. Use **Settings -> Data management** to export or import when moving to another machine.

## Usage

### Search box direct actions

| Input | What it does |
|---|---|
| `12*34`, `sqrt(16)`, `2^10` | Arithmetic; Enter copies the result |
| `10km to mi`, `100f to c`, `1公斤 转 磅` | Unit conversion |
| `example.com` | Opens the URL |
| `gh wails` | Keyword search ("search GitHub for wails"); common sites are configurable |
| `? 年度总结` | File search by name through the Everything index (Everything must be running) |
| `@ explorer` | Lists open windows and switches to the selected one |
| `> ipconfig /all` | Runs the command in a command prompt |
| Anything else | Falls back to web search (search engine is configurable) |

### Keyboard shortcuts

| Context | Key |
|---|---|
| Summon / hide | `Ctrl+Alt+G` (default, configurable) |
| Focus the search box | `Ctrl+K` or `/` |
| Launch one of the first nine results | `Ctrl+1` ... `Ctrl+9` |
| Move between the search box and the grid | `Tab` |
| Move between results / launch | Arrow keys / `Enter` |
| Step back one level; finally hide the window | `Esc` |
| Help | `F1` (or `?` when the search box is empty) |

### Bring frequent apps to the top

Select **常用优先** in the launcher's sort menu or the default sort setting.
Pins stay at the top of the home grid. GGDesk weighs the existing local launch count
on a logarithmic scale and halves its weight every 14 days after last use.
Hover over a shortcut for its count and last launch date. The grid refreshes on
refocus to keep a second click on the same shortcut.

Exact names and aliases outrank partial matches. A shortcut with the alias `code`
comes before a tool that only contains Code in its path. **热度** still uses lifetime
counts. Changing modes preserves your manual order. Ranking runs locally.

## Configuration

Runtime state lives next to the executable (or in `%LOCALAPPDATA%\GGDesk` when no project directory is found):

| Path | Contents |
|---|---|
| `config/config.ini` | Settings and rule values (hotkey, theme, sort order, scan rules, ...) |
| `config/blocklist.txt`, `config/ignored_dirs.txt`, `config/prog_runtimes.txt`, `config/bad_path_keywords.txt` | Scan rule lists |
| `data/user_data.db` | Shortcuts, categories, settings (SQLite, WAL mode) |
| `data/cache.db` | Icon cache |
| `data/logs/` | Log files |

The settings center has nine pages: General (startup and window, hotkey, appearance, search), Shortcuts (full management table), Mouse corners, Scan programs, Cleanup and dedup, Scan rules, AI model, Data management, and About.

## Project Structure

```text
GGDesk/
├── go-client/            # current implementation: Go + Wails v2
│   ├── main.go           # entry: single instance, window options, embedded frontend
│   ├── app.go            # App bindings, schema migration, scan orchestration, launch
│   ├── *_windows.go      # Windows-specific: icons, COM, hotkeys, tray, desktop, taskbar
│   ├── *_other.go        # stubs for other platforms (compile and tests only)
│   ├── *_test.go         # unit tests and opt-in live experiments
│   ├── frontend/         # Vite frontend (native JS, no framework)
│   │   ├── src/          # main.js (views), style.css, calc.js (arithmetic)
│   │   └── wailsjs/      # generated Wails bindings, do not edit
│   └── launcher-preview.png
├── legacy/               # Python / Qt legacy version, migration reference only
├── config/               # runtime config: config.ini + rule lists (local state)
├── data/                 # local database, logs, backups (local state)
├── README/               # UpdateLog.md, ProjectStructure.md, Roadmap.md
├── CHANGELOG.md
├── ROADMAP.md
└── LICENSE
```

File-by-file responsibilities are listed in [README/ProjectStructure.md](README/ProjectStructure.md).

## Development

Requirements: Go 1.25+ (`go.mod` pins 1.25.13), Node.js 22+, and the Wails CLI v2. Desktop-related capabilities are verified on Windows.

```bash
cd go-client
npm ci --prefix frontend   # install frontend dependencies
wails build                # generate bindings -> build frontend -> build/bin/go-client.exe
go test ./...              # unit tests (this is what CI runs, on Linux)
cd frontend && node --test test/calc.test.mjs   # frontend arithmetic module tests
```

- Frontend bindings (`frontend/wailsjs/`) are generated by `wails build` or `wails generate module`; regenerate and commit them after changing Go binding methods or `frontend/src/main.js`.
- The binary embeds `frontend/dist`, so after changing the frontend, `npm run build` alone is not enough; run `wails build` again.
- Non-Windows code only guarantees that the package compiles and passes unit tests; shell, COM, and desktop features must be verified on a real Windows machine.

## Testing

`go test ./...` covers everything that does not touch the real system: desktop fences use a fake desktop view, GitHub is replaced by a local test server, and configuration and databases use temporary directories. Experiments that move real desktop icons or the real taskbar are skipped by default and only run when named through an environment variable; each first confirms the machine is idle.

| Environment variable | What it does |
|---|---|
| `GGDESK_DESKTOP_LIVE=1` | Read-only listing of real desktop icon positions |
| `GGDESK_DESKTOP_VISIBLE=1` | Attaches fence layers to the real desktop to confirm they are visible |
| `GGDESK_FENCE_LIVE=1` | Arranges the real desktop and restores it (saves every icon position first and verifies all of them at the end) |
| `GGDESK_CORNER_LIVE=1` | Runs "show desktop" and restores it on the real desktop |
| `GGDESK_PIN_LIVE_READ=1` | Read-only query of the real taskbar pin list |
| `GGDESK_PIN_LAB=1` | Pins and unpins once on the real taskbar (four shortcut types) |

See the comment at the top of each `*_test.go` file for the complete list.

The end-to-end harness `harness_test.go` exposes the real App methods over local HTTP using the Wails binding convention, so the built frontend can be driven from a browser without opening a WebView2 window. It only accepts a sandbox directory:

```bash
# Sandbox = a directory containing both data\user_data.db and config\config.ini (copy them from a real profile)
GGDESK_HARNESS=<sandbox dir> GGDESK_HARNESS_PORT=9444 go test -count=1 -run TestHarnessServe -timeout 20m .
# Page at http://127.0.0.1:9444/ ; POST /quit stops it
```

CI ([.github/workflows/test.yml](.github/workflows/test.yml)) runs `npm ci`, the frontend build, and `go test ./...` on Ubuntu with Node 22 and the Go version from `go.mod`.

## Releasing

1. The version lives in `appVersion` in `go-client/app.go`; the About page and the update check read it.
2. `wails build` produces `go-client/build/bin/go-client.exe`; rename it to `GGDeskGo.exe`.
3. Compute `sha256sum GGDeskGo.exe` and save the output as `GGDeskGo.exe.sha256`.
4. Publish a release with tag `vX.Y.Z` and assets `GGDeskGo.exe` and `GGDeskGo.exe.sha256`.
5. Add the release entry to the top of `README/UpdateLog.md`.

Auto-update follows this convention: the tag is the version and the assets are those two files. A release without a checksum file is never installed automatically. During installation the new version first starts as an installer under the name `GGDeskGo.update.exe`, renames the old executable to `GGDeskGo.exe.old` after the old process exits, renames itself to `GGDeskGo.exe`, starts normally, and removes the old file; any failed step rolls back.

## Privacy

GGDesk collects no data. Only two features reach outside the machine: opening URLs or web search (through your browser), and the update check (GitHub public API, no local information sent; can be disabled in settings). File search uses the local Everything interface and stays on the machine. The AI model page talks only to the endpoint you configure, and the key is stored in the local configuration.

`config/` and `data/` hold local state (SQLite database, WAL / SHM files, logs, backups, and `config.ini`). They can contain machine-specific program paths, shortcut targets, and scan rules, so review changes to them before committing.

## Known Limitations

- Desktop fences, desktop widgets, hot corners, taskbar pinning, and auto-update are developed and verified on Windows 11 (26200); Windows 10 and multi-monitor setups have not been tested.
- Taskbar pinning uses the undocumented COM interface that Explorer itself uses (Edge and Chrome use it too). A Windows update may change it; when that happens GGDesk verifies the result, cleans up anything that was not pinned, and asks you to pin the item manually from the Start Menu.
- Desktop fences only move icon positions; they do not create folders or change icons. They cannot arrange the desktop while "Auto arrange icons" is on. Fences cannot yet be dragged, resized, or grouped manually (see the roadmap).
- Desktop widgets can only sit bottom-left or bottom-right and cannot be dragged; their size follows the icon grid. Weather needs a network connection; when it cannot be fetched the last data stays on screen marked "旧数据".
- The "Lock computer" hot-corner action performs a real lock; configure it deliberately.
- Auto-update only reads releases from this repository, following the convention above.

## Documentation

- [CHANGELOG.md](CHANGELOG.md) — release highlights
- [README/UpdateLog.md](README/UpdateLog.md) — detailed per-version notes: what changed, how it was verified, what was not
- [README/ProjectStructure.md](README/ProjectStructure.md) — file-by-file responsibilities
- [README/Roadmap.md](README/Roadmap.md) — current status and planned work
- [ROADMAP.md](ROADMAP.md) — short-, mid-, and long-term plans
- [go-client/README.md](go-client/README.md) — Go / Wails client notes

## License

MIT — see [LICENSE](LICENSE).
