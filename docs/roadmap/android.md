# Stremio Turbo for Android: roadmap

Goal: Turbo's features (the source race, the mid-episode swap, instant resume, downloads) on a Samsung S25 by Friday 2026-12-11. Each step below gets its own plan before it's built.

## Findings behind it
- **The official Stremio Android app is closed source**, so it can't be forked. Pointing it at our engine ("custom server") is out: stable builds reportedly lack the setting, and Turbo's behaviour lives in our UI, not the engine.
- **The engine already builds as an Android library**: `engine/cmd/librivulet-engine`, c-shared, `ServerStart` / `ServerStop`, made for Kodi. Android 10+ blocks exec but allows dlopen.
- **The UI already has phone layouts** and is built to sit inside a native app (player adapters for desktop and TV apps).
- **The Windows app is a thin wrapper.**
  - It shows the UI, starts the engine and plays with mpv behind the UI.
  - They talk over a ~30-message bridge: `chrome.webview` postMessage, INIT / INVOKE_METHOD / SIGNAL.
  - Of its ~6,000 lines, ~2,100 are Windows-only plumbing and ~690 start the engine. The ~1,850 lines of bridge and player setup are the only place platforms could drift.
- **Hardware and platform facts:**
  - The S25 does HDR10, HDR10+ and HLG, and has no Dolby Vision. DV profile 8 plays its HDR10 layer; DV profile 5 needs mpv's libplacebo.
  - mpv on Android shows true HDR only via gpu-next with Vulkan (experimental). Media3 does native HDR.
  - Android 15+ caps background `dataSync` services at 6 h per 24 h. User-initiated data transfer jobs avoid the cap.
  - Brazil enforces developer verification since 2026-09-30; ADB installs are exempt.

## Decisions
- **Two thin apps and a shared contract.** Features exist once, in `ui/` and `engine/`. Each native app only starts the engine, shows the UI, plays video and does OS chores. Platform differences are capability flags in INIT, never `if android` in the UI. The bridge vocabulary stays mpv's.
- **A single Tauri 2 wrapper** for every OS: deferred, revisit after the trip.
- **Install by USB only**; no Android self-update for now (the user has a Google developer account, to revisit).
- **Player:** test mpv against Media3 on the S25, then decide; real HDR on the phone screen is wanted.
- **Casting to the TV:** its own large plan after the trip (many casting types, for the widest TV support).
- **Offline downloads:** wanted.
- **Testing:** emulator for most of the iteration; the S25 on USB for HDR, speed, heat and battery.

## Target shape
```
apps/
  windows/    Windows app (fork of Stremio's stremio-shell-ng)
  android/    Android app (ours, Kotlin)
  contract/   the rules every app keeps
    bridge.md, bridge.schema.json   messages, replies, events, capability flags
    engine-defaults.json            the environment every app starts the engine with
    player-defaults.json            mpv properties every app applies
    conformance/                    test page + runner that drives an app through the bridge
ui/           fork of stremio-web
engine/       fork of rivulet-engine
deps/         torrent, go-utp
```

## Steps
0. ✅ **Rename by role** (Thu 3, done 4456e82ef): `shell/` → `apps/windows/`, `web/` → `ui/`, `server/` → `engine/`; every reference, CI and docs updated.
1. ✅ **Android toolchain and the contract** (Thu 3 – Fri 4, done; Windows passes the conformance suite 15/15):
   - **Toolchain:** Java through mise, the SDK and NDK through the user's `ANDROID_HOME`, a Gradle wrapper; the S25 on USB.
   - **The contract:**
     - write `apps/contract/bridge.md` and the schema from the UI and Windows sources, with a UI test that checks it against `shell.d.ts`;
     - move the engine environment (from `process.rs`) and app-neutral mpv properties (from `player.rs`) into the shared JSON files, which the Windows app reads with `include_str!` (no behaviour change);
     - add a conformance suite that drives an app through INIT, play, observe, seek, pause, tracks and stop.
2. **Player decision on the S25** (Fri 4):
   - **Test:** a minimal app (engine `.so` + WebView) plays HDR10, DV profile 8 and DV profile 5 through mpv (gpu-next, Vulkan) and Media3. Check the HDR state, colours, dropped frames and temperature.
   - **Decide:** mpv alone if it shows real HDR, otherwise the hybrid (Media3 for HDR10, HDR10+, HLG and DV profile 8; mpv for the rest).
   - **Record:** finding 47.
3. **The Android app** (Sat 5 – Mon 7):
   - **Engine:** `EngineService` (foreground) runs the engine `.so` through a JNI shim, with `engine-defaults.json`, app storage dirs and the bundled UI; it binds to 127.0.0.1.
   - **UI:** `MainActivity` puts a transparent WebView over the player surface; a document-start shim defines `window.chrome.webview`.
   - **Bridge and player:** a `Bridge` dispatcher implements the contract; `PlayerBackend` speaks mpv vocabulary (mpv, plus Media3 if hybrid).
   - **OS chores:** fullscreen and landscape, the back button, keeping the screen on, audio focus, intents and MediaSession.
   - **Check:** conformance passes on the emulator and the S25.
4. **The UI on a phone** (Tue 8): every Turbo screen at S25 size, portrait and landscape; layout and touch fixes in `ui/`, keyed off capabilities only.
5. **Downloads and offline** (Tue 8): app-specific storage; user-initiated data transfer jobs with a progress notification; offline playback and resume in airplane mode.
6. **Build and CI** (Wed 9):
   - **mise tasks:** `build:android` and `test:android`.
   - **Signing:** a local keystore at `~/.stremio-turbo/android-release.jks`, never printed or committed.
   - **CI:** an `android` job; contract changes run both apps.
   - **Release:** attaches the APK once an `ANDROID_KEYSTORE` secret exists.
7. **Real-world check and handover** (Wed 9 – Thu 10):
   - **On the S25, with a real 4K HDR episode:** click to first frame, the race and swap, resume, a season download and offline playback, 30 minutes of playback watching heat and battery.
   - **Handover:** the final build installed Thursday evening; docs and memory updated.

8. **After the trip: sync the original projects.** A trial merge on 2026-12-03 found:
   - stremio-web: 749 commits, 12 conflicting files. Stremio added its own Downloads screen, built on the closed server and paid (`profile.features.downloads`, a Supporter gate). Keep Turbo's Downloads; leave Stremio's other paid gates (themes) as upstream has them.
   - torrent: 65 commits, 10 conflicting files in the hot paths of our speed fixes (`peerconn.go`, `requesting.go`, `torrent.go`, storage). Re-run the benchmark after merging.
   - engine: `go.mod` / `go.sum` only. go-utp and the Windows app: clean.
   - Until then the release gate refuses Windows releases.
9. **After the trip: fix the flaky `TestFetchMetainfo`** (engine; fails 4 of 6 runs on the owner's PC: a 2-second fetch timeout against a local seeder).

**Fallback if late:** an mpv-only build (HDR tone-mapped), installed Thursday.

**Out of scope:** casting, Android self-update, a Tauri wrapper, Linux and Mac.
