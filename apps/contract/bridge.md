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
- `engine-defaults.json`: the environment every app starts the engine with (loopback only, ports, no speed limits), before its own paths.
- `player-defaults.json`: mpv options every app applies, `init` before the user's mpv.conf and `enforced` after it. Display and HDR output settings stay in each app.
