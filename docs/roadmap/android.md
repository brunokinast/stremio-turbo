# Stremio Turbo for Android: roadmap

Goal: Turbo's features (the source race, the mid-episode swap, instant resume, downloads), fast torrents and casting to a TV on a Samsung S25 by Friday 2026-12-11. Each step below gets its own plan before it's built.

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
- **Casting to the TV:** before the trip (decided 2026-12-04), researched broadly for the widest TV support (step 7).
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
4. ✅ **The phone player** (decided with the owner 2026-12-04 after measuring the app and YouTube on the S25; built and checked on the S25 the same day). The rest of the UI's layout stays as it is (the owner finds Home and the player fine in both orientations); only the player changes, keyed off INIT capabilities, never the user agent.
   - **Measured on the S25:** the player hides the system bars only through the UI's fullscreen button (absent in portrait), so the status and navigation bars show while playing; leaving with the player's ‹ arrow keeps the app fullscreen and locked to landscape on Home and the detail page (the side menu cut off); the control layers start after the camera's safe area (37 px), so their gradients stop short of the edge; the side-panel button sits at `safe-area-inset-right − 4rem`, so with the camera on the right it slides in and shows as an oval; a tap on the video pauses. The video surface itself already fills the screen, edge to edge.
   - **YouTube on the same phone:** fullscreen forces landscape (even with auto-rotate off), hides both bars and draws into the camera area (`layoutInDisplayCutoutMode=always`); the picture fits, centred; pinch fills (crops) on screens wider than 16:9; the dimming behind the controls covers the whole screen while the buttons keep inside the safe area; a tap shows the controls (big centre play/pause, previous/next), it doesn't pause.
   - **Always fullscreen, always landscape:** opening the player hides the bars and turns to landscape (either direction); closing it restores both; no fullscreen button on phones; back leaves the player in one press. A video taller than wide plays in portrait.
   - **Camera area setting:** "Use the area around the camera" on/off. Off fits the picture inside the safe area (≈1.98:1 on the S25), on fits it to the whole screen (2.17:1). Only content wider than ~2:1 is affected (16:9 never reaches the camera). A pinch switches the UI's existing Fit and Fill modes, as on YouTube.
   - **Touch controls:** a tap shows or hides the controls; play/pause is a large centre button with −10 s / +10 s beside it; a double tap on the left or right half seeks 10 s; the controls hide after ~3 s without a touch. Every gesture also has a button.
   - **Safe area done right:** the dimming and gradients run to the screen edges; only the buttons and text keep inside the safe area; the side-panel button is a half-circle at the edge whatever the inset.
   - **Subtitles in the picture:** add-on (HTML) subtitles sit inside the video's rectangle, like the embedded ones, and both move up while the controls show.
   - **Dolby Vision 5 ranking:** no `MediaCodecList` capability: mpv on Android always decodes profile 5 in software (the plain HEVC decoder drops the RPU, even where a DV decoder exists), so the app declares `softwareDolbyVision5` and the race and the source list put likely-profile-5 releases (DV without HDR in the name) after the others. A release named DV with HDR carries an HDR10 base layer (profile 8) and plays in hardware. Profile 5 still plays, at more heat.
   - **Software decoding notice:** the app sends `player-software-decoding` with a reason code; the UI shows its own toast (the step 3 build used a native Android toast with English text).
   - **Built (bridge):** INIT capabilities `fullscreenPlayer` and `softwareDolbyVision5`; the optional properties `video-margin-ratio-*`, which the app applies to the video view's layout (not to mpv, whose gpu-next path would shrink the picture again); the optional signal `player-software-decoding`. The UI works out one picture rectangle (`ui/src/phonePlayer/videoRect.ts`) used by the app's margins and by the UI's video container, so add-on subtitles sit in the picture with no change to stremio-video. A planned `sub-margin-y` was dropped on the phone: stremio-video already lifts embedded subtitles over the controls through `sub-pos`, as on Windows, and a second lift doubled it.
   - **Checked on the S25** (2026-12-04): bars hidden and landscape on opening; back and the ‹ arrow each leave in one press and restore portrait and both bars; no fullscreen button on any screen; a 2.39:1 clip inset 37 px both sides with the setting off, full width with it on; a pinch fills and fits, also while the controls show; a tap shows the controls without pausing and they hide after 3 s; the centre button pauses and resumes; double taps seek ±10 s and add up (four taps, +30 s); embedded subtitles at the picture's bottom, just above the seek bar while the controls show; a portrait clip plays in portrait; the DV5 toast; Peaky Blinders S06E01 4K HDR on the hardware path, gradients to the edges, the side button a half-circle tab at the edge. Windows unchanged: a click pauses, fullscreen buttons present, conformance 15/15 on both apps. Not checked yet: the camera on the right (needs the phone turned by hand), and the owner's own check.
   - **Found and fixed on the way:** the UI's stamp hashed only `index.html`, so a rebuild of the same commit didn't re-extract; after an install, One UI's `PackageUpdateActivity` starts the activity twice and two extractions sharing `web.tmp` left the UI without `main.js` (extraction is now synchronized); the build compiles spread without iterator support, so `[...map.values()]` broke the pinch.
   - **Parked (layout, the owner is fine with it today):** from the step 3 screenshots, the bottom navigation's labels cut ("Downlo…", "Add…"); the subtitles menu's variants column off the right edge in portrait; the floating library/watched pill over stream rows; the sources panel cramped on the landscape episode page.
