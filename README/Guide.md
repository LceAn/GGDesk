# GGDesk user guide

[Back to GGDesk](../README.md) · [简体中文](Guide.zh-CN.md)

## Usage

### Extensions

**Settings → Plugins** opens on **Installed**. Choose **Open** or the action on the row. Find the remaining offline packages under **Discover**. If a search matches only outside the current view, press Enter to keep the query and switch to the matching results.

Enabled tools with dedicated pages stay in the sidebar. Pinning changes their order, not their visibility. Type `!` in the launcher to list enabled plugins. Calculator & units, Taskbar pinning and Run as another user have their own pages.

| Group | Enabled on first use | Optional installs |
|---|---|---|
| Desktop | Hot corners | Desktop groups, widgets, notes & tasks, system monitor, edge launcher |
| Productivity | Usage & smart sort, shortcut options, AI sorting & review | Clipboard history, tags & folders, shortcut archive |
| Search | Calculator & units, web search, file search, window switcher, run a command | Browser bookmarks |
| System | Volume, language, system actions, run as another user, taskbar pinning, automatic update checks | Rules & icon cache |

- First-run defaults preserve existing actions. Launching the client does not submit commands or AI requests, or change volume. Removed and disabled tools stay off across restarts. About always supports manual checks.
- Pin notes, tasks and system metrics independently. Use the edge launcher for recent, frequent, pinned or grouped shortcuts. Tiles support five finishes, custom colors and 75%, 100% or 125% scale.
- Shortcut options include custom icons, working directories and source badges. Apply multiple tags or browse by actual folder. Smart sort keeps pins first and factors in launch count and recency.
- Archives cover newly generated shortcuts, with batch verification and non-overwriting restores. Review rules before importing. AI scan review only suggests deselection, requires confirmation, and does not delete files.
- Bookmarks are imported manually. Clipboard text is read on request, without a listener. Saved favorites are encrypted for the current Windows account. The language switch preserves file and category names.

See the [plugin guide](../go-client/plugins/README.md) for the manifest, examples and contribution workflow.

### Scan apps

**Regular scans** can combine the Start Menu, desktop shortcuts, Store apps and a custom folder. They never hide desktop icons.

Drop a folder or browse for one and optionally include its `.lnk` files. Stop a running scan to keep partial results. The list shows 60 entries per page. Combine search, source and status filters. Batch selection, category changes, imports and exports affect matches across pages and leave filtered-out entries alone. When there are multiple executable candidates, you can choose the main one.

**Add to Home** inserts new targets only. Names, categories and arguments in your library are preserved. The same program with different launch arguments can have separate entries. **Generate shortcuts** only writes files unless you enable adding them to the launcher in the output settings. Name collisions get a numeric suffix. Scan rules control initial selections, file sizes and uninstaller filtering.

**Migrate desktop** previews Windows shortcuts, folders, files and system icons with their icons and categories. New entries are classified locally by name, target and file type. Reused entries keep their categories. Older snapshots receive a one-time update for unchanged, newly added entries still in the default category. The Desktop tab groups entries by editable category, except when searching, manually sorting or using minimal mode.

Choose whether to show Windows desktop icons after migration. GGDesk commits a snapshot first and leaves files in place. New desktop items inherit the visibility setting but are not automatically added. Settings → General has separate switches for Windows desktop icons and the GGDesk mark. With a snapshot active, Scan apps also provides visibility and icon refresh controls. Neither undoes migration.

Use **Restore** under Settings → Scan apps, even after restarting. This restores icon visibility and undoes the new records created by the migration, keeping preexisting, subsequently added and retargeted entries. The snapshot is not a file backup and does not overwrite manually changed positions. To show the icons directly in Windows, right-click the desktop and choose View → Show desktop icons.

### Home theme

For a see-through launcher without wallpaper or an inset panel, open **Settings → Home theme**, select **Glass**, choose **Clear**, **Rich frost** or **Luminous**, and click **Apply**. The three glass options change the material without replacing your picture, spacing or icons. Adjust frosting, density, highlights and corners under **Surface**.

![Rich frost preview and surface controls with the Glass background](glass.png)

**Settings → General → Appearance → Show GGDesk logo** applies across layouts. New profiles show the logo by default. Upgrades keep an explicit preference. **General → Search** can keep the search field visible, with a category picker in the top layout. Minimal mode keeps search on demand. Use `Ctrl+F` to focus the filter when scan results are visible.

