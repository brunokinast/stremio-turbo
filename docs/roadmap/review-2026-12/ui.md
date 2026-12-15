# UI review (ui/src): smartPlay, cast, player target, parked slot, engine store

Read-only review, 2026-12-15, HEAD a973349e56. Every finding below was checked against the code. Focused tests run: `npx jest tests/cast tests/engine tests/smartPlay`, 8 suites and 36 tests, all pass. The full `mise run test:ui` wasn't run.
Paths are relative to `ui/src/` unless they start with `engine/`.

## High

### H1. The TV's remote Stop counts as "the video ended": the next episode starts on the TV, or the player closes
- **Where:**
  - `engine/internal/api/casting_session.go:341-345`: `STOPPED`/`NO_MEDIA_PRESENT` after `played` becomes `CastEnded`, whatever the position.
  - `engine/internal/types/cast.go:48` documents this on purpose: "ended: the TV stopped by itself (the end, its remote)".
  - `cast/usePlayerCast.ts:164-166`: `status === 'ended'` calls `onTVEnded`.
  - `routes/Player/Player.js:298-301`: `onTVEnded` calls `followCast(...)` and then `onEnded()`.
  - `Player.js:280-296`: `onEnded` sends core `ended()` and `nextVideo()`, then either navigates to the next episode (binge watching) or calls `goBack()`.
- **What goes wrong:** at minute 10 of an episode the user presses Stop on the TV's own remote.
  - With binge watching on, the UI runs the "finished" path, and the next episode loads on the TV.
  - With binge watching off, or for a movie, the player route closes (`goBack`).
  - Either way core gets `Ended` and `NextVideo`, and the toast says "The TV finished".
- **Why the UI can't tell the cases apart:** the same poll that sees `STOPPED` overwrites `cs.Position` with the TV's `RelTime`, which is usually 0 when stopped (`casting_session.go:323`). So the UI has no reliable last position to check against `duration`.
- **Fix (engine-owned fact):**
  - The session keeps the last position it saw while playing.
  - It ends as `ended` only when that position is within a few seconds of `duration` (or the TV reports end of media).
  - Anything else becomes a new status, e.g. `stopped-on-tv`, with the position kept.
  - The UI runs `onTVEnded` only for a real `ended`, and resumes or toasts for the rest.
  - Add an engine unit test for both endings, and a UI test for the mapping.

### H2. A parked player navigates the app when its TV video ends (`goBack()` pops the screen the user is on)
- **Where:**
  - `usePlayerCast.ts:147-171`: the end effect runs whether or not the player is visible.
  - `Player.js:298-301` → `onEnded` (`Player.js:280-296`) → `handleNextVideoNavigation` (`272-278`) → `goBack()` or `navigate(..., { replace: true })`.
  - `router/useGoBack.ts:14-15` is `navigate(-1)`.
  - `router/Routes.tsx:181-186`: the parked player stays mounted, with `focused=false` only.
- **What goes wrong:** a movie plays on the TV, and the user browses Board → Search with the player parked. When the TV reaches the end (or the remote stops it, see H1), the hidden player:
  - with no next video, or binge watching off, calls `goBack()`, and the app jumps from Search back to Board by itself;
  - with binge watching on, calls `navigate(metaDetailsStreams, { replace: true })`, which replaces the user's current screen (its history entry is lost) with the next episode's page.
- **Evidence:** nothing on the `onTVEnded` or `onEnded` path checks `useRouteFocused()` or the parking state. The castrepro harness covers "leave, the mini bar shows, return", not "the TV ends while parked".
- **Fix:**
  - The cast's end decides what happens by where the player is.
  - When parked (not route-focused), never call `goBack` or a replacing `navigate`.
  - With binge watching, follow the next episode on the TV without moving the user. Either load it through the engine with core's `nextVideo` (the parked player swaps its own location only if it is reopened), or push the next player route into the parked slot only.
  - Without binge watching, just close the parked player and show a toast.
  - Put this behind one function, e.g. `castEnded({ parked })`, with a unit test.

