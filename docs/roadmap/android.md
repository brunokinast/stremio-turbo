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
  - The S25 does HDR10, HDR10+ and HLG, and has no Dolby Vision decoder. DV profile 8 plays its HDR10 layer; DV profile 5 is correct only with software decoding and gpu-next (finding 47).
  - mpv's `vo=mediacodec_embed` gives native HDR through the platform path, as Media3 does (finding 47).
  - Android 15+ caps background `dataSync` services at 6 h per 24 h. User-initiated data transfer jobs avoid the cap.
  - Brazil enforces developer verification since 2026-09-30; ADB installs are exempt.

## Decisions
- **Two thin apps and a shared contract.** Features exist once, in `ui/` and `engine/`. Each native app only starts the engine, shows the UI, plays video and does OS chores. Platform differences are capability flags in INIT, never `if android` in the UI. The bridge vocabulary stays mpv's.
- **A single Tauri 2 wrapper** for every OS: deferred, revisit after the trip.
- **Install by USB only**; no Android self-update for now (the user has a Google developer account, to revisit).
- **Player (finding 47):** mpv with `vo=mediacodec_embed` (native HDR, mpv's audio and tracks); fallback mpv `vo=gpu-next` with software decoding when the hardware can't decode the file or for DV profile 5 without a Dolby Vision decoder. No Media3.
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
2. ✅ **Player decision on the S25** (Fri 4, done; [finding 47](../../research/findings/47-android-player.md)):
   - **Built:** the engine as `librivulet-engine.so` (`mise run build:engine-android`), the shared `apps/android/engine` module (JNI shim, `Engine.kt`), and the player lab (`apps/android/playerlab`, runner `research/lab/android/playerlab.mjs`).
   - **Measured:** mpv in four setups and Media3 on dv8, dv5, audio formats and 10-bit H.264, on the S25 and the emulator, plus the owner's visual check.
   - **Decided:** mpv `mediacodec_embed`, with gpu-next on software decoding as the fallback.
3. **The Android app** (Sat 5 – Mon 7):
   - **Engine:** `EngineService` (foreground) runs the engine `.so` through a JNI shim, with `engine-defaults.json`, app storage dirs and the bundled UI; it binds to 127.0.0.1.
   - **UI:** `MainActivity` puts a transparent WebView over the player surface; a document-start shim defines `window.chrome.webview`.
   - **Bridge and player:** a `Bridge` dispatcher implements the contract; one mpv (`io.github.makd:libmpv`) behind it.
     - **Choose the output before the first frame:** probe the tracks, then `vo=mediacodec_embed` + `hwdec=mediacodec`, or `vo=gpu-next` + `hwdec=no` for DV profile 5 without a Dolby Vision decoder or a codec the hardware lacks. Also switch to gpu-next if the hardware decoder fails mid-play.
     - **Size the SurfaceView to the video's aspect ratio** (`mediacodec_embed` fills the surface).
     - **Embedded subtitles, text only for the trip** (SRT and the like, what WEB-DLs carry: the Peaky Blinders S06 release has 37 SRT tracks). mpv decodes them on the `mediacodec_embed` path and the app gets them on screen (how: step 3's plan). Add-on subtitles (OpenSubtitles) are unaffected: the UI draws them. Styled ASS and PGS come after the trip (item 10).
     - **INIT capabilities:** `dolbyVisionProfile5` (from `MediaCodecList`).
     - **A visible notice when the gpu-next fallback is used:** it costs about 27% battery an hour against about 5% (finding 47).
   - **Known gap:** UPnP can't list interfaces on Android (netlink is blocked), so there's no port mapping on the phone.
   - **OS chores:** fullscreen and landscape, the back button, keeping the screen on, audio focus, intents and MediaSession.
   - **Check:** conformance passes on the emulator and the S25.
4. **The UI on a phone** (Tue 8): every Turbo screen at S25 size, portrait and landscape; layout and touch fixes in `ui/`, keyed off capabilities only.
   - **Ranking:** when `dolbyVisionProfile5` is false, the race and the source list prefer DV profile 8 or HDR10 releases over profile 5. Profile 5 still plays through the software fallback, at more heat.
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

**Fallback if late:** the app with mpv `mediacodec_embed` only (no gpu-next switch), installed Thursday.

10. **After the trip: styled ASS and PGS subtitles on the `mediacodec_embed` path** (finding 47). ASS: mpv exposes the track's style header (`sub-ass-extradata`) and each full event (`sub-text/ass-full`), so libass can draw them faithfully on a transparent layer over the video. PGS (Blu-ray remuxes): images that upstream mpv doesn't export; either FongMi's mpv build (`android-osd-wid`, mpv draws every subtitle type on a second surface; test it in the lab first) or switch to the gpu-next renderer while a PGS track is on. Until then a styled ASS track shows as plain text, and a PGS track shows nothing.

**Out of scope:** casting, Android self-update, a Tauri wrapper, Linux and Mac.