Desktop grids and widgets never change the system wallpaper. With a single monitor and a static fill or stretched background, glass can sample the local Windows wallpaper cache after a move. Other configurations use a translucent backing. No screen capture is used.

Open **Settings → Home theme** or right-click empty space on the launcher. Pick a preset or a local image (JPG, PNG, WebP, AVIF or BMP, up to 32 MB). Preview changes before applying. Choose image fit, position, saturation, blur, opacity and an optional accent sampled from your photo. Windows 11 controls outer window corners separately from the in-app radius.

Switching presets or restoring defaults keeps your custom photo available. To remove GGDesk’s copy, click the trash icon beside the image picker and apply. The source file and the Windows wallpaper are unaffected. Migrate `data/appearance/` along with your configuration; database backups include neither.

### Search box direct actions

| Input | What it does |
|---|---|
| `!`, `! bookmarks`, `# design`, `: project` | List enabled plugins, filter plugins, search bookmarks and tags with the relevant extensions enabled |
| `vol 40`, `vol +5`, `mute` | Set volume, adjust volume or mute on submission |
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
| Hide only | `Ctrl+Alt+H` |
| Summon and search | `Ctrl+Alt+K` |
| Open settings | `Ctrl+,` or `Ctrl+I` |
| Focus the search box | `Ctrl+K` or `/` |
| Launch one of the first nine results | `Ctrl+1` ... `Ctrl+9` |
| Move between the search box and the grid | `Tab` |
| Move between results / launch | Arrow keys / `Enter` |
| Step back one level; finally hide the window | `Esc` |
| Help | `F1` (or `?` when the search box is empty) |

## Configuration

GGDesk looks for `config/config.ini` or `data/user_data.db` in the working directory and its parents, then the executable directory and its parents. It falls back to `%LOCALAPPDATA%\GGDesk`.

| Path | Contents |
|---|---|
| `config/config.ini` | Settings and rule values (hotkey, theme, sort order, scan rules, ...) |
| `data/appearance/` | Local JPEG copy of the custom background (no source path) |
| `config/blocklist.txt`, `config/ignored_dirs.txt`, `config/prog_runtimes.txt`, `config/bad_path_keywords.txt` | Scan rule lists |
| `data/user_data.db` | Shortcuts, categories, settings (SQLite, WAL mode) |
| `data/cache.db` | Icon cache |
| `data/plugins/` | Installed packages and manually refreshed plugin catalog |
| `data/extensions/`, `data/bookmarks.json` | Notes, archives and manually imported bookmarks |
| `data/logs/` | Log files |

Even in portable mode, clipboard favorites stay in `%LOCALAPPDATA%\GGDesk\data\extensions\ggdesk.clipboard`, encrypted for the current Windows account. Quit and back up both `data` and `config` before moving the app.

Settings shows pinned plugin pages alongside core settings. Removing a plugin keeps its local data. Database backups are not a full backup of extension files, system clipboard history or all preferences.

## Privacy

Opening URLs and web searches use your browser. Update checks, manual catalog refresh and online plugin installation use GitHub. When enabled, the weather widget queries Open-Meteo by city. Everything file searches and Bluetooth battery readings stay local. The AI model page connects to the endpoint you configure and stores its key locally. AI review requires confirmation and sends selected item numbers, titles and program filenames, without full paths or launch arguments. Search plugins display their site domains and open the browser only on submission.

`config/` and `data/` hold local state (SQLite database, WAL / SHM files, logs, backups, and `config.ini`). They can contain machine-specific program paths, shortcut targets, and scan rules, so review changes to them before committing.

## Known Limitations

- Desktop fences, desktop widgets, hot corners, taskbar pinning, and auto-update are developed and verified on Windows 11 (26200); Windows 10 and multi-monitor setups have not been tested.
- Taskbar pinning uses the undocumented COM interface that Explorer itself uses (Edge and Chrome use it too). A Windows update may change it; when that happens GGDesk verifies the result, cleans up anything that was not pinned, and asks you to pin the item manually from the Start Menu.
- The legacy icon organizer in Advanced requires Windows "Auto arrange icons" to be off. Its grouping backdrops are separate from draggable smart grids.
- Tile width follows the desktop icon grid. Weather needs a network connection; when unavailable, cached values are shown as stale.
- The "Lock computer" hot-corner action performs a real lock; configure it deliberately.
- Auto-update only reads releases from this repository and verifies the SHA-256 checksum before installation.
