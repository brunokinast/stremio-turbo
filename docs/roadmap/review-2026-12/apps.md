# Adversarial review: apps/android, apps/windows, apps/contract, scripts, release/update

Scope read: `apps/android/app/src/main/**` (every Kotlin file), `apps/android/engine/**`, `apps/contract/*`, `apps/windows/src/main.rs`, `stremio_app/{app,constants,wevbiew,updater,ipc,external_player,open_media,named_pipe}.rs`, `stremio_server/{server,process,job}.rs`, the player's `communication.rs`/`player.rs` (observe path), `scripts/{sign-descriptor.mjs,sign-update.ps1,Upstreams.psm1,build.ps1,binaries.json}`, `.github/workflows/{release,ci}.yml`, `.github/actions/caches`. Engine code was read only where the apps depend on it (state types, ServerStart, routes, CSP on streams).

Paths below are relative to `C:\Users\bruno\Documents\git\stremio-turbo`.

---

## HIGH

### H1. Android download notifications read a state key the engine no longer publishes (`episodes`). Choosing and failed downloads never show, and the Cancel button is gone
- **Where:** `apps/android/app/src/main/java/br/com/kinast/stremioturbo/DownloadNotices.kt:36` (`state.optJSONObject("episodes")`) and `:58` (`failed()`). The Go type has no such key: `engine/internal/types/state.go:12-37` has `downloads, disk, incoming, playback, seasons, jobs, videos, cast, keepAlive`. Commit `31460586ee "Downloads: one flow for every video; "episodes" becomes "videos""` renamed it and left Android behind.
- **Failure:** a season or "download" whose race is still choosing sets `keepAlive: ["downloads"]` (`engine/internal/api/state.go:73`). `KeepAlive` then starts `DownloadJob` with `remaining = 0` (coerced to 1 byte). The notification shows the generic "starting" text, with no title and no **Cancel** (STOP) action. A failed download (no_source, no_space, …) never gets the "failed" notice, so with the app in the background the user is never told.
- **Why tests pass:** `DownloadNoticesTest.kt:52` builds its fixture by hand with an `episodes` object. It checks the Kotlin code against itself, not against the engine.
- **Root-cause fix:** read `state.videos` (the `VideoDownload` reading the root CLAUDE.md says every surface uses: state, reason, job, progress, `eta`, name/season/episode). Drop the Kotlin re-derivation of titles, percent and ETA (`DownloadNotices.title/percent/minutesLeft`), which duplicates what the engine already publishes (`eta`, `progress`). Generate the test fixture from the engine: a Go test writes a golden `GET /state` snapshot into `apps/contract/fixtures/`, and both the Kotlin test and the UI test read it. A rename in Go then breaks the app's test.

### H2. Android: any app, or any web page through an `intent:` link, can start Stremio Turbo on an attacker URL and give that page the bridge (`webui-url` is honoured in every build)
- **Where:** `MainActivity.kt:86` `devUrl = intent.getStringExtra("webui-url")` has no debug check. `:129-131` adds that URL's origin to the bridge allow-list, and `:137` loads it. The activity is `exported="true"` with a `BROWSABLE` magnet filter (`AndroidManifest.xml:28-41`).
- **Failure:** a malicious app runs `startActivity(... putExtra("webui-url","https://evil/"))`. A web page can do the same with an `intent://x#Intent;scheme=magnet;action=android.intent.action.VIEW;package=br.com.kinast.stremioturbo;S.webui-url=https%3A%2F%2Fevil;end` link: Chrome keeps `S.` string extras for BROWSABLE targets. If the app isn't already running (singleTask: it is read only in `onCreate`), the attacker's page fills the app's full-screen window without a URL bar. It gets `chrome.webview` and `window.qt`, so it can:
  - drive mpv with arbitrary URLs (`loadfile` is not checked on Android, `PlayerProps.kt:497-503`), exposing mpv/ffmpeg demuxers to crafted input;
  - trigger the nearby-devices permission prompt and the cast pickers;
  - show a pixel-perfect fake Stremio login inside the trusted app.

  No engine is started in this mode either (`streamingServerUrl` is `""`).