5. **Downloads and offline** (Fri 4 – Sat 5):
   - **Measured on the emulator, airplane mode, before building** (2026-12-04): a finished download played from the engine's saved `.torrent`, progress saved, and the Continue Watching card's play icon played the last stream. Broken: no poster; the show page said "No metadata" and "No streams"; Home listed "Env: Failed to fetch" under every catalog; `navigator.onLine` stayed true (Android's WebView changes it only through `setNetworkAvailable`); a downloaded episode could only start from Continue Watching.
   - **Built and checked on the emulator (113a2a641, 880798575, 4193adeed):**
     - **Turbo Downloads add-on** (engine, `/turbo-addon/`): keeps each show with a kept download (Cinemeta meta, poster, background, logo, the downloaded episodes' thumbnails, under `<AppPath>/shows`). Serves a Downloaded catalog, the saved meta, a Downloaded stream per kept file, and the saved pictures. Core's own Local Files add-on couldn't do it: core swaps official add-ons' manifests for its bundled copies, and that one only asks for streams.
     - **Required add-ons** (UI): Turbo installs the ones it needs when missing, with a notice, after backing the add-on list up in the app (`turbo.addonsBackup`). Today: Turbo Downloads.
     - **Offline:** Home shows a notice, Continue Watching and the Downloaded row only; the show page loads from the saved copy, lists the Downloaded source and dims episodes that aren't downloaded; pictures that fail load from the saved copies; Downloads rows have a **Watch** button. The Android app keeps `navigator.onLine` in step with the system.
   - **Part 4, downloads in the background** (2026-12-09, [finding 53](../../research/findings/53-background-downloads.md)): a user-initiated data transfer job on Android 14+ (no 6-hour limit, runs through Doze, restarted by Android after the process dies, waits for Wi-Fi in the background), notifications per file with progress, Pause and Cancel, the permission asked once. Checked on the emulator and the S25: downloads go on with the app in the background, locked, in Doze, swiped away and after the process is killed; a 4K file plays offline. With the battery setting "Restricted" (Samsung's deep sleeping) they go on only while the app is open.
6. ✅ **Torrent speed on the phone** (done 2026-12-07, [finding 51](../../research/findings/51-phone-speed.md)): no gap. On a healthy 4K HDR swarm, with no port forward (the rental case), the S25 downloads 20.2 MB/s (median of 6 rounds) against the PC's 7.3 without a forward and 10.1 with one; the PC's 100 Mbps Ethernet is its cap. A weak swarm (3 seeders) gave the phone and the PC the same 2 peers. The 2026-12-04 numbers came from reading the stream through adb over Wi-Fi. No code change. Later, for weak swarms and mobile data: UPnP/NAT-PMP mapping on Android and incoming IPv6.
7. **Casting to a TV** (research Fri 4 – Sat 5, build Sun 6 – Tue 8; moved before the trip on 2026-12-04: the owner will watch on whatever TV the Airbnb has, phone and TV on the same router, and playback must start within seconds). The goal is the widest range of TVs with nothing to set up on the TV, so it starts as an in-depth research topic in `research/`:
   - **Protocols and coverage:** Google Cast (Chromecast, Google TV, many Sony, TCL and Philips TVs); DLNA/UPnP (most Samsung, LG and Sony smart TVs); AirPlay 2 (recent Samsung, LG and Roku TVs); Roku, Fire TV, Samsung Tizen and LG webOS (DIAL, their own apps); Miracast (mirroring, likely poor for 4K HDR). Which TV brands are common in Brazil.
   - **Per protocol:** containers and codecs that play (MKV, HEVC, HDR10, Dolby Vision), subtitles, seeking, and whether the phone must remux or transcode.
   - **Android libraries:** Google's Cast SDK; Connect SDK (open source; Cast, DLNA, webOS, Roku and Fire TV in one); DLNA libraries such as jUPnP. The UI already has a Chromecast service, but it only works in desktop Chrome; on Android casting is an app chore behind a bridge capability.
   - **Prior art:** the official Stremio app, VLC, Web Video Caster, Plex.
   - **The flow:** the phone downloads the torrent and serves the TV at once: a 4K stream needs ~40–80 Mbps from the swarm and the same again over Wi-Fi to the TV (step 6 matters twice).
   - **Then:** discuss the findings with the owner, plan, build the protocols the research ranks first, and check on any TV or cast device available before the trip. **If late:** the protocols that reach the most TVs first; an HDMI cable from the S25 (USB-C video out) as a backup that needs no network.
8. **Build and CI** (Wed 9):
   - **mise tasks:** `build:android` and `test:android`.
   - **Signing:** a local keystore at `~/.stremio-turbo/android-release.jks`, never printed or committed. **Moved after the trip (12-09):** the phone runs debug builds installed over USB (Brazil blocks sideloaded installs, so no update can reach it on the trip anyway), and moving to a release key needs one uninstall (app data lost), best done at home.
   - **CI:** an `android` job; contract changes run both apps.
   - **Release:** attaches the APK once an `ANDROID_KEYSTORE` secret exists (after the keystore).
   - **libmpv (12-09):** built from `deps/mpv` (mpv's `release/0.42`, synced like the other forks) by the `libmpv-android` workflow (`scripts/libmpv-android.sh`, MakD/libmpv-android's buildscripts at v1.2.0), pinned in `scripts/binaries.json`. Our change: `vo_mediacodec_embed` presents frames at their display time (finding 54).
9. **Real-world check and handover** (Wed 9 – Thu 10):
   - **On the S25, with a real 4K HDR episode:** choose it on the phone and cast it to a TV; click to first frame, the race and swap, resume, a season download and offline playback, 30 minutes of playback watching heat and battery.
   - **Handover:** the final build installed Thursday evening; docs and memory updated.
   - **Done 2026-12-09:** 30 minutes of 4K HDR on the S25 (finding 54: heat, battery, and the frame pacing fix in `deps/mpv`); the final build from main (86eeeb765's code, CI green) installed over USB, contract 19/19; smoke test: launch 0.3 s, Board, Dune's page with 500 Torrentio sources, smart play's 4K HDR group to the first frame in 5.5 s on the hardware path, 60 s muted, Downloads, the cast sheet (it asks for the nearby-devices permission). Casting to a real TV waits for the trip.

**Fallback if late:** the app with mpv `mediacodec_embed` only (no gpu-next switch), installed Thursday.

10. **After the trip: sync the original projects.** A trial merge on 2026-12-03 found:
   - stremio-web: 749 commits, 12 conflicting files. Stremio added its own Downloads screen, built on the closed server and paid (`profile.features.downloads`, a Supporter gate). Keep Turbo's Downloads; leave Stremio's other paid gates (themes) as upstream has them.
   - torrent: 65 commits, 10 conflicting files in the hot paths of our speed fixes (`peerconn.go`, `requesting.go`, `torrent.go`, storage). Re-run the benchmark after merging.
   - engine: `go.mod` / `go.sum` only. go-utp and the Windows app: clean.
   - Until then the release gate refuses Windows releases.
11. **After the trip: fix the flaky `TestFetchMetainfo`** (engine; fails 4 of 6 runs on the owner's PC: a 2-second fetch timeout against a local seeder), and `deps/torrent`'s `TestRequestQueueTimeFromTransportRTT` (failed once in CI on 12-09, passed on re-run: a timing test).

12. **After the trip: styled ASS and PGS subtitles on the `mediacodec_embed` path** (finding 47). ASS: mpv exposes the track's style header (`sub-ass-extradata`) and each full event (`sub-text/ass-full`), so libass can draw them faithfully on a transparent layer over the video. PGS (Blu-ray remuxes): images that upstream mpv doesn't export; either FongMi's mpv build (`android-osd-wid`, mpv draws every subtitle type on a second surface; test it in the lab first) or switch to the gpu-next renderer while a PGS track is on. Until then a styled ASS track shows as plain text, and a PGS track shows nothing.

13. **After the trip: magnet links that play.** Opening a magnet (Windows or Android) creates the torrent but lands on a detail page with "No metadata": upstream's server describes `bt:` torrents through its local add-on, and the engine's `/local-addon` is off by default (`localAddonEnabled`) and only lists local files.

14. **Done 2026-12-09 (moved before the trip): Cinemeta and Torrentio as required add-ons (`ui/`, both platforms).** Built in `ui/src/smartPlay/notices/turboAddons.ts` (5c8714f1b); on the S25 the app added Torrentio with its notice. Without a torrent stream add-on Turbo is plain Stremio: a new account gets Cinemeta, YouTube, WatchHub and Public Domain Movies, so an episode shows only WatchHub's links and "Install addons", with no quality groups, smart play or downloads (seen on the S25's fresh install, 2026-12-04).

15. **Done 2026-12-10 (before the trip): the downloads cleanup** (`docs/roadmap/downloads-plans/`, research/findings/55 and 56). After the S6E6 incident (a download that failed silently, came back as nothing, started twice, and listed episodes nobody asked for):
    - tests have owners;
    - a page's session is its episode's;
    - a download is the page race's other outcome, in Play's race panel, without step-downs;
    - one `episodes` state is shown on every surface, with Android's notifications;
    - guards and failure reasons;
    - slivers hidden;
    - the announcer log rate-limited;
    - a stale service worker removed on Windows.

    **Left:**
    - the owner's phone checks (`phone-checks.md`);
    - the announcer's missing trigger (log fields now named);
    - the Downloads screen's leftover section, origin tags and phone Select button;
    - a per-episode download sheet;
    - the `jobs` field and `episode`/`keep` job kinds, kept as the detail and a documented API (`part-3-4.md`).

16. **Done 2026-12-13 (casting cleanup): subtitles missing on the TV with Smart View** (owner, 2026-12-13, Samsung TV in an Airbnb). Cause: add-on subtitles are HTML in the WebView, which stays on the phone. Fix: the UI hands the add-on subtitle to the app (`screen-subtitles`), mpv draws it on the TV as its secondary subtitle, and that extra track is hidden from the menu. Smart View now shows the cast controller, with "Play on this phone" (`release-external-display`) and the casting notification. The notes below are kept for the record.
    - **What the owner saw:** the video plays on the TV through Smart View (the presentation display, `ExternalDisplay.kt`); the subtitles show on the phone but not on the TV.
    - **What the code does:** the TV's `SubtitleView` gets the current line and the styles (`MainActivity.shown`, `subtitleViews()`), and is placed over the TV's video box (`fit`).
    - **Suspects:**
      - the views are built with the Activity's context instead of the Presentation's (display metrics, drawing);
      - the subtitle view's z-order over the TV's `SurfaceView`;
      - an HDR surface on the TV hiding the SDR layer above it.
    - **Next:** reproduce with the PC as the receiver (A4), using a 4K HDR file with text subtitles, then look at the TV window's layers (`dumpsys SurfaceFlinger`).
    - **Workaround used on the trip:** Cast → "Open in the TV's media app" (Samsung: Source → Media → Stremio Turbo). The media server sends the chosen subtitles as SRT (`sec:CaptionInfoEx`).
    - **Decided 2026-12-04:** Turbo needs them, so they join the required add-ons list step 5 built (`ui/src/smartPlay/turboAddons.ts`): installed when missing, with a notice, after the in-app backup. This replaces the earlier one-tap offer.
    - **Check for any torrent add-on, not Torrentio by name:** Comet, MediaFusion and others count; Torrentio is only the default.
    - **Publishing:** Stremio keeps scrapers out of its defaults so it doesn't distribute one; revisit if the installers are ever public.

15. **After the trip: more phone player gestures and media integration** (decided 2026-12-04, step 4's discussion): long press for 2× speed while held (YouTube); MediaSession with the media notification and lock-screen controls, Picture-in-Picture when leaving the app mid-episode, audio continuing in the background (Android's media playback guidance). Brightness and volume swipes (VLC, MX Player) were considered and dropped: YouTube doesn't have them and they collide with the system's edge gestures.

16. **After the trip: video-only files don't play on Android.** The app loads every file with `vid=no` so no decoder opens before the output is chosen; a file with no audio track then has nothing selected and mpv ends it ("No video or audio streams selected"). Real releases carry audio; silent clips don't. The proper fix is mpv's `on_preloaded` hook (tracks known, nothing decoding yet), which the libmpv binding (`io.github.makd:libmpv`) doesn't expose: its event callback drops the hook id that `hook-ack` needs. Options: a small JNI addition or a binding patch.

17. **After the trip: torrents on the emulator.** The emulator's app found 4 peers and downloaded nothing in 7 minutes with 70 seeders (2026-12-04), so emulator tests use hand-made torrents from clips. Likely the emulator's NAT; not seen on the S25.

**Out of scope:** Android self-update, a Tauri wrapper, Linux and Mac.
