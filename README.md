# ZZZ Wallpaper Companion

The default connection port is **8765**. Leave it unchanged unless you know what you are doing. If changed, use the same port in the companion's Settings and Wallpaper Engine's **Companion App** settings section, then restart the companion.

If the configured port cannot be opened, the companion stays in the notification area with a connection warning. **Settings** opens a temporary local recovery page; wallpaper services remain unavailable until you resolve the conflict and restart. The temporary address serves settings only and does not change your configured port. A responding companion is identified by its health endpoint. If an existing companion is unresponsive, check its notification-area icon and, if stuck, end only that companion process in Task Manager before restarting. Other applications are not terminated and ports are not changed automatically.

A small Windows background app for the [Zenless Zone Zero TV wallpaper](https://steamcommunity.com/sharedfiles/filedetails/?id=3333357727) on Wallpaper Engine. It runs in the notification area and lets the wallpaper play YouTube videos, live streams, and playlists.

**You need this companion for YouTube playback.** Without it, the wallpaper shows a message asking you to start it.

The companion does not bundle [yt-dlp](https://github.com/yt-dlp/yt-dlp) or FFmpeg. On first launch it downloads both tools for your CPU and verifies their published SHA-256 checksums. yt-dlp is kept updated automatically. FFmpeg is used only when a live stream must be converted from H.264/AAC HLS to Wallpaper Engine-compatible VP8/Opus WebM.

Version 1.2 adds backward-compatible lyrics and system-statistics APIs while retaining protocol v2. Lyrics are resolved through LRCLIB with a NetEase fallback and cached locally. System statistics are sampled once per second in one background goroutine, so API reads do not trigger system queries.

## Quick start

1. **Get the wallpaper** from the [Steam Workshop](https://steamcommunity.com/sharedfiles/filedetails/?id=3333357727) and apply it in Wallpaper Engine.

2. **Download** the [latest release](https://github.com/Garruvex/zzz-wallpaper-companion/releases/latest) for your PC (`amd64` for most PCs, `arm64` for ARM Windows such as Surface).

3. **Run** the executable. No installer — put it anywhere you like.

4. **Use the wallpaper.** The companion starts in the notification area (system tray). YouTube should work once it is running.

On first launch the companion downloads yt-dlp in the background. Give it a moment if playback does not work immediately.

## Requirements

- Windows 10 or later (`amd64` or `arm64`)
- Internet access (initial yt-dlp download and YouTube resolution)

## Tray menu

Right-click the notification-area icon. Double-click opens settings.

| Item | What it does |
| --- | --- |
| **Settings** | Open the settings page in your browser |
| **Start with Windows** | Toggle automatic launch after sign-in |
| **Automatic updates** | Toggle installing new companion versions on the next start |
| **Check for updates** | Check for a new companion version now |
| **Update YouTube downloader** | Update yt-dlp now |
| **Games** | Open the Game tab |
| **Open games folder** | Open the folder holding your games and saves |
| **Open data folder** | Open the companion data folder in Explorer |
| **Quit** | Stop the companion |

## Settings

Open **Settings** from the tray menu, or go to `http://127.0.0.1:8765/settings`.

| Setting | Default | Notes |
| --- | --- | --- |
| Language | Windows language | `English`, `简体中文` or `繁體中文`; follows the Windows display language until you choose one (kept in `language.json` in the data folder) |
| Companion Port | `8765` | Must match what the wallpaper expects. Restart after changing. |
| Video Resolution | `720` | `360`, `480`, `720`, or `1080` |
| Live Stream Resolution | `360` | `240`, `360`, `480`, or `720`; higher values use substantially more CPU |
| YouTube Downloader Update Channel | `nightly` | `nightly` (recommended) or `stable` |
| Start with Windows | Off | Starts in the tray after sign-in |
| Automatic Updates | On | New versions install the next time the companion starts |

## Game controller and play mode (optional)

For wallpapers that embed a game emulator. The companion reads Xbox-style (XInput) controllers and sends button states to the wallpaper at `GET /api/v1/input` (server-sent events). It only polls while a wallpaper is listening.

**Play mode** (`POST /api/v1/input/play-mode`, `{"enabled": true, "capture": "desktop"}`) is turned on by the wallpaper while its game channel is open. While the game has the input ("captured"), the controller and these keys go to the game only: arrow keys, X (A), Z (B), C (Y), D (X), A (L), S (R), Enter (Start), Backspace (Select). Other apps don't receive those keys; every other key works as normal, and a game key pressed together with Ctrl, Alt, Shift or the Windows key is never taken (so Win+arrows, Ctrl+C, Alt+Enter keep working). `capture` decides when that is:

- `desktop` (default): while the desktop has focus. Click the wallpaper to play; switching to any window pauses. **Pause/Break** toggles it from anywhere.
- `key`: only after **Pause/Break** turns it on.
- `always`: whenever play mode is on.

While the game has the input, the game keys are reserved as Windows hotkeys, so other apps don't act on them: a press arrives as the hotkey and its release through Windows Raw Input (a key another app already reserved stays shared, and is read through Raw Input alone). Pause/Break is reserved while play mode is on. Nothing listens outside play mode, and no key other than the game keys and Pause is ever looked at. Each state includes `captured` and a timestamp (`at`) so the wallpaper can show its state and input lag.

**Games page:** tray menu › **Games** (or `http://127.0.0.1:<port>/games`). Drop game files onto it to add them; a file that is the same game as one already there (same SHA-1) reuses that game and its saves. **Play on TV** tells the wallpaper which game to put in its deck (`GET`/`POST /api/v1/games/current`). Per game you can download or import the save, go back to one of the last three resume points, reset progress, or remove the game. Nothing is deleted on its own: replaced files move to the game's `backups` folder and removed games to `roms/.removed`. The Games tab's **Storage** section has a **Clean up storage** button that, after a warning showing the sizes, permanently deletes `roms/.removed` (removed games with their saves) and the weather map's `map-tiles` for good; games in the Library, their saves and their backups are never touched (`GET /games/cache`, `POST /games/cache/clear` with `{"confirm":true}`; page routes, not part of the wallpaper API contract). "On shelf" decides which games get one of the wallpaper's 14 shelf tapes (`shelf` in `cart.json`; games you never asked about fill free tapes in title order, and the list reports the outcome as `onShelf`). A reset or import raises the game's revision (`rev` in `cart.json`); saves the wallpaper sends with an older `X-Cart-Rev` are refused, so a game still running can't write its old progress back.

**Game cartridges:** the tray menu has **Open games folder** (`%LOCALAPPDATA%\ZZZWallpaperCompanion\roms`). Each game is a folder there holding `game.<ext>` (`.gba`, `.gbc`, `.gb`, `.nes`, `.sfc`, `.smc`, `.md`, `.gen`, `.smd`, `.sms`, `.gg`), its save (`save.sav`, or `save.srm` for SNES and Sega, previous copy kept as `.bak`), `state.state` (older copies `state-1` to `state-3`, at least 10 minutes apart), and optionally `label.png` and `cart.json` (`{"title", "color"}`). Game files dropped loose into the folder are moved into a cartridge folder of their own, with any `Game.sav`/`Game.state` from earlier versions. `GET /api/v1/carts` lists cartridges; `GET /api/v1/carts/<id>/rom|save|state|label` reads a file and `POST .../save|state` writes one. Nothing outside the cartridge folders can be read or written.

## Troubleshooting

**Wallpaper says "Start the optional localhost companion"**

- Make sure `zzz-wallpaper-companion.exe` is running (check the notification area).
- Confirm the port in settings is `8765` (the wallpaper default).

**YouTube still does not play**

- Wait a minute on first run while yt-dlp downloads.
- Open **Open data folder** from the tray menu and check `companion.log` for errors.
- Try **Update YouTube downloader** from the tray menu.

**Port already in use**

- Change the companion port in settings, then restart the companion.
- The wallpaper must use the same port (default `8765`).

**Clean reset**

- Quit the companion, delete `%LOCALAPPDATA%\ZZZWallpaperCompanion`, and run again. Settings and yt-dlp will be re-downloaded.

## Data folder

### Street-map tiles (v1.2.1)

The wallpaper's weather map loads visible OpenStreetMap tiles through the companion's loopback-only `/api/v1/map-tiles/{z}/{x}/{y}` endpoint. Requests identify ZZZ Wallpaper Companion and its project contact URL. Successful tiles are cached in `map-tiles/` under the data folder according to upstream HTTP cache headers, with a seven-day fallback. Expired tiles use conditional requests. Provider refusals and rate limits pause upstream requests for at least an hour; refused responses are never cached as map images. No offline download or prefetch feature is provided.

The updated wallpaper requires the `mapTiles` health capability; older companion builds show an update message rather than requesting public tiles directly.

```
%LOCALAPPDATA%\ZZZWallpaperCompanion\
```

| File | Purpose |
| --- | --- |
| `settings.json` | Port, resolution cap, yt-dlp channel |
| `yt-dlp.exe` | Downloaded resolver |
| `ffmpeg.exe` | Verified live-stream transcoder downloaded on first launch |
| `companion.log` | Runtime log |

Deleting the executable does not remove this folder.

---

## Developer reference

### API

The server binds to `127.0.0.1` only. Non-loopback requests are rejected, and so is any `Host` other than `localhost` or `127.0.0.1`. Browser `Origin` headers must be `localhost` or `127.0.0.1` with a port. Wallpaper Engine sends `Origin: null`, which is accepted only for the operations listed in `internal/companion/access.go`; add an operation there before the wallpaper calls it. Pages cannot be shown in a frame.

#### `GET /api/health`

```json
{
  "ready": true,
  "name": "zzz-wallpaper-companion",
  "protocolVersion": 2,
  "version": "1.1.0",
  "protocolMin": 2,
  "protocolMax": 2,
  "ytDlpReady": true,
  "ffmpegReady": true
}
```

#### `GET /api/youtube/resolve?id=VIDEO_ID`

Resolves a video or live stream.

```json
{
  "videoUrl": "https://...",
  "audioUrl": "https://...",
  "videoFormatId": "248",
  "audioFormatId": "251",
  "extension": "webm",
  "width": 1280,
  "height": 720,
  "videoCodec": "vp9",
  "audioCodec": "opus",
  "title": "Example",
  "isLive": false,
  "muxed": false,
  "expiresAt": 1754512345
}
```

`audioUrl` is omitted when `muxed` is `true`. `expiresAt` is a Unix timestamp when available.

#### `GET /api/youtube/playlist?id=PLAYLIST_ID`

Returns up to 500 playlist entries (IDs only).

```json
{
  "id": "PLxxxxxxxx",
  "items": [
    { "id": "dQw4w9WgXcQ", "title": "Example", "duration": 212 }
  ]
}
```

#### `GET /api/settings` · `POST /api/settings`

Read or update settings. POST body:

```json
{
  "port": 8765,
  "maxHeight": 720,
  "updateChannel": "nightly",
  "launchOnStartup": false,
  "transcodeHeight": 360,
  "autoUpdate": true
}
```

Response includes `restartRequired: true` when the port changes.

Live transcoding supports 240p, 360p, 480p, 720p, and experimental 1080p. The
companion scales its WebM bitrate with the selected resolution; 1080p targets
4 Mbps and can require substantially more CPU than the lower settings.

Other routes: `GET /settings` (web UI), `GET /` (redirects to settings).

#### `POST /api/v1/heartbeat`

Checks companion availability and protocol compatibility while creating or
refreshing the wallpaper session. When `keepStreamAlive` is true, the session
also holds the YouTube relay lease. The wallpaper sends a random `sessionId`
every five seconds, and transcoded streams are cancelled if that heartbeat
stops for 20 seconds.

```json
{ "sessionId": "random-session-id", "keepStreamAlive": true, "protocolMin": 2, "protocolMax": 2, "wallpaperVersion": "1.2.2" }
```

The companion rejects non-overlapping protocol ranges with HTTP 426 and tells
the wallpaper which component needs to be updated.

`POST /api/youtube/heartbeat` remains an alias for older wallpaper versions.

### Companion updates

The companion checks the latest stable GitHub release once per day when
automatic updates are enabled. It only stages releases whose protocol range
overlaps the running companion, downloads the build for the current Windows
architecture, and verifies its SHA-256 checksum from the release manifest.
The staged build installs on the next companion restart, keeps one rollback
executable, and must confirm that its localhost server started successfully or
the helper restores the previous build. The tray menu also provides a manual
update check.

### Build from source

Requires Go 1.26.12+.

The recommended Windows build command reads the version from `internal/companion/app.go`, runs
the tests once, embeds a UTC timestamp build number, and creates versioned
amd64 and arm64 GUI executables in `dist`:

```powershell
.\build.ps1
```

The build number and architecture can be supplied explicitly for a reproducible
release build:

```powershell
.\build.ps1 -BuildNumber 42 -Architecture amd64
```

```powershell
go test ./...
go build -ldflags "-H=windowsgui" -o dist\zzz-wallpaper-companion.exe ./cmd/companion
```

`build.ps1` embeds the icon, an application manifest and version info (Properties ›
Details) from `winres/winres.json`, stamping in the version from `app.go`; it generates
`cmd/companion/rsrc_windows_*.syso` with `go-winres`. For a plain `go build`, run
`go generate ./cmd/companion` first.

For development (console output), omit `-H=windowsgui`:

```powershell
go build -o dist\zzz-wallpaper-companion.exe ./cmd/companion
```

Set `ZZZ_COMPANION_DATA_DIR` to use an isolated data directory during development.

GitHub Actions runs tests and builds `amd64` and `arm64` binaries on every push and pull request. Publish a [GitHub release](https://github.com/Garruvex/zzz-wallpaper-companion/releases) to make them available for download.

### Code layout

- `cmd/companion` contains only the executable entry point and Windows executable resources.
- `internal/companion` owns application startup, the local API, media relay, settings, updates, tray, and platform lifecycle.
- `internal/lyrics` owns lyric providers, parsing, cancellation, and caching.
- `internal/systemstats` owns the background system sampler and platform collectors.

Feature services are kept independent from HTTP handlers so they can be tested
and extended without depending on the executable or tray implementation.

### Security

- HTTP API is loopback-only.
- CORS allows `http://127.0.0.1:*` and `http://localhost:*` only.
- yt-dlp is downloaded over HTTPS and verified against the upstream SHA-256 checksum.

## License

Companion source is [MIT](LICENSE). yt-dlp is downloaded separately from its upstream project and remains subject to its own licenses.


## Important Dates

Companion Settings → **Important Dates** opens a date picker and editable birthday/event list. Save, edit or delete entries without typing a special format. Repeat yearly is optional. Wallpaper v1.5.0 caches the last successful list and continues displaying it offline. Existing wallpaper dates are merged once into the companion. Refresh the editor after migration if it reports that dates changed in another window. Dates are stored locally in `dates.json`; calendar editing requires companion v1.3.0.

`GET /api/v1/dates` returns `{version:1, revision, events}`. `POST /api/v1/dates` saves a validated full list using the current revision; stale revisions return 409. Maximum 500 dates. Invalid or unreadable data never silently replaces a saved list.

## Public holidays

Open Settings → **Public Holidays** to choose a country and optional state/province. Save to apply the calendar within a minute. Choose **Off** to stop showing holidays.

Taiwan uses its official government office calendar. China uses holiday-cn and includes adjusted workdays. Other countries use Nager.Holidays; only public holidays are shown. Regional choices list states/provinces with public holidays in the current year.

Calendars refresh weekly and are cached in `holidays.json` beside the companion settings. Failed updates keep the last good data. The wallpaper keeps its own offline copy and has bundled Taiwan/China calendars. Unpublished years stay unavailable; dates are never repeated into future years.

Nager’s API permits private/non-profit projects; commercial use requires sponsorship: [terms](https://nagerholidays.com/legal/termsofservice). Region names come from Unicode CLDR; its license is included in `internal/companion/UNICODE_LICENSE.txt`.

Experimental PSP imports/playback are locked by default: PSP files are refused, PSP games already in the library are greyed out, and the wallpaper is never given one. Once unlocked they work with the matching EmulatorJS 4.3.0 prerelease wallpaper build. OpenGL rendering is enabled; GTA Vice City Stories has a known intro hang.