- **Root-cause fix:** honour `webui-url`, `mpv-diag`, `mpv-opts` and `surface-fps` only when `BuildConfig.DEBUG` is true, and only for `http://127.0.0.1:*` / `localhost` (`adb reverse` is how the conformance runner reaches it). Better: move development mode to a separate debug-only entry activity (`src/debug/AndroidManifest.xml`), so release manifests don't have it at all. See also M5: the daily-driver APK *is* a debug build, so the debug gate only helps once a release build exists.

### H3. The UI's origin is an unauthenticated port on a shared loopback; whoever binds 11470 first gets the UI origin, its localStorage (the Stremio auth key) and the bridge
- **Where:**
  - Android: `EngineHost.kt:33-41` declares the engine ready when *anything* answers `GET http://127.0.0.1:11470/settings` with 200. `Engine.kt:159-162` ignores `nativeStart`'s return value: `ServerStart` returns 1 when the bind fails (`engine/cmd/librivulet-engine/main.go:133-136`).
  - Windows: `stremio_server/server.rs:52-64` *adopts* any server that answers `POST /lifecycle` with 2xx, with no identity check.
  - The UI then loads from that origin (`MainActivity.kt:179`, `constants.rs:134`), and the bridge allow-list is that origin (`MainActivity.kt:129`, `wevbiew.rs:218`).
