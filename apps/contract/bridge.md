# The bridge: how the UI talks to an app

Stremio Turbo's features live once, in the shared UI (`ui/`) and engine (`engine/`). Each native app (`apps/windows`, `apps/android`, `apps/linux`) is a thin host: it starts the engine, shows the UI in a web view, plays video with a player behind it, and answers the UI over this bridge. `bridge.schema.json` is the source of truth for every message; this page explains it.

## The envelope
The UI finds the bridge at `globalThis.chrome.webview` (WebView2's object on Windows; the Android and Linux apps define the same object). Messages are JSON strings.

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
- **The shim:** a document-start script (androidx.webkit) defines `chrome.webview` on the engine's origin (`http://127.0.0.1:11470`, which serves the UI at `/web/`) and on a development URL's origin only; messages travel over a `WebMessageListener`. Like the Windows app, it also defines `window.qt.webChannelTransport`: stremio-video only skips the server's transcoder (HLS, H.264 1080p) for files the WebView's `<video>` can't play when that object exists, and mpv plays every format.
- **Development mode:** started with the `webui-url` extra, the app loads that page and starts no engine (what `mise run test:contract android` uses, like Windows' `--development`).
- **The app owns the output:** the UI's `vo`, `hwdec` and `audio-spdif` are ignored. Each file starts with `vid=no`; at `FILE_LOADED` the app picks `mediacodec_embed` (hardware, HDR passthrough) or `gpu-next` with software decoding (Dolby Vision profile 5, a codec the device can't decode, or a decoder that fails to start), then selects the video. The UI never sees the transient `vid` / `track-list` changes. Software decoding is announced with `player-software-decoding` (a reason code); the UI shows the notice.
- **`fullscreenPlayer`:** the UI enters fullscreen when the player opens and leaves it with the player, with no fullscreen button anywhere; the app hides the system bars and turns to landscape (portrait for a picture taller than wide). Back walks the UI's routes, so one press leaves the player. The UI fits the picture inside the safe area unless the user lets it use the camera area, and sends the margins as `video-margin-ratio-*`, which the app applies to the video view's layout (not to mpv).
- **`softwareDolbyVision5`:** mpv has no hardware path for Dolby Vision profile 5 here, so smart play tests releases with an HDR10 base layer first.
- **`backgroundDownloads`:** the engine keeps downloading after the app closes (Windows: it outlives the app until downloads finish). Android sets it: kept files go on in a user-initiated job (Android 14+) or a foreground service (10–13), with the app out of sight only on Wi-Fi; the notification says "Waiting for Wi-Fi" otherwise (research/findings/53).
- **Subtitles:** on `mediacodec_embed` mpv can't draw on the frame, so the app draws the current text line (`sub-text/ass`) natively between the video and the UI, following `sub-scale`, `sub-pos`, the colours and `sub-bold`. On `gpu-next` mpv draws them itself.

## Linux notes
- **The shim:** a document-start script in the top frame defines `chrome.webview` over a WebKit message handler. Each message carries a token only that script knows, so another frame can't use the bridge. It also defines `window.qt.webChannelTransport`, as on Android.
- **The app owns the output:** the UI's `vo` is ignored (always `gpu-next`), and `hwdec` `auto-copy` becomes `auto`: mpv draws on its own surface below the page, so frames stay on the GPU.
- **`media.status`, `media.metadata`, `media-key`:** the desktop's media controls (MPRIS).

## Required and optional
The tables at the end list every entry. Every entry in the schema is `required` or not. An app must implement every required method, signal, property and command. An optional method is tied to a capability or simply ignored by an app without the feature (the `discord-*` methods, for example).

## The checks
- `ui/tests/bridgeContract.test.js`: the UI uses exactly what the schema lists (part of `mise run test:ui`).
- `apps/windows/src/stremio_app/contract.rs`: the Windows app accepts every required mpv property with the schema's type and sends a handshake the schema knows (`mise run test:windows`). The Linux app builds the same file, so the same checks run on it (`mise run test:linux`).
- `apps/android/.../PlayerPropsTest.kt`: the Android app accepts every required mpv property with the schema's type, and nothing outside the schema (`mise run test:android`).
- `conformance/`: a page that drives a real app through the bridge with a test clip (`media/test.mkv`): INIT, play, observe, pause, seek, tracks, speed, end of file, start offset, the in-place swap (`loadfile replace`), the start hold (`cache-pause-initial`, `cache-pause-wait`), stop, fullscreen. `mise run test:contract windows`, `linux` or `android` (build the app first; close Stremio Turbo for the Windows and Linux runs). CI runs it on Windows with `--vo=null` (no GPU).

## Changing the bridge
1. Change `bridge.schema.json` first.
2. Change the UI and every app in the same commit.
3. Extend the conformance page when the change is behaviour an app must get right.

## Shared defaults
- `engine-defaults.json`: how every app starts the engine: `env` (loopback only, ports, no speed limits), `app` (data folder, log, web UI folder, owner process, as placeholders each app fills) and `dev` (for a development UI). `scripts/dev.ps1` reads it too, and both apps test that their engine URL is its address and port. Readiness stays per app: Windows reads the URL the engine prints on stdout (it runs as a separate process), Android polls `/settings` (the engine runs in the app's process).
- `player-defaults.json`: mpv options every app applies, `init` before the user's mpv.conf and `enforced` after it. Display and HDR output settings stay in each app.

## Reference
<!-- tables: generated from bridge.schema.json by ui/tests/bridgeTables.js -->

### INIT properties (capabilities)
| Name | Type | Required | Meaning |
|---|---|---|---|
| `audioPassthrough` | boolean |  | capability: audio-spdif passthrough works |
| `backgroundDownloads` | boolean |  | capability: the engine keeps downloading after the app closes (Windows: it outlives the app until downloads finish; Android: a background job on Wi-Fi). Without it downloads stop with the app, and the Downloads screen says so |
| `bridgeVersion` | string | yes | the schema version ("version" above) the app answers; the conformance page checks it |
| `cacheDirectoryPicker` | boolean |  | capability: pick-cache-directory works |
| `externalDisplay` | boolean |  | capability: the app moves the video to a second screen by itself (HDMI, Smart View / Miracast) and sends external-display; the phone stays the remote |
| `fullscreenPlayer` | boolean |  | capability: the player is always fullscreen (a phone): the UI enters fullscreen while the player is open, leaves it with the player and offers no fullscreen toggle |
| `gpuVideoProcessing` | boolean |  | capability: mpv-set-gpu-video-processing works |
| `mirrorScreen` | boolean |  | capability: the app can open the system's screen mirroring picker (open-cast-picker): Smart View / cast settings on Android, the Cast panel (Win+K) on Windows |
| `mpvConfig` | string |  | capability (present = supported): the user's mpv.conf path; pick-mpv-config and reset-mpv-config work |
| `nativeAssSubtitles` | boolean |  | capability: the player renders ASS styling itself |
| `nativeInterfaceScale` | boolean |  | capability: win-set-interface-scale works |
| `nearbyScreens` | boolean |  | capability: the app can search Wi-Fi Direct for screens that only take mirroring (find-nearby-screens) |
| `shellVersion` | string | yes | the app's version |
| `softwareDolbyVision5` | boolean |  | capability: Dolby Vision profile 5 plays only with software decoding here (battery, heat), so smart play prefers releases with an HDR10 base layer |
| `streamingServerUrl` | string | yes | the engine's URL, empty if the app runs none |

### Methods (UI → app)
| Method | Args | Required | Capability | Meaning |
|---|---|---|---|---|
| `app-ready` | none | yes |  | the UI is up; the app may now send queued open-media / open-torrent |
| `autoupdater-notif-clicked` | none |  |  | the user accepted the update offered by autoupdater-show-notif |
| `discord-clear-activity` | {} |  |  |  |
| `discord-connect` | {} |  |  | Discord rich presence; an app without it ignores the discord-* methods |
| `discord-disconnect` | {} |  |  |  |
| `discord-set-activity` | {activity fields} |  |  |  |
| `find-nearby-screens` | none |  | `nearbyScreens` | search Wi-Fi Direct for screens that take mirroring (about 20 s; asks for the nearby-devices permission first); answers with nearby-screens signals |
| `mpv-command` | [command, ...args] (see mpv.commands) | yes |  |  |
| `mpv-observe-prop` | name (see mpv.properties, observe) | yes |  | the app answers with mpv-prop-change on every change |
| `mpv-set-gpu-video-processing` | boolean |  | `gpuVideoProcessing` |  |
| `mpv-set-prop` | [name, value] (see mpv.properties, set) | yes |  |  |
| `open-cast-picker` | none |  | `mirrorScreen` | open the system's mirroring picker; once it connects, the app's second screen takes the video (externalDisplay) |
| `pick-cache-directory` | {requestId} |  | `cacheDirectoryPicker` | answered by cache-directory-selected |
| `pick-mpv-config` | {requestId} |  | `mpvConfig` | answered by mpv-config-selected |
| `quit` | none | yes |  |  |
| `release-external-display` | none |  | `externalDisplay` | "Play on this phone": the video leaves the second screen, and the app ends the mirroring where the system lets it (Android: MediaRouter's default route); a screen that stays connected mirrors the phone until open-cast-picker or a reconnection takes it again |
| `reset-mpv-config` | {requestId} |  | `mpvConfig` | answered by mpv-config-selected |
| `screen-subtitles` | {url: string \| null} |  | `externalDisplay` | while the video is on a second screen (external-display): the add-on subtitle for the app's player to draw there (the WebView's HTML subtitles stay on the phone); null removes it |
| `win-set-interface-scale` | number |  | `nativeInterfaceScale` |  |
| `win-set-visibility` | {fullscreen: boolean} | yes |  | enter or leave fullscreen |

### Signals (app → UI)
| Signal | Arg | Required | Meaning |
|---|---|---|---|
| `autoupdater-show-notif` | none |  |  |
| `cache-directory-selected` | {requestId, path, error} |  |  |
| `discord-status` | {connected} |  |  |
| `external-display` | {name: string \| null, width?: number, height?: number, hdr?: boolean} |  | state: the video now plays on this second screen (name null: back on the app's own screen); sent on every change and again after app-ready while a screen has it, so a UI that (re)starts knows; hdr: the screen gets HDR (Smart View / Miracast sends SDR); the UI shows the second screen's controller |
| `interface-scale` | number |  |  |
| `media-key` | action name |  |  |
| `mpv-config-selected` | {requestId, path, error} |  |  |
| `mpv-event-ended` | {reason: 'eof' \| 'stop' \| 'error' \| 'quit' \| 'redirect' \| 'other', error?: {message, critical}} | yes |  |
| `mpv-event-video-ready` | {loadId, ready} |  |  |
| `mpv-prop-change` | {name, data} | yes | an observed property's new value; track-list, video-params and metadata are parsed JSON |
| `nearby-screens` | {screens: {name: string, address: string}[], searching: boolean, denied?: boolean} |  | the screens found so far (searching false: the search ended; denied: the permission was refused); the cast sheet lists them, a tap opens open-cast-picker |
| `open-error` | message |  |  |
| `open-media` | url or path |  |  |
| `open-torrent` | magnet or .torrent |  |  |
| `player-software-decoding` | {reason: 'dolby-vision-5' \| 'no-hardware-decoder' \| 'decoder-refused', detail?: codec and profile} |  | the app plays this video with software decoding (more battery, more heat); the UI tells the user |
| `win-state-changed` | {state} |  |  |
| `win-visibility-changed` | {visible, visibility, isFullscreen} | yes | after win-set-visibility, and when the window is shown, hidden or closed |

### mpv properties
| Property | Type | Observed | Set | Required | Meaning |
|---|---|---|---|---|---|
| `aid` | int | yes | yes | yes |  |
| `audio-spdif` | string |  | yes |  | sent only when audioPassthrough is declared |
| `cache-buffering-state` | double | yes |  | yes |  |
| `cache-pause-initial` | bool |  | yes | yes | the start hold: set before a held load, the next file waits until cache-pause-wait seconds are buffered before it plays; the UI clears it once the file plays |
| `cache-pause-wait` | double |  | yes | yes | seconds buffered a held start waits for (finding 21: 4) |
| `demuxer-cache-time` | double | yes |  | yes |  |
| `duration` | double | yes |  | yes |  |
| `eof-reached` | bool | yes |  | yes |  |
| `ffmpeg-version` | string | yes |  | yes |  |
| `hwdec` | string |  | yes | yes |  |
| `input-default-bindings` | string |  | yes | yes |  |
| `input-vo-keyboard` | string |  | yes | yes |  |
| `keepaspect` | bool |  | yes | yes |  |
| `metadata` | json | yes |  | yes |  |
| `mpv-version` | string | yes |  | yes |  |
| `mute` | double |  | yes | yes | the UI sends 'yes' / 'no' |
| `osc` | string |  | yes | yes |  |
| `panscan` | double |  | yes | yes |  |
| `path` | string | yes |  | yes |  |
| `pause` | bool | yes | yes | yes |  |
| `paused-for-cache` | bool | yes |  | yes |  |
| `seeking` | bool | yes |  | yes |  |
| `sid` | int | yes | yes | yes | set also takes 'no' (subtitles off), which sends no change: the UI clears its own state |
| `speed` | double | yes | yes | yes |  |
| `sub-ass-force-margins` | bool |  | yes |  | the Windows app ignores it today (upstream gap) |
| `sub-ass-override` | string |  | yes | yes |  |
| `sub-back-color` | string |  | yes | yes |  |
| `sub-bold` | bool | yes | yes | yes |  |
| `sub-border-color` | string |  | yes | yes |  |
| `sub-color` | string |  | yes | yes |  |
| `sub-delay` | double | yes | yes | yes |  |
| `sub-pos` | double | yes | yes | yes |  |
| `sub-scale` | double | yes | yes | yes |  |
| `time-pos` | double | yes | yes | yes | set seeks (seconds) |
| `track-list` | json | yes |  | yes |  |
| `vid` | int | yes | yes | yes | set also takes 'no' (no video decoded or shown, e.g. while a TV plays the video) and 'auto' (back) |
| `video-margin-ratio-bottom` | double |  | yes |  | as video-margin-ratio-left |
| `video-margin-ratio-left` | double |  | yes |  | sent only with fullscreenPlayer: the share of the screen kept clear on the left (the camera area); Android lays the video view out inside the margins |
| `video-margin-ratio-right` | double |  | yes |  | as video-margin-ratio-left |
| `video-margin-ratio-top` | double |  | yes |  | as video-margin-ratio-left |
| `video-params` | json | yes |  | yes |  |
| `vo` | string |  | yes | yes | the conformance test sets 'null' on machines without a GPU |
| `volume` | double | yes | yes | yes |  |

### mpv commands
| Command | Args | Required |
|---|---|---|
| `loadfile` | [url] \| [url, 'replace', 'start=+<seconds>'] \| [url, 'replace', '-1', 'start=+<seconds>'] | yes |
| `stop` | none | yes |
| `sub-add` | [url, 'auto', title, lang] |  |
| `sub-remove` | [trackId] |  |

<!-- end of tables -->
