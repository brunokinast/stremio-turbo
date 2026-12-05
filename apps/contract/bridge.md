# The bridge: how the UI talks to an app

Stremio Turbo's features live once, in the shared UI (`ui/`) and engine (`engine/`). Each native app (`apps/windows`, `apps/android`) is a thin host: it starts the engine, shows the UI in a web view, plays video with a player behind it, and answers the UI over this bridge. `bridge.schema.json` is the source of truth for every message; this page explains it.

## The envelope
The UI finds the bridge at `globalThis.chrome.webview` (WebView2's object on Windows; the Android app defines the same object). Messages are JSON strings.

| Direction | Message |
|---|---|
| UI → app, once at start | `{id: 0, type: 3}` (INIT) |
| app → UI, the answer | `{id: 0, object: 'transport', type: 3, data: {transport: {properties: [[], ['', name, '', value], ...], signals: [], methods: [['onEvent', '']]}}}` |
| UI → app, a call | `{id: 0, type: 6, args: [method, ...args]}` (INVOKE_METHOD) |
| app → UI, an event | `{id: 1, object: 'transport', type: 1, args: [name, arg]}` (SIGNAL) |

INIT's properties carry the app's version, the engine's URL and its **capabilities**: flags that switch UI features on (`cacheDirectoryPicker`, `nativeAssSubtitles`, …). A platform difference is a capability, never a platform check in the UI.

## Player messages
The player half speaks mpv's vocabulary, whatever the player: `mpv-observe-prop` (the app then sends `mpv-prop-change` on every change), `mpv-set-prop`, `mpv-command` (`loadfile`, `stop`), and `mpv-event-ended` when a file ends. An app with another player (Media3 on Android) translates these names.

## Android notes
- **The shim:** a document-start script (androidx.webkit) defines `chrome.webview` on the engine's origin (`http://127.0.0.1:11470`, which serves the UI at `/web/`) and on a development URL's origin only; messages travel over a `WebMessageListener`.
- **Development mode:** started with the `webui-url` extra, the app loads that page and starts no engine (what `mise run test:contract android` uses, like Windows' `--development`).
- **The app owns the output:** the UI's `vo` and `hwdec` (and `vf`, `audio-spdif`) are ignored. Each file starts with `vid=no`; at `FILE_LOADED` the app picks `mediacodec_embed` (hardware, HDR passthrough) or `gpu-next` with software decoding (Dolby Vision profile 5, a codec the device can't decode, or a decoder that fails to start), then selects the video. The UI never sees the transient `vid` / `track-list` changes. Software decoding is announced with `player-software-decoding` (a reason code); the UI shows the notice.
- **`fullscreenPlayer`:** the UI enters fullscreen when the player opens and leaves it with the player, with no fullscreen button anywhere; the app hides the system bars and turns to landscape (portrait for a picture taller than wide). Back walks the UI's routes, so one press leaves the player. The UI fits the picture inside the safe area unless the user lets it use the camera area, and sends the margins as `video-margin-ratio-*`, which the app applies to the video view's layout (not to mpv).
- **`softwareDolbyVision5`:** mpv has no hardware path for Dolby Vision profile 5 here, so smart play tests releases with an HDR10 base layer first.
- **`backgroundDownloads`:** the engine keeps downloading after the app closes (Windows: it outlives the app until downloads finish). Android leaves it out: its engine stops with the app, and the Downloads screen says so while something downloads.
- **Subtitles:** on `mediacodec_embed` mpv can't draw on the frame, so the app draws the current text line (`sub-text/ass`) natively between the video and the UI, following `sub-scale`, `sub-pos`, the colours and `sub-bold`. On `gpu-next` mpv draws them itself.

## Required and optional
Every entry in the schema is `required` or not. An app must implement every required method, signal, property and command. An optional method is tied to a capability or simply ignored by an app without the feature (the `discord-*` methods, for example).

## The checks
- `ui/tests/bridgeContract.test.js`: the UI uses exactly what the schema lists (part of `mise run test:ui`).
- `apps/windows/src/stremio_app/contract.rs`: the Windows app accepts every required mpv property with the schema's type and sends a handshake the schema knows (`mise run test:windows`).
- `conformance/`: a page that drives a real app through the bridge with a test clip (`media/test.mkv`): INIT, play, observe, pause, seek, tracks, speed, end of file, start offset, stop, fullscreen. `mise run test:contract windows` or `android` (build the app first; close Stremio Turbo for the Windows run). CI runs it on Windows with `--vo=null` (no GPU).

## Changing the bridge
1. Change `bridge.schema.json` first.
2. Change the UI and every app in the same commit.
3. Extend the conformance page when the change is behaviour an app must get right.

## Shared defaults
- `engine-defaults.json`: how every app starts the engine: `env` (loopback only, ports, no speed limits), `app` (data folder, log, web UI folder, owner process, as placeholders each app fills) and `dev` (for a development UI). `scripts/dev.ps1` reads it too, and both apps test that their engine URL is its address and port. Readiness stays per app: Windows reads the URL the engine prints on stdout (it runs as a separate process), Android polls `/settings` (the engine runs in the app's process).
- `player-defaults.json`: mpv options every app applies, `init` before the user's mpv.conf and `enforced` after it. Display and HDR output settings stay in each app.