- **Failure:**
  - Malicious: on Android every installed app shares 127.0.0.1. An app with only INTERNET binds 11470 while Turbo's process is dead, which Android does routinely. The next launch: Turbo's engine fails to bind and logs "stopped: 1". The squatter answers `/settings`, and the WebView loads the squatter's `/web/` on `http://127.0.0.1:11470`. That is the same origin as the real UI, so it reads the stored Stremio `authKey` from localStorage and gets the bridge.
  - Benign: the official Stremio Android app runs its streaming server on 11470 as well. With it running, Turbo silently talks to the wrong engine.
  - Windows: a second Windows user session on the same PC can do the same, and Windows also injects `window.stremio_server_ipc_key` into that page (`wevbiew.rs:240-245`).
  - Related: `engine-defaults.json:4` justifies "the API is unauthenticated: loopback only". Loopback is not a trust boundary on Android: every app can drive `PUT /addons`, `DELETE /downloads/...`, `POST /lifecycle` (on Windows: change the engine's owner PID so it exits) and the casting endpoints without an Origin header.
- **Root-cause fix (two parts):**
  1. Identity on start. Each app generates a per-launch secret, passes it in the engine's env (`RIVULET_INSTANCE_TOKEN`), and readiness/adoption requires `/settings` (or `/lifecycle`) to echo it. On Android, also treat the engine thread ending as FAILED.
  2. Get the UI origin off a network port. Android: serve the bundled UI with `WebViewAssetLoader` at `https://appassets.androidplatform.net/` (or the engine over a unix socket). Windows: `SetVirtualHostNameToFolderMapping`. Then make the engine API require a bearer token, which only the app knows and hands to the UI in INIT. The Windows `SERVER_IPC_KEY` plumbing already exists for exactly this.

---

## MEDIUM

### M1. Windows mpv observers pile up: every player open registers about 23 more observers, multiplying every `mpv-prop-change`
- **Where:** `apps/windows/src/stremio_app/stremio_player/player.rs:705-708` calls `observe_property(&name, format, 0)` for every request, with no de-duplication. `stremio-video` sends about 23 `mpv-observe-prop` calls in every `ShellVideo` constructor (`ui/node_modules/@stremio/stremio-video/src/ShellVideo/ShellVideo.js:67-94`), i.e. on every player mount. mpv allows many observers per property and fires each one.
- **Failure:** after N player opens in a session (binge watching, Next episode, parked players), every `time-pos` change (each frame) produces N identical bridge messages and N UI handler runs. CPU and bridge traffic grow linearly over a long session.
- **Equivalence gap:** Android de-duplicates (`Player.kt:118-122`: an `observed` set, and it re-emits the last value to a new observer).
- **Fix:** do what Android does in the Windows player (a `HashSet` of observed names plus a last-value cache that is re-emitted on re-observe). Add a conformance step that observes twice and checks a single change gives a single message.

### M2. Android: the engine, the WebView host and mpv share one process, and a WebView renderer crash kills it (no `onRenderProcessGone`)
- **Where:** `MainActivity.kt:98-102` (the `WebViewClient` overrides only `onPageFinished`). A search finds no `onRenderProcessGone` under `apps/android`. The engine runs in-process (`Engine.kt:159`).
- **Failure:** if the renderer is OOM-killed (likely on a phone during 4K playback), the default handling kills the app process. Running downloads, an active cast (the TV fetching from :11471) and the in-process engine all die. A native crash in libmpv/ffmpeg on hostile media does the same.
- **Fix:** implement `onRenderProcessGone`: return true, destroy and recreate the WebView, and reset the bridge state (see L1). Structurally, consider running the engine and `KeepAliveService`/`DownloadJob` in a separate `android:process=":engine"`, so a UI or player crash leaves downloads and casts alive. The engine is already reached only over HTTP, so the split is cheap.

### M3. Android: an engine that dies after start is never noticed or restarted
- **Where:** `EngineHost.kt:18,28`: `ready` latches true for the life of the process. `Engine.start` restarts only if the thread is dead *and* it is called again, which never happens once `ready` is true.
- **Failure:** `ServerStart` returning (runtime error, recovered panic → 1, `main.go:88-95`) leaves the UI facing a dead server until the process dies. KeepAlive's poll fails silently (`runCatching`) and keeps the last `reasons`, so a foreground service may stay up for a dead engine.
- **Windows does handle this:** `process.rs:166-168` reports the exit as `ServerEvent::Failed`.
- **Fix:**
  - `Engine` exposes `alive` (the thread's state and the return code).
  - `EngineHost.start` restarts when it is not alive.
  - KeepAlive treats N failed polls as "no reasons" and calls `EngineHost.start`.
  - Send a bridge signal (or rely on the UI's server-offline state) so the user sees it.

### M4. Android WebView navigation isn't confined (not equivalent to Windows)
- **Where:** `MainActivity.kt:98-102`: no `shouldOverrideUrlLoading`, no `setSupportMultipleWindows`/`onCreateWindow`. Windows cancels every cross-origin navigation and opens it in the system browser behind a warning page (`wevbiew.rs:177-201`, `constants.rs:181`).
- **Failure:** on Android, a link with `target=_blank` or `window.open` (add-on "Configure" pages, links in add-on descriptions, stremio.com links) replaces the UI inside the app's chrome, with no URL bar. The bridge isn't injected there (origin allow-list), but the user is stranded. Phishing pages look like the app, and `stremio://` / `magnet:` links on such pages end in `ERR_UNKNOWN_URL_SCHEME`.
- **Fix:** in `shouldOverrideUrlLoading` keep only the UI's origin and send everything else to `Intent.ACTION_VIEW`. Handle `magnet:`/`stremio:` as `open-media`. Better, move the warning-page rule into the UI or the contract, so both apps share one list instead of Windows' `WHITELISTED_HOSTS`.

### M5. The Android daily driver is a debug build signed with a per-PC debug key; there is no release build or update path
- **Where:** `apps/android/app/build.gradle.kts` has no `buildTypes` or `signingConfig`. `apps/android/CLAUDE.md` says to install `app-debug.apk` with `adb install`. CI (`ci.yml:130-171`) uploads a debug APK signed with the runner's random debug key.
- **Consequences:**
  - `FLAG_DEBUGGABLE` is set on the phone, so every debug gate is open on the installed app (`mpv-diag`/`mpv-opts`, which set arbitrary mpv properties from any app's intent: `MainActivity.kt:118`, `Player.kt:247-251`), as are WebView devtools and `run-as` (anyone with adb can read `filesDir`, including the engine data).
  - If the PC's `~/.android/debug.keystore` is lost or the PC is replaced, the app can't be updated without uninstalling it. That wipes `filesDir/engine` (downloads, records).
  - The CI APK can't be installed over the phone's copy.
  - The CLAUDE.md line "installed apps update themselves" is true only on Windows.
- **Fix:** add a release build type signed with a dedicated key (kept like the update key, as an Actions secret), built by the Release workflow and attached to the release. Keep the debug-only extras in `src/debug`. Optionally add an in-app update check that reuses the Windows ed25519 descriptor flow (an `os: "android"` entry plus the APK's sha256, then the package installer).

### M6. Release: the update-signing key is used on the same runner, in the same workspace, right after untrusted build code runs
- **Where:** `.github/workflows/release.yml:82-89`. `mise run build` runs pnpm installs, Go builds and cargo build scripts. The *next step* runs `./scripts/sign-update.ps1` → `node scripts/sign-descriptor.mjs` with `UPDATE_SIGNING_KEY` in its environment. The header comment says this is done "so no other step sees the key".
- **Failure:** a compromised build-time dependency (an npm postinstall, a crate `build.rs`, a Go `generate`) can rewrite `scripts/sign-descriptor.mjs` or `sign-update.ps1` in the workspace, or leave a process running into the next step (processes survive between steps until the job ends). It then reads the key or signs an installer of its choice. The key is the whole Windows update trust root (`updater.rs:138`).
- **Fix:** sign in a separate job, on a fresh runner, that:
  - checks out the repo at `GITHUB_SHA`;
  - downloads only the installer artifact from the build job;
  - computes its sha256;
  - writes and signs the descriptor;
  - runs no package manager.

  Put the secret in a protected `release` environment with required reviewers.

### M7. The bridge "schema" is not the real protocol: payloads are prose, and stremio-video's commands aren't in it
- **Where:**
  - `apps/contract/bridge.schema.json:114-117` lists only `loadfile` and `stop`. But `stremio-video` (`withHTMLSubtitles.js:197-200,440`) sends `mpv-command ['sub-add',…]` / `['sub-remove',…]` whenever the app declares `nativeAssSubtitles`, which Windows does (`ipc.rs:117-122`, implemented in `communication.rs:311-316`).
  - `ui/tests/bridgeContract.test.js` checks only `ui/src`, not the dependency that sends most player messages.
  - Method args and signal args are free-text strings (`"args": "{requestId}"`). Each app hand-parses them (`Bridge.kt:74-90`, `app.rs:386-625`), and nothing checks that the shapes agree.
  - `"version": 1` is in the file, but neither handshake sends a bridge version.
- **Failure:** contract drift isn't caught. An app that declares `nativeAssSubtitles` without `sub-add` passes every check and breaks ASS subtitles. Android would refuse `sub-add` silently (`Player.kt:151`). Arg shape changes are found at runtime.
- **Fix:**
  - Make the args real JSON Schema.
  - List `sub-add`/`sub-remove` under `mpv.commands` with `capability: nativeAssSubtitles`.
  - Point the UI contract test at the runtime bundle (or at stremio-video's `ShellVideo` too).
  - Generate the Kotlin and Rust message types, or at least validate every received message against the schema in the conformance runner.
  - Send `bridgeVersion` in INIT.

### M8. The Windows app ships 2020-era FFmpeg 4.x binaries to process untrusted torrent media; Android ships 9.1
- **Where:** `scripts/binaries.json:3-50` pins `ffmpeg.exe`, `ffprobe.exe` and `avcodec-58.dll`/`avformat-58.dll` (the FFmpeg 4.x ABI) from a 2021 stremio-shell-ng commit. Android builds `ffmpeg-android-n9.1` (`binaries.json:53-56`).
- **Failure:**
  - The engine runs ffprobe/ffmpeg on files from arbitrary torrents (probing, the casting format ladder, HLS). FFmpeg 4.x has years of published demuxer and decoder CVEs.
  - The two apps also behave differently on the same file: tone-mapping (`RIVULET_TRANSCODE_TONEMAP=fast` relies on zscale), filters and codecs differ, so casting results measured on the phone don't carry over to the PC.
- **Fix:** build Windows ffmpeg/ffprobe from the same `scripts/ffmpeg-android.sh` recipe (a `ffmpeg-windows` workflow; FFmpeg cross-compiles with MinGW, or use a pinned BtbN LGPL build) and pin it in `binaries.json`. Do the same review for `libmpv-2_x64.zip`.

---

## LOW

### L1. Android bridge state isn't reset when the page reloads
`MainActivity.ready` (`:61,258-259`) is never set back to false, and `Bridge.reply` (`Bridge.kt:37,44`) keeps the previous page's proxy until the new page posts. The UI does reload itself: `useServiceWorkerUpdater.ts:63,81,125` and `core/Error/Error.tsx:18`. A magnet or `.torrent` opened during the reload goes to the dead proxy and is lost. Windows resets it (`app.rs:645,766`: `OpenRequest::Reset`).

**Fix:** clear `ready` and `reply` in `onPageStarted` for the UI's origin, and queue until the next `app-ready`.

### L2. Android sends less state after `app-ready` than Windows
Windows answers `app-ready` with `win-visibility-changed {visible:true}` (`app.rs:479-484`). Android resends only `external-display` (`MainActivity.kt:258-265`) and never sends `win-visibility-changed` on `onStart`/`onStop`. The schema lists that signal as required "when the window is shown, hidden or closed".

Effects:
- The UI's update check on foreground (`useServiceWorkerUpdater.ts:180`) depends only on `document.visibilitychange` on Android.
- After a UI reload in the player, `MainActivity.fullscreen` and the UI disagree.

**Fix:** send it in `appReady()`, `onStart` and `onStop`, and add an "after app-ready the app sends its visibility" step to the conformance page.

### L3. Possible foreground-service start/stop race
`KeepAlive.apply` (`KeepAlive.kt:91-102`) can call `stopService` within one 3 s poll of `startForegroundService`, before `onStartCommand` has called `startForeground`. Android then throws `ForegroundServiceDidNotStartInTimeException` / `RemoteServiceException` and crashes the process (with the engine in it).

**Fix:** let the service stop itself (`stopForeground` + `stopSelf` after it has started), or keep the service and only update it.

### L4. KeepAlive polls the full state every 3 s for the life of the process
`KeepAlive.kt:47-52` parses the whole `GET /state` document (every record, every video) every 3 s while the engine is up, idle or not. The engine already offers `GET /state/stream` (snapshot plus JSON Patch), which the UI uses.

**Fix:** follow the SSE stream (the patches are small; reconnect on `bootId` change), or poll `GET /state?fields=keepAlive,videos,cast` if a field filter exists.

### L5. Windows updater picks the first `os == "windows"` file
`updater.rs:72-76` matches only `std::env::consts::OS`, and `sign-update.ps1:59-67` publishes only x64. An install from the arm64 installer (`setup/Stremio-arm64.iss`, `build-arm64.ps1`) "updates" itself to the x64 build. Also, the descriptor has no expiry, so a network attacker can only hold updates back (freeze), never downgrade (`next_version`, `:78`).

**Fix:** add `arch` to `FileItem` and match on `std::env::consts::ARCH`, or stop shipping the arm64 installer.

### L6. Android reads `file://` and arbitrary `content://` from any explicit intent
`handleIntent` (`MainActivity.kt:556-574`) checks only `ACTION_VIEW`. An explicit intent bypasses the manifest filters, so another app can make Turbo read any of Turbo's own private files (`file:///data/data/br.com.kinast.stremioturbo/...`) and pass the base64 to the UI as `open-torrent`. Nothing is sent back to the caller today, so this is hardening.

**Fix:** accept only `content://` with the bittorrent MIME type and drop `file`.

### L7. Windows release builds have DevTools and default context menus always on
`wevbiew.rs:159-160`, which matches upstream's "always available" choice. Anyone at the PC can read the auth key from the UI's localStorage. That is acceptable for a personal PC, so note it rather than fix it.

---

## Architecture observations

1. **Two clients of the engine, only one of them typed.** The UI uses `ui/src/engine/` with types generated from Go (`mise run gen`). The Android app is a second client: `KeepAlive`, `DownloadNotices`, `CastNotification`, `DownloadActions` and `CastActions` hand-parse `GET /state` and hand-build REST paths. H1 is the predictable result.
   - Either generate Kotlin data classes from the same Go types (the `ts:` tags show the generator already walks them), or shrink the app's needs to one engine-published "notification view": keep-alive reasons plus ready-to-show lines (title, text, percent, actions as URLs). The engine already decides what a download *is* (`videos`).
   - The second option also removes the duplicated presentation logic (titles "Show S01E02 · Title", ETA rounding, percent) that lives in `DownloadNotices.kt` while the UI has its own.

2. **The trust model rests on loopback, which doesn't hold on Android** (H3). Treat "the UI origin is a TCP port" and "the API is unauthenticated" as one design decision to revisit. Windows already has the pieces (`SERVER_IPC_KEY` is generated, injected into the page and unused). Making the engine require it, and handing it to the UI through INIT, closes H3 on both apps at once and makes `/lifecycle` adoption safe.

3. **Equivalence is tested shallowly.** The conformance page covers the player half. It doesn't cover:
   - repeated observe (M1);
   - reloads and `app-ready` resends (L1, L2);
   - navigation policy (M4);
   - the notification/keep-alive half.

   CI runs conformance only on Windows (`ci.yml:125-128`); Android's run is manual. Running the conformance page on the emulator in CI (the `x86_64` ABI is already built) would have caught M1-type gaps from Android's side as well.

4. **Process topology on Android.** Engine, WebView host, mpv, the foreground service and the job share one process, and `EngineHost` latches "ready" for that process's life (M2, M3). A two-process split (`:engine` holding `Engine`, `KeepAliveService`, `DownloadJob`, `DownloadActions`/`CastActions`; the UI process holding `MainActivity` and `Player`) matches how Windows already runs (a detached engine that outlives the shell). It also makes "engine health" an observable fact the UI can show, as it does on Windows.

5. **Release pipeline is Windows-only.** Android has no release artifact, no signing key and no update channel (M5), while the root CLAUDE.md describes releases as covering "installed apps". The Release workflow is the natural place to add a signed APK and an `android` descriptor entry. Pair it with M6 (a separate signing job) so a single protected job holds both keys.

6. **Dead or upstream-only protocol surface in the Windows app:**
   - the second `add_new_window_requested` handler sends a `dragdrop` message no UI code listens to (`wevbiew.rs:226-232`; no `dragdrop` in `ui/src`);
   - `STREMIO_SERVER_DEV_MODE` / `window.stremio_server_ipc_key` are unused by Rivulet.

   Removing them, or listing them in the schema, keeps the contract the single source of truth.

7. **Nothing found binding beyond 127.0.0.1 in app code.** The non-loopback listeners are the engine's by design: the cast gateway on :11471 with per-device tokens, BT on :49881, and SSDP. `RIVULET_PPROF` stays on 127.0.0.1 and only in dev. Stream responses carry `CSP: sandbox` + `nosniff`, so torrent-served HTML can't run on the trusted origin. The update path verifies an ed25519 signature over a descriptor that pins the installer's sha256 over HTTPS, and refuses downgrades. A LAN/MITM attacker can't push an update; the remaining update risk is the key's exposure in CI (M6). Media binaries are all pinned by sha256 (`Upstreams.psm1:98-117,123+`).
