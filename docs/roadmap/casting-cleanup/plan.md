# Casting: design and architecture cleanup

## Context

**What happened.** At an Airbnb (2026-12-11..13), with a Samsung AU7700 55" TV (2021, Tizen 6: HEVC, HDR10, no Dolby Vision) and the S25, every casting path failed. The owner: "None of the paths work properly, this is very bad … everything is bad and broken", and asked for the same kind of pass as the downloads cleanup.

What failed:
- **Smart View** played the video on the TV, but the subtitles appeared on the phone only.
- **Mirroring the whole phone, then opening the app,** turned the TV black until a video played.
- **"Open in the TV's browser"**: the phone said "Casting device or source is unavailable", and the TV stayed on "Waiting for the phone".
- **"Open in the TV's media app"**: the TV listed "Stremio Turbo", then showed "No content found".
- **The TV was never offered for direct casting.** It only appeared as "· screen mirroring".

**The bar:**
1. Every TV the phone can reach shows once, under its name. One tap plays on it, with the best method chosen automatically and the choice named.
2. While a video plays on a TV, the user always sees it: which TV, the position, play/pause, seek, subtitles and Stop, wherever they are in the app.
3. Every failure says what failed and offers the next way.
4. The code ends up simpler. One engine owns casting facts, one UI module presents them, and the apps only host.

**How this plan was made:**
- the owner's field report;
- an emulator reproduction (an overlay display stands in for Smart View);
- six read-only audits: engine methods, the UI cast sheet and core, the app side and bridge, core's casting model (from the stremio-core 0.67.2 source), the UX inventory with patterns, and prior research and decisions (`research/findings/50`, `docs/roadmap/casting*.md`).

## What happened (evidence)

1. **Core refuses every engine device.**
   - stremio-core 0.67.2 casts only to devices of `type` `chromecast` or `tv` (`casting.rs:53`, tag `stremio-core-web-v0.67.2`).
   - The engine reported `dlna`, `googlecast`, `lg` and `browser`. Every `CastToDevice` failed in core with "Casting device or source is unavailable", and the engine never received a request.
   - The UI filter `Player.js:163` (`chromecast`/`tv`) hid every engine TV, so only the Wi-Fi Direct rows showed.
   - No method was ever tested from the real UI (prior research). The tests drove the engine's API directly: Kodi, Macast, headless Edge and scripts.
2. **The browser race.** After arming, the UI dispatched `RefreshPlaybackDevices` and `CastToDevice('browser')` in the same tick. Even with the right type, core's list didn't have the device yet.
3. **Core is a poor channel for this:**
   - no timeouts, and one serial queue (a hung Play blocks Stop);
   - every non-200 becomes "Unexpected HTTP status code N", so the engine's message is lost;
   - `Playing` only means the POST returned, and core never checks the TV.
   - Nothing else in core reads the casting state. Watch progress comes from the local player, which `useCastPosition` already moves to the TV's time.
4. **Smart View subtitles.** stremio-video draws add-on subtitles in HTML in the WebView, which stays on the phone. The TV's layer only draws what mpv decodes (embedded tracks). The A4 test passed with embedded subtitles.
5. **Black TV on launch.** `ExternalDisplay` took any presentation display as soon as it appeared, before anything played.
6. **The media server.** Samsung can't read chunked SOAP replies; fixed in 7c662c2cb. Its id and address also changed per process, so after a restart the TV kept browsing a server that was gone.
7. **Discovery.** One SSDP multi-client search across every address. A single address that can't send multicast (mobile data, Smart View's Wi-Fi Direct link) failed the whole search, and the error was discarded (`casting.go:1006`).
8. **No controller and no stop.**
   - While a TV plays (DLNA, Cast, browser), the phone's player just looks paused.
   - Play silently stops the cast. Leaving the player stops the TV.
   - The engine supports play, pause and seek on the TV, but the UI never sends them.
   - The copy claims "this phone stays the remote".
9. **Structure:**
   - four method handlers branch separately in `api/casting.go`, an upstream file now 1,272 lines;
   - the TV's position reaches the engine only through UI polling;
   - typed error codes in 5 places, free strings everywhere else;
   - DIDL, subtitle-URL and `xmlEscape` code duplicated;
   - a command can block on a 10 s rediscovery;
   - one LG TV is listed twice;
   - English device names are built in the engine.

## Done tonight: the stopgap (trip-2 APK, before this plan)