### H3. While parked, how a cast ends is lost or misreported, and the mini bar's Stop briefly un-hides local playback
- **Where:**
  - `Player.js:209-220`: `parkable = tvCast.casting || externalDisplay !== null`.
  - `Routes.tsx:246-249`: the parked player unmounts as soon as parking ends.
  - `usePlayerCast.ts:124-129, 147-171`.
  - `phonePlayer/useExternalDisplay.ts:22-29`.
- **Failure scenarios (the player is parked, the user is on another screen):**
  1. **The TV fails or is taken** (`tv_unreachable` after the TV turns off; another phone takes the TV):
     - the session is no longer live, so the parked player is unmounted;
     - the end effect has no branch for `failed` or `taken` (only `ended` and `stopped` toast);
     - the reason is only ever shown by the `CastController`, which is gone;
     - so the mini bar just vanishes. This breaks the casting plan's rule that every failure says what failed.
  2. **TV Stop from the mini bar:**
     - `parked.onStop` → `tvCast.stop` sets `resumeHere`;
     - in the same commit, the cleanup `showLocalPicture(shell, true)` (vid=auto) and `video.setPaused(false)` run before `setParked(null)`;
     - Routes then unmounts the player;
     - so mpv gets "show picture and play" and then the unload. On Android the parked mpv surface showed through other screens (trip-8, `player/target.ts:67-70`), so this risks a flash of video plus an audio blip on the Board.
  3. **`stopped` (from another device of ours) while parked:** the toast "Stopped on the TV. Back on this phone." is wrong, because the player is closed, not playing here.
  4. **Smart View or HDMI while parked:**
     - the mini bar's stop button is labelled `CAST_BACK_HERE_SHORT` ("Play on this phone", `cast/castView.ts:62`);
     - it calls `releaseExternalDisplay`;
     - per the contract (`apps/contract/bridge.schema.json:66`) the app then sends `external-display {name:null}`, parking ends, and the player unmounts;
     - so "Play on this phone" stops playback.
     - The same goes for a screen that disconnects while parked: "… disconnected: back on this phone" (`useExternalDisplay.ts:27`), while the video is closed.
- **Fix:**
  - Treat "parked" as a state the end logic knows about.
  - When parked: a toast with `castErrorKey(session.error)` for `failed` and `taken`, and a "Stopped on <TV>" text for `stopped`.
  - Never `setPaused(false)` or show the picture.
  - For a second screen, either keep the player and reopen it ("Play on this phone" opens the player route), or label the button "Stop".
  - Optionally, the mini bar keeps a failed state for a few seconds instead of vanishing.

## Medium

### M1. The engine store gets stuck in `connecting` when `/state/stream` answers anything but 200
- **Where:** `engine/store.ts:149-167`; the test is `tests/engine/store.test.js:72-82`.
- **What goes wrong:**
  - Per the SSE spec, a non-200 status or a wrong Content-Type fails the connection: readyState becomes CLOSED, one `error` fires, and there is no reconnect.
  - `onerror` only falls back after `STREAM_FAILURES = 3` errors in a row. So after a single fatal error there is no poll, no retry timer, and `status` stays `connecting` forever.
  - The 404 path that sets `unsupported` lives in `sync()`, so it is never reached.
  - Consequences:
    - `useDownloads().loaded` (`smartPlay/downloads/downloads.ts:26`) never becomes true;
    - the cast, smart play and downloads views stay empty against a non-Turbo server, or after a one-off 5xx from the stream endpoint.
- **Evidence:** the test calls `es.onerror()` three times by hand, which a real EventSource never does after a 404. So the test masks the bug.
- **Fix:**
  - In `onerror`, if `es.readyState === EventSource.CLOSED`, fall back at once: `closeStream(); poll();` plus the retry timer. `poll` then classifies a 404 as `unsupported`.
  - Fix the test's fake to set `readyState = 2` and fire once.

