<p align="center">
  <img src="go-client/build/appicon.png" width="128" height="128" alt="GGDesk">
</p>
<h1 align="center">GGDesk</h1>
<p align="center">
  <strong>Launch apps, switch windows and keep tasks on your Windows desktop.</strong><br>
  Windows 10 / 11 x64 · Portable · English / 简体中文
</p>
<p align="center">
  <a href="https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64-setup.exe"><strong>Download v2.0.1 installer</strong></a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64.zip">Portable ZIP</a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/latest/download/GGDeskGo.exe">Standalone EXE</a> ·
  <a href="https://github.com/LceAn/GGDesk/releases/tag/v2.0.1">Release notes &amp; checksums</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

![GGDesk with the Coast theme, top categories and native Windows icons](go-client/launcher-preview.png)

GGDesk brings apps from the Start menu, desktop and folders you choose into one launcher. Press `Ctrl+Alt+K` and type a name, alias or Pinyin initials. For example, give Visual Studio Code the alias `vs` and press Enter to open it from two letters.

## Get started

1. **Install and launch.** Run the [Windows x64 installer](https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64-setup.exe), then open GGDesk from the Start menu. For a portable copy, extract the [ZIP](https://github.com/LceAn/GGDesk/releases/download/v2.0.1/GGDesk-2.0.1-windows-amd64.zip) into an empty, writable folder and run `GGDeskGo.exe`. Both use the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).
2. **Add your apps.** Click the gear in the top left, open **Scan apps**, choose sources and scan. Select the results you want and click **Add to Home**. You can also drop `.exe` or `.lnk` files onto the window.
3. **Try the keyboard.** Press `Ctrl+Alt+G` to bring up the launcher or `Ctrl+Alt+H` to hide it. Inside the window, press `Ctrl+K` or `/` to search, use the arrow keys to select a result and press `Enter` to open it. Press `F1` for help.

**Upgrading a portable or standalone build?** Quit from the system tray, back up `data` and `config`, then replace only [GGDeskGo.exe](https://github.com/LceAn/GGDesk/releases/latest/download/GGDeskGo.exe). Extracting the full ZIP over an existing installation can overwrite your settings.

## Try these searches

| Type | Result |
| --- | --- |
| `@ explorer` | Find an open window and press Enter to switch to it |
| `? project plan` | Find files using a running local copy of Everything |
| `12*34` or `10km to mi` | Calculate or convert, then press Enter to copy the result |
| `! volume` or `vol +5` | Open the volume page or raise the volume by five percentage points on submission |
| `# design` or `: project` | Search imported bookmarks or tagged apps with the respective plugins enabled |

## Make it yours

- **Launcher.** Choose top navigation, a sidebar or a minimal panel. Right-click a shortcut to set an alias, hotkey or working directory. Smart sort uses recent and frequent launches on this PC. When you search, name and alias matches take priority.
- **Home theme.** Choose Clear, Rich frost or Luminous. Use Glass as the background to see the desktop without adding wallpaper. **General → Appearance → Show GGDesk logo** applies across all three layouts.
- **Desktop.** Group recent apps, pinned shortcuts and documents. Add a clock, calendar, weather or Bluetooth battery tile. Drag tiles into place, adjust their scale and color, then lock the layout.
- **Plugins.** Go to **Settings → Plugins → Installed** to open a tool or use its action. Dedicated pages stay in the sidebar; pinning only moves them to the top. Of the 25 bundled plugins, 15 start enabled and 10 are available offline under **Discover**. Search for `!` in the launcher to list enabled plugins.

![Installed plugins with direct actions and persistent sidebar links in dark mode](README/plugins.png)

## Desktop and data

A regular scan leaves Windows desktop icons visible as before. **Migrate desktop** lets you preview items and saves a snapshot while leaving the original files in place. **Scan apps → Restore** reverses the entries added by that migration and restores icon visibility. The snapshot cannot recover deleted files.

The ZIP includes a blank `config/config.ini` so data stays in the extracted folder. The installer build and the standalone EXE use `%LOCALAPPDATA%\GGDesk` if they find no existing configuration or database. Quit before copying the full `data` and `config` folders to another machine. Clipboard favorites are encrypted for the current Windows account and stay on this PC.

App launching and shortcut matching run locally. Weather looks up your city via Open-Meteo. Update checks and manual catalog refreshes contact GitHub. AI sorting and scan review use the model endpoint you configure. The [user guide](README/Guide.md) covers data locations, network access, shortcuts and known limitations.

## Build from source

The [Go client](go-client/README.md) uses Go 1.25.13, Wails v2.12 and Node.js 22+. Run these commands on Windows.

```powershell
cd go-client
npm ci --prefix frontend
wails build
npm --prefix frontend test
go run ./cmd/plugincatalog -check
go test ./...
pwsh -File ./package-windows.ps1
```

Wails writes `go-client/build/bin/go-client.exe`. The packaging script creates a sibling `release-2.0.1` directory with the EXE, portable ZIP and both SHA-256 files. With Inno Setup 6 installed, pass `-Installer` to also compile the per-user installer and its checksum. The earlier Python / Qt implementation lives in [legacy](legacy/) for reference.

[User guide](README/Guide.md) · [Plugin development](go-client/plugins/README.md) · [Project structure](README/ProjectStructure.md) · [Changelog](CHANGELOG.md) · [Roadmap](ROADMAP.md) · [CI](https://github.com/LceAn/GGDesk/actions/workflows/test.yml) · [MIT license](LICENSE)
