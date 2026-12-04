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
3. ✅ **The Android app** (Fri 4, done; checked on the emulator and the S25):
   - **Built:** `MainActivity` (video `SurfaceView` sized to the video's aspect, native `SubtitleView`, transparent WebView, splash), `Bridge` (document-start `chrome.webview` shim), `Player` (one mpv, the Windows mapping, `player-defaults.json`), `OutputPolicy`, `WebAssets` (the UI unpacked for the engine's `/web/`), `mise run build:android`. The engine runs in the app's process (a foreground service comes with downloads, step 5).
   - **Output before the first frame:** `loadfile` with `vid=no`, the decision at `FILE_LOADED`, then `vid` on. Before decoding, mpv's track-list has the codec, size, fps and Dolby Vision profile but no profile or bit depth, so the pre-decode check catches DV profile 5 and codecs or sizes the device lacks. A decoder that refuses the file (10-bit H.264, say) makes mpv deselect the video track itself; the next `VIDEO_RECONFIG` shows no current video track, and the app switches to gpu-next in about 0.2 s, before any frame. No timer: opening the decoder needs no data, so a slow torrent never looks like a failure (a 3-second timer did, and sent a stalled 4K HEVC start to software on the S25).
   - **Subtitles:** embedded text subtitles drawn natively on `mediacodec_embed` (mpv 0.41's sizes: 38 px font, 1.65 px outline, 34 px margin, at 720p), following the UI's size, position, colours and bold. On gpu-next mpv draws them itself, styled ASS and PGS included.
   - **Chores:** fullscreen (immersive, landscape), back (fullscreen, then the UI's routes, then background; predictive-back callback on Android 13+), screen kept on while playing, audio focus and "becoming noisy" pause, pause when backgrounded, `magnet:` links (as `open-media`, like Windows) and `.torrent` files.
   - **Checked on the emulator:** unit tests, conformance 15/15, the UI served by the engine, Torrentio and Cinemeta streams listed, the UI's player (embed and the fallback), subtitles with size and position, seek, pause by touch, fullscreen and rotation, background and return, back, a magnet link opened cold.
   - **Checked on the S25** (2026-12-04): conformance 15/15; the real app with its own engine and Torrentio; 1080p HEVC on the hardware path, the display switching to 24 Hz; Dune (2021) 4K HDR10 from a torrent on the hardware path with a `BT2020_ITU_PQ` layer (real HDR); DV5 taking gpu-next before the first frame; 10-bit H.264 falling back on the decoder's signal; a stalled 4K start staying on hardware. Severance S01E01 through smart play in 4K (DV 8, hardware path, `BT2020_ITU_PQ`): first frame 30 s after the tap (24 s of source tests, 6 s to load); audio switched to English; embedded French subtitles (accents, italics); Brazilian Portuguese from OpenSubtitles drawn by the UI. UI screenshots at phone size taken for step 4.
   - **Owner's visual check on the S25** (2026-12-04): Severance S01E01 4K DV through smart play at the brightest highlight (44:15, a lamp in a dark room; the grade peaks near 400 nits): HDR looks right, Brazilian Portuguese subtitles from OpenSubtitles shown. Peaky Blinders S06E01 4K can't play on the phone yet: its sources have 1–9 seeders and the phone got no peers (item 13).
   - **Watch:** the first time an OpenSubtitles track was picked, nothing showed for ~2 minutes; picking it again worked at once (cause not seen: the WebView's resource log was full).
   - **Moved:** the `dolbyVisionProfile5` INIT capability to step 4 (its only user is the ranking); MediaSession and background playback after the trip.
   - **Known gaps:** one crash on the S25, not reproduced in three repeats (two with a stalled 4K start for 5 minutes, one replaying the whole sequence): Android's fdsan aborted the app in the UI's render thread (`fd … is owned by unique_fd …, was expected to be unowned`) after a busy sequence (smart play adding and removing ~8 torrents, a 1080p play, back, then a stalled 4K start). A stale owner tag means some code closed a descriptor without going through bionic; the Go engine (raw `close` syscalls) is the main suspect, unproven. UPnP can't list interfaces on Android (netlink is blocked), so there's no port mapping on the phone. A magnet link opens the torrent's detail page with "No metadata" (on Windows too): the engine's local add-on is off by default and doesn't describe torrents (item 11).
4. **The phone player** (Tue 8; decided with the owner 2026-12-04, after measuring the app and YouTube on the S25). The rest of the UI's layout stays as it is (the owner finds Home and the player fine in both orientations); only the player changes, keyed off INIT capabilities, never the user agent.
   - **Measured on the S25:** the player hides the system bars only through the UI's fullscreen button (absent in portrait), so the status and navigation bars show while playing; leaving with the player's ‹ arrow keeps the app fullscreen and locked to landscape on Home and the detail page (the side menu cut off); the control layers start after the camera's safe area (37 px), so their gradients stop short of the edge; the side-panel button sits at `safe-area-inset-right − 4rem`, so with the camera on the right it slides in and shows as an oval; a tap on the video pauses. The video surface itself already fills the screen, edge to edge.
   - **YouTube on the same phone:** fullscreen forces landscape (even with auto-rotate off), hides both bars and draws into the camera area (`layoutInDisplayCutoutMode=always`); the picture fits, centred; pinch fills (crops) on screens wider than 16:9; the dimming behind the controls covers the whole screen while the buttons keep inside the safe area; a tap shows the controls (big centre play/pause, previous/next), it doesn't pause.
   - **Always fullscreen, always landscape:** opening the player hides the bars and turns to landscape (either direction); closing it restores both; no fullscreen button on phones; back leaves the player in one press. A video taller than wide plays in portrait.
   - **Camera area setting:** "Use the area around the camera" on/off. Off fits the picture inside the safe area (≈1.98:1 on the S25), on fits it to the whole screen (2.17:1). Only content wider than ~2:1 is affected (16:9 never reaches the camera). A pinch switches the UI's existing Fit and Fill modes, as on YouTube.
   - **Touch controls:** a tap shows or hides the controls; play/pause is a large centre button with −10 s / +10 s beside it; a double tap on the left or right half seeks 10 s; the controls hide after ~3 s without a touch. Every gesture also has a button.
   - **Safe area done right:** the dimming and gradients run to the screen edges; only the buttons and text keep inside the safe area; the side-panel button is a half-circle at the edge whatever the inset.
   - **Subtitles in the picture:** add-on (HTML) subtitles sit inside the video's rectangle, like the embedded ones, and both move up while the controls show.
   - **INIT capability `dolbyVisionProfile5`** (from `MediaCodecList`), moved from step 3.
   - **Ranking:** when `dolbyVisionProfile5` is false, the race and the source list prefer DV profile 8 or HDR10 releases over profile 5. Profile 5 still plays through the software fallback, at more heat.
   - **Parked (layout, the owner is fine with it today):** from the step 3 screenshots, the bottom navigation's labels cut ("Downlo…", "Add…"); the subtitles menu's variants column off the right edge in portrait; the floating library/watched pill over stream rows; download sizes cut ("21.8 G"); the sources panel cramped on the landscape episode page.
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

11. **After the trip: magnet links that play.** Opening a magnet (Windows or Android) creates the torrent but lands on a detail page with "No metadata": upstream's server describes `bt:` torrents through its local add-on, and the engine's `/local-addon` is off by default (`localAddonEnabled`) and only lists local files.

12. **After the trip: offer a torrent add-on when there's none (`ui/`, both platforms).** Without a torrent stream add-on Turbo is plain Stremio: a new account gets Cinemeta, YouTube, WatchHub and Public Domain Movies, so an episode shows only WatchHub's links and "Install addons", with no quality groups, smart play or downloads (seen on the S25's fresh install, 2026-12-04). Discussed:
    - **Chosen direction: a one-tap offer.** When no installed add-on gives torrent streams, show "Install Torrentio" (the default public manifest) in a first-run notice and in place of the episode page's "Install addons". The user's tap installs it, so a logged-in account is never changed without asking.
    - **Check for any torrent add-on, not Torrentio by name:** Comet, MediaFusion and others count. Torrentio is only the suggestion.
    - **Rejected:** silent auto-install (would change logged-in accounts unasked, and would need the offer anyway for them); a core default add-on (the list lives in stremio-core, which we don't fork).
    - **Publishing:** Stremio keeps scrapers out of its defaults so it doesn't distribute one; an offer the user taps is easier to defend than auto-install if the installers are ever public.

13. **After the trip: torrent speed on the phone, profiled like the PC's (findings 42–45).** First measurement (2026-12-04, same Wi-Fi, same 4K HDR torrent with ~240 seeders, 60 s each, one after the other): PC 100 peers and 8–11 MB/s; S25 26 peers and 2–3.5 MB/s. Weak swarms (1–9 seeders, Peaky S06E01 4K) got 0 peers on the phone. Do it with the same method as on the PC: the bench rounds (6+ per row, finding 45), first-minute stalls, and the phone's engine log, then trace where the gap comes from. Suspects to measure, not assume:
    - **Dial and connection limits:** the phone grew to 26 peers where the PC reached 100 in the same time; Android's per-app socket limits, the dial rate, and connections lost when Wi-Fi power saving kicks in.
    - **Battery and background limits:** CPU frequency, Doze and Wi-Fi sleep while the screen is off; the foreground service in step 5 may matter here.
    - **UPnP:** on Android `net.Interfaces` is blocked (netlink, Android 11+), so anacrolix/upnp's discovery stops before sending anything. Fixable (fall back to the default multicast interface, or list interfaces through `RTM_GETADDR` as `wlynxg/anet` does), but on the owner's network it gains nothing yet: the PC's own engine finds no UPnP router either (only a device at the PC's own address, which refuses mappings), and 4K plays fine there. Worth it once the router's UPnP is on, or on other networks.
    - **Test harness:** reading the stream over adb Wi-Fi forwarding may slow what's read; measure the engine's own download rate, or read on the phone itself.

14. **After the trip: more phone player gestures and media integration** (decided 2026-12-04, step 4's discussion): long press for 2× speed while held (YouTube); MediaSession with the media notification and lock-screen controls, Picture-in-Picture when leaving the app mid-episode, audio continuing in the background (Android's media playback guidance). Brightness and volume swipes (VLC, MX Player) were considered and dropped: YouTube doesn't have them and they collide with the system's edge gestures.

**Out of scope:** casting, Android self-update, a Tauri wrapper, Linux and Mac.