### M2. The hidden parked player keeps its gamepad handlers and steals input from the visible screen
- **Where:**
  - `Player.js:618-626`: `gamepad.on('buttonX')` and `gamepad.on('analogRight')` aren't gated by `routeFocused`, unlike the keyboard (`Player.js:925, 1004`).
  - `services/GamepadContext/GamepadProvider.tsx:74-93`: the last-registered handler wins.
- **What goes wrong:**
  - The handlers' deps change as `video.state` changes (the position sync every 10 s while casting). Each change re-registers them, so they become the latest again.
  - On Board or Search with a TV cast going: X toggles the TV instead of the app's `guide` handler, and the right stick seeks the TV or changes its volume.
- **Root cause:** upstream's Player assumes it is unmounted when not visible. Parking broke that assumption, and only the keyboard was adapted.
- **Fix:**
  - Make the parked player inert by rule: every global input (gamepad, wheel, `useContentGamepadNavigation`) registers only when `routeFocused`.
  - Media Session is the one wanted exception (OS media keys drive the TV).
  - A small `usePlayerInputs(routeFocused)` wrapper keeps the upstream diff small.

### M3. Error codes are mapped to text by hand, and the lists drifted: English engine text reaches users
- **Where:**
  - `smartPlay/engineError.ts:9`: `CODES` lacks `no_episode`, `no_leader` and `conflict`, which `engine/internal/api/play.go:304-323` returns.
    - Those fall back to `SMART_PLAY_ERROR_GENERIC` "That didn't work: {{message}}", with the Go error text ("no leader yet", "the session has no episode").
    - "Keep the leader now" pressed before a leader exists is a realistic trigger.
  - `engine/internal/play/watch.go:372,390`: `ahead-failed` events carry `Reason: err.Error()`.
    - `usePlayerSmartPlay.ts:148` → `notify.ts:30` shows it raw: "Couldn't download S2E3 ahead: <Go error>".
  - `cast/castHelp.ts:33` keeps a second, separate list (`CAST_ERROR_CODES`). It matches the engine today, but only by hand.
- **Fix:**
  - Export the code sets from Go (as `JobReason` already is) into `generated.ts` as string unions.
  - Map them in the UI with `Record<Code, string>`, so `tsc` fails when a code has no text.
  - `ahead-failed` sends a `JobReason` instead of `err.Error()`.
  - One client for both: fold `castRequest`/`CastError` into `engineFetch`/`EngineError`, so there's one error type and one network-error path.

### M4. The UI re-derives decisions the engine owns
- **Space rule:** `smartPlay/downloads/SeasonDownload.tsx:27, 178`.
  - It hardcodes `SPARE = 10e9` and disables a row when `row.bytes + SPARE > disk.free`.
  - The engine already publishes `disk.spare` (`generated.ts:146`, used by `notices/DiskCheck.tsx:63`).
  - The engine's own rule is per file, counting what is already downloaded: `size - done + diskSpare <= free` (`engine/internal/engine/downloads.go:851-857`).
  - So the UI can block a season the engine would accept (episodes partly downloaded), and it drifts if `diskSpare` changes.
- **Weak seeders:** `smartPlay/tiers.ts:11` mirrors `WEAK_SEEDERS = 10` from `engine/internal/play/tiers.go:15`.
  - `SeasonDownload.tsx:132` and `QualityRows.tsx:138` use it.
  - The engine publishes `weak` for tiers but not for season rows (`SeasonRow.weakest` only).
- **Which files are videos:** `smartPlay/downloads/watchDownload.ts:16`.
  - The `NOT_VIDEO` regex decides what can be watched.
  - Round 2 moved this to the engine (`playableVideo`; extras are never listed).
- **Type guesses:**
  - `watchDownload.ts:35`: `videoId.includes(':') ? 'series' : 'movie'`;
  - `routes/Downloads/Downloads.tsx:256`: `e.type ?? 'series'`, which contradicts round 2's "one flow for every video".
- **Fix:**
  - The engine publishes `SeasonRow.fits`, `SeasonRow.weak` and `Download.playable` (or drops non-playables), and always sets `type`.
  - Then delete the UI constants.