Commit 58455dc4e6; APK at the `android-trip-2` prerelease. These are committed as their own commit so the owner can test on the real TV now. The cleanup then replaces most of them.
- The engine reports core's types (`tv`, `chromecast`) and keeps its method in `kind`.
- The browser cast waits until core lists the device.
- The SSDP search runs per address.
- The media server keeps a stable id and address.
- Smart View:
  - the TV is taken only while a video is loaded and released on stop;
  - add-on subtitles go to the TV through a new bridge method, `screen-subtitles` (mpv's secondary subtitle, drawn by the TV's layer);
  - the phone's own subtitle layer is hidden while the TV has the video.

## Design (decided up front; visuals in Part 2)

- **The engine owns casting.** It publishes a `cast` block in the state document (`GET /state`, SSE):
  - `devices`: one entry per TV, merged by address, with `name`, `methods` ranked **per source** (DLNA first when the TV's Sink list takes the file as it is, so HEVC HDR stays HDR; Google Cast first only when it can play the file directly; otherwise the one that needs no conversion), `reach` (found or manual) and `lastSeen`;
  - `session`: device, method, `status` (`connecting`, `playing`, `paused`, `buffering`, `stopped`, `failed`), position and duration (read from the TV by the engine), format (original or converted, with the reason), subtitles, and `error` (a typed reason);
  - `searching`: whether a discovery round is running.
- **Commands are REST with typed error codes** (`/cast/<name>` is taken by `browser`, `mediaserver`, `retry`, `probe`, `network`, and the browser's device id is `browser`, so the device goes in the body):
  - `POST /cast/load` takes `{device, method?, source, title, time, subtitles}`;
  - `POST /cast/session` takes `play`, `pause`, `seek`, `subtitles`, `another-way` and `stop` (no volume: nothing implements RenderingControl yet);
  - `POST /cast/search` kicks a discovery round (the existing singleflight; results merge with `lastSeen`); the sheet calls it on open and every few seconds, as it refreshes today. No lease;
  - `network` stays the on-demand `/cast/network` route, not state.
  - Errors: `device_gone`, `tv_refused`, `tv_unreachable`, `not_castable`, `no_lan`, `ladder_end`, `timeout`, `no_session`.
- **The UI stops using core for casting.** Core keeps `PlayOnDevice` for external players only, so `useCastDevice` and the core event hooks go. Nothing in core reads the casting state (verified in the source). This reverses finding 50's "every target is a `/casting` device driven by core" (core never could: it refuses our types); Part 5 updates finding 50.
- **Core's Player model stays the source of watch progress.** Library progress, Continue Watching, watched marks, the Next episode, add-on subtitles and binge-watching live in core and the UI, not the engine. While casting, the player route stays loaded and its time follows the engine's `session.position` (pushed through the state stream, replacing `useCastPosition`'s polling).
- **Methods are sessions in `internal/cast`** behind one `Session` interface (load, play, pause, seek, subtitles, stop, status). Discovery stays one function that merges SSDP, mDNS and manual results; no provider abstraction:
  - DLNA (moved out of `api/casting.go`);
  - Google Cast;
  - Browser, which LG's SSAP launcher reuses;
  - the media server, which is a "show in the TV's media app" publish, not a session.
  - The format ladder applies to every provider that can tell a refusal.
  - `api/casting.go` (upstream's file) keeps its functions where they are, so upstream merges stay easy; our session code lives in our own files and calls them. `GET /casting` returns the cached merged list without starting a discovery round (core still calls it).
- **The engine reads the TV's position itself:** DLNA `GetPositionInfo`, Cast media status, and the browser page's poll. Each session polls in its own goroutine and kicks the state feed (as smart play's `Changed` does); `buildState` only reads the cached values.
- **Who controls the TV.** When the TV's current URI is no longer ours (another phone or the remote took it), the session ends as `taken`. After an engine restart the cast is reported ended, not resumed.
- **Leaving the player while casting** is the one open UX decision (Part 2): (a) ask "Keep playing on <TV>?" and stop on No, with casting tied to the player; or (b) keep the player route loaded behind a mini bar on other screens, so the TV keeps going and progress still flows through core. The next episode on the TV follows the player's Next, either way.
- **Fallbacks never double-play.** An automatic switch to another method first stops the one that failed. The TV's browser is never automatic (someone has to type the address).
- **Stop ends everything the cast started:** the session, its HLS transcode, and the media server (which also has an idle timeout).
- **Discovery never blocks a command:**
  - it runs in the background, kicked by `POST /cast/search` while the sheet is open;
  - results merge across rounds, and a TV drops only after it goes unseen for a while;
  - errors are logged per interface;
  - Smart View's Wi-Fi Direct and carrier interfaces are excluded from SSDP and from the LAN address pick.
- **Smart View and HDMI stay app-owned,** as the second screen that plays our own player:
  - the bridge's `external-display` (already `{name, width, height}`) gains `hdr`;
  - the UI shows the same controller with Stop, which hands back to the phone;
  - the app keeps playing with the phone locked (the keep-alive reason `screen`);
  - flapping displays are debounced.
- **Android notification while casting:** the title and the TV, with pause and Stop; tapping it opens the player.
- **The three "Open in the TV's …" buttons** (casting.md settled "always shown") become per-TV "Other ways" plus the help panel; the decision changes on purpose, and casting.md says so.
- **Every automatic choice is named** (owner rule). Examples: "Playing a 1080p copy (this TV can't play HEVC)", "Using the TV's browser (the TV didn't answer DLNA)".
- **One vocabulary:**
  - "TV", "Play on", "Playing on <TV>", "Stop", "Mirror screen", "converted copy";
  - device names come from the TV, and the UI writes the method labels (i18n).

## Part 0: Stopgap, instrumentation, reproduction
- Done: the stopgap is committed (58455dc4e6) and the trip-2 APK published. The owner tests the four paths on the AU7700 and reports back; every later part also ships a test APK (a GitHub prerelease, installed with adb).
- **Engine logs** (Info, permanent):
  - per-interface discovery results and errors;
  - the LAN address pick and why;
  - every cast load or command with its device, method, format and outcome;
  - what the TV sent back.
- **A local "TVs met" record** (`research/data/`, never committed): model, methods found, and which one played. It backs the ranking.
- **Reproduction harness:**
  - Emulator: the overlay display for Smart View; the engine's fake Google Cast and LG.
  - PC: Kodi as a DLNA renderer, a DLNA browse script as a Samsung stand-in, headless Edge as the TV browser.
  - Driven from the real UI through CDP: `research/lab/cast/castrepro.mjs`.
  - It prints each path's outcome and time to first frame.
- **Finding:** `research/findings/57-casting-flow.md` (before).

## Part 1: Engine: one cast service
1. **Sessions:**
   - a `Session` interface; DLNA (calling `api/casting.go`'s functions where they are), Google Cast and the browser implement it; LG reuses the browser;
   - position polling per session in its own goroutine; `taken` detection.
2. **Discovery:**
   - `POST /cast/search` kicks a round; merge by address with a staleness timeout; manual TVs kept;
   - the per-address search (the stopgap) kept;
   - the interface filter by name prefix (`p2p*`, `rmnet*`, carrier), so the phone's hotspot still counts.
3. **The cast state:** the `cast` block in `/state` (Go types, then `mise run gen`), position tracking per provider, and typed failure reasons.
4. **Commands:**
   - `POST /cast/load` and `/cast/session`;
   - automatic method choice by rank, with fallback on `tv_refused` or `timeout` (stopping the failed method first); every fallback named in the state;
   - the ladder applies to all sessions;
   - Stop ends the session's HLS transcode.
5. **`/casting` stays working for core** while Parts 1–2 still cast through it: `type` stays `tv`/`chromecast`, and the status shape `useCastPosition` reads is kept. `casting_compat_test.go` plus a type test gate those commits. `GET /casting` serves the cache.
6. **Media server:**
   - DIDL with `size` and `duration`;
   - one shared DIDL builder with DLNA push;
   - one subtitle-URL helper and one `xmlEscape`;
   - stops on the controller's Stop and after an idle timeout.
7. **Gateway:** the LAN pick excludes p2p and carrier interfaces; a change of address is published and the TV-browser page is told (no silent rebinding).
- **Checks:** Go tests per session (fakes for DLNA, Cast and LG), discovery merge and staleness, the fallback order (no double play), `taken`, state snapshots; `mise run test:go`; the repro harness from the real UI.

## Part 2: UI design pass (the owner picks from previews)
A local HTML preview page at phone and desktop widths, with real strings:
- **The cast sheet:**
  - (A) Cast-standard: TV rows with "Other ways" behind a chevron;
  - (B) destination switcher, with a "This phone" row first and choosing it stops;
  - (C) travel-first guided screen with ranked fallbacks.

  I recommend a mix: B's list with "This phone", A's "Other ways", and C's help that opens by itself when nothing is found after about 8 s.
- **The controller while casting:** an overlay on the player (artwork, "Playing on <TV>", the TV's position, play/pause, ±10 s, subtitles, volume where the method has it, Stop, "Not right? Try another way"), plus a mini bar on other screens.
- **Smart View and HDMI:** the same controller, titled "Mirroring to <TV>", with an HDR notice when the TV gets SDR (built in Part 4 with its bridge change).
- **Leaving the player while casting:** option (a) or (b) from the design.
- **Cast button states:** unavailable, idle, connecting, casting.
- **The TV page copy,** matched to the sheet.
- **The Android notification.**

## Part 3: UI build
1. **`ui/src/cast/`** becomes the one cast module, used only through `stremio/cast`:
   - `useCast()` reads the engine's `cast` state;
   - `castCommand()`;
   - `CastSheet`, `CastController` and `CastMiniBar`.
2. **Player integration:**
   - the cast button opens `CastSheet`;
   - while casting, `CastController` replaces the paused-player look, and the player's time follows `session.position` (progress keeps flowing through core);
   - Play no longer stops the cast silently;
   - leaving the player follows the option picked in Part 2.
3. **Delete:** `useCastDevice`, `useCastPosition`'s polling and `castPosition`, the core-event cast hooks (`Player.js:741`, `ServicesToaster`'s cast toast), `CastSheetExtras`' ad-hoc state, the `pendingCast` wait, and the type filter.
4. **Errors:** typed codes mapped once, and every failure shows its reason and the next way.
- **Checks:** Jest tests for the cast hooks, the sheet states and `useScreenSubtitles`; `mise run test:ui`; the repro harness.

## Part 4: Apps
- **Smart View controller** (UI) together with its bridge change, in one commit: `useExternalDisplay` and `useScreenSubtitles` feed the same controller; Stop hands the video back to the phone (`release-external-display`).
- **Android:**
  - `Player`'s "loaded" follows its own commands, with a short grace so a swap (Next episode) doesn't flash the phone's screen on the TV;
  - the add-on track `screen-subtitles` adds is hidden from the UI's embedded track list;
  - `ExternalDisplay` debounce, mode-change updates and an `hdr` flag;
  - pause when the screen disappears while the app is in the background;
  - the keep-alive reason `screen`, started by the app while it is in front (Android refuses a foreground service from the background);
  - the casting notification with pause and Stop (reads the engine state, as the download notices do);
  - the diagnostics logs removed or kept at debug.
- **Bridge:** `external-display` gains `hdr`; `screen-subtitles` (stopgap, kept); `release-external-display` for Stop; the unused `nearby-screens.address` dropped. `mise run test:contract android|windows`.
- **Windows:** the desktop layout of the sheet and controller, with no app change. Windows has no second-screen player today; that goes on the roadmap.

## Part 5: Docs and review
- Finding 57 (before and after); finding 50 updated (core no longer drives casting).
- `docs/roadmap/casting.md` rewritten to the end state, with the drift listed by the research audit fixed.
- The `android.md` items closed.
- The root `CLAUDE.md` architecture line: the engine owns casting, and the UI reads the `cast` state.
- **Final adversarial review** of what was built, then fixes.

## Verification
- **Checks:** `mise run test:go`, `test:ui` and `test:android`; `test:contract android` and `windows`; CI green per part. The repro harness from the real UI gates every part (the real UI was never tested before, and that is what broke).
- **Repro harness (PC and emulator), from the real UI:**
  - DLNA to Kodi;
  - the browser page in Edge;
  - the media server listed and browsable;
  - Smart View on the overlay with add-on and embedded subtitles;
  - fake Google Cast;
  - for each: time to first frame, the controller in step with the TV, Stop, and leaving the player keeps the TV playing.
- **Owner on the AU7700** with each part's APK:
  - the TV listed by name;
  - one tap plays, with subtitles;
  - the controller, Stop, "Other ways";
  - the media app lists and plays;
  - Smart View with add-on subtitles.

  Results go into finding 57.
- **Test hygiene:** play muted, stop after tests, and delete test downloads.

## Order
Part 0, then Part 1 (engine). Then Part 2, where I stop for the owner to pick visuals. Then Parts 3 and 4, then Part 5. Commits on main per part, with CI green before the next. Each part gets a mini plan file (`docs/roadmap/casting-cleanup/part-N.md`), then explore, build, test, and a Done section.