### M5. Player.js carries about 200 added lines of Turbo wiring in an upstream file
- **Where:** `routes/Player/Player.js`, diff against the upstream merge base `9b5ae6ea`.
  - It's the largest upstream touch point: about 265 changed lines, against 34 in `Routes.tsx`.
  - It includes dead code: `playbackDevices` (`Player.js:86`) is computed and never used since `CastDevicesMenu` went.
  - The chromecast `casting` state (`83-85, 718-746`) is upstream's and still drives `forceTranscoding`.
- **Risk:** every upstream Player change (they're frequent: #1576 was the last merge) conflicts in the middle of cast, parking, smart play and phone-player code.
- **Fix:**
  - Move the Turbo block (`tvCast`, `controllerView`, parking, `onTVEnded`, `parkActions`, screen subtitles, the fullscreen policy) into one `usePlayerTurbo({ player, video, ... })` in `cast/` or `phonePlayer/`.
  - It returns the props for `CastController` and `CastSheet` and the play/pause interceptors.
  - Player.js keeps a handful of one-line touch points. Delete `playbackDevices`.

### M6. The riskiest logic has no tests
- **Not covered:**
  - `router/Routes.tsx` `getNextViews` (a pure function deciding which view is parked, kept or dropped): no test.
  - `usePlayerCast` end transitions (ended, stopped, failed, taken × visible or parked × resumeHere), which is where H1-H3 live: no test.
  - `useSmartPlay` handoff and autoplay effects: no test.
- **What exists:** `tests/cast/cast.test.js` covers pure helpers only (`listedTVs`, `followCast`, `mergeScreens`, `castView`).
- **Fix:**
  - Unit tests for `getNextViews`: park, unpark, reopen with the same key, open another player.
  - Pull the end decision out of `usePlayerCast` into a pure `castEndAction(was, now, { parked, resumeHere, binge, hasNext })`, test it as a table, and let the hook only execute it.

## Low

- **L1. The delete dialog is frozen at open.**
  - `routes/Downloads/Downloads.tsx:116-121, 178-181`: `bytes`, `mode` ("stop" vs "delete") and the records are snapshotted when the dialog opens.
  - Round 2's design item 5 ("The delete dialog reads live sizes") isn't in its Done list and isn't done.
  - Files being played are silently filtered out. If every selected item is streaming, the click does nothing, with no notice.
  - Fix: keep keys in `pending`, derive sizes and mode from the live list, and toast when items were skipped as playing.
- **L2. A reused (parked) player instance never consumes the held-start flag.**
  - `player/target.ts:22-41` keeps a module flag, `holdPending`.
  - `smartPlay/startBuffer.ts:244` reads it only in a `useState` initializer, that is, on mount.
  - The case: another video opened while a TV plays goes through Details' handoff (`useSmartPlay.ts:225` `holdNextStart` sets mpv `cache-pause-initial=yes`, `cache-pause-wait=4`) into the same parked Player instance.
  - So `endHold` never runs. mpv keeps a 4 s stall wait until a later Player mount takes the stale flag.
  - Fix: key the hold by stream URL (the handoff stores the URL; the player takes it when `video.state.stream` changes), not by mount.
- **L3. The parking store churns.** `Player.js:210-219`: `setParked` runs in an effect with no deps and publishes a new object on every Player render (several times a second). `CastMiniBar` (`useParking`) re-renders each time. Fix: publish only when the view's fields change, e.g. a shallow compare in `setParked`.
- **L4. i18n and a11y gaps.**
  - `cast/CastController.tsx:90` `aria-label={'Back'}`; the play button (`:130`) has no label; `aria-label={\`-${seconds} s\`}` (`:126,133`).
  - `cast/CastMiniBar.tsx:47` `'Play' : 'Pause'`.
  - `CastMiniBar.tsx:37` is a `role="button"` div that contains buttons (nested interactive controls).
  - Units are hardcoded: `routes/Downloads/DownloadRow.tsx:88` (`MB/s`), `SeasonDownload.tsx:151,193`, `QualityRows.tsx:96` (`GB`).
  - The root rule says user-facing text goes through `i18n.en.json`, and `tests/i18nScan.test.js` doesn't catch attributes.
- **L5. The mini bar covers page content.** `cast/CastMiniBar.less:5-33` is fixed at the bottom; on a phone it spans the full width above the nav bar. Only Downloads makes room (`routes/Downloads/Downloads.less:790`). On Board, Discover, Library and Details the last row or actions sit under it. Fix: one global rule, e.g. a CSS var `--mini-bar-height` set while parked, which `.route-content` scroll areas pad by.
- **L6. Controller steps use stale values.** ±seek and volume steps are computed from the last published `position` and `volume` (`CastController.tsx:126,133,145,152`). Repeated taps inside one state round trip collapse into one step. Fix: relative commands (`seek?by=`), or an optimistic local value until the session catches up.
- **L7. Back can switch the TV's video.** The history can go back into an older player entry while a different video is parked. `Routes.tsx:181-186` reuses the parked instance (same key) with the older location, and the follow logic (`usePlayerCast.ts:190-197`) loads that older video on the TV. The history is Player A → Details B → Player B → back → back. This mirrors upstream's local behaviour, but on a TV it's surprising. Consider not following on POP navigation.

## Architecture-level observations

1. **Parking is a lifecycle mode that upstream's Player doesn't know about.** Most defects above (H2, H3, M2, L2, L7) come from one thing: a component written to be unmounted when hidden now stays alive and keeps doing things: navigating, taking input, resuming playback, consuming one-shot flags.
   - Make "parked" an explicit input to the Turbo layer, via `useRouteFocused()` or a `useParked()`.
   - Define what a parked player may do: drive the TV, report progress to core and the engine, Media Session. Everything else is off.
   - Test that contract (M6).
2. **The UI still decides some engine facts** (H1's "ended", M4's space, weak and playable rules, `BEFORE_TV` in `usePlayerCast.ts:20`, which encodes which load errors produce a session).
   - The root `CLAUDE.md` rule ("whoever owns the facts decides") is followed for smart play's sessions and download states.
   - It isn't followed for these edges. Each one is a constant or regex that silently drifts from Go.
3. **There are two engine HTTP clients and two error tables** (`engine/client.ts` and `cast/castHelp.ts` plus raw `fetch` in `searchTVs` and `castReport`).
   - Casting predates the shared client.
   - One `engineFetch` with typed, generated code unions would remove a class of drift (M3).
4. **Progress while casting is a workaround that costs work.**
   - The local mpv stays loaded, paused, with `vid=no`, and is `setTime`d to the TV's position every 10 s (`usePlayerCast.ts:131-140`), just so core's `TimeChanged` follows the TV.
   - Each re-seek makes the local player read again from the engine at the TV's position. That's a second reader on the torrent, and more battery use on the phone. Not measured.
   - Worth measuring the bytes the parked local player pulls per minute of a 4K cast.
   - If it's material, an alternative is dispatching core's player time directly (as `useCastPosition` once did, but from the state stream) and unloading the local file. The only cost is a reload when the video comes back to the phone.
5. **Store robustness:** the store fetches the full document on every gap, and a gap triggers one `sync()` per out-of-order patch until the first fetch returns (`store.ts:66-70`). In poll mode `sync` replaces the whole document even when `rev` is unchanged (`s.rev >= snapshot.rev`, `store.ts:95`), so every selector re-renders every 5 s. Small, but cheap to fix: keep one sync in flight, and use `>` for the same boot.
6. **Module boundaries are mostly respected.** Minor leaks: `phonePlayer/useExternalDisplay.ts:12` imports `stremio/cast/screens`, `smartPlay/downloads/downloads.ts:14` imports `stremio/engine/client`, and `cast/useCast.ts:8-9` reaches into `engine/hooks` and `engine/generated` instead of the `stremio/engine` index.
