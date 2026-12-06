# Part 3: DLNA end to end, and the cast sheet

## Plan (after exploring)
- **Found:** upstream's flow is complete on the UI side.
  - `useCastDevice.ts` pauses the local player, dispatches core's `CastToDevice` with the stream URL, the position (ms) and the subtitles, follows `SetCastingSubtitles`, and resumes locally on `StoppedCasting`.
  - Core calls the engine's `/casting/:id/player`.
  - Missing:
    1. the TV's position never comes back, so the resume point and the local player stay at the moment the cast began;
    2. subtitles are acknowledged but never reach a DLNA TV.
- **Build:**
  1. **E2E with Kodi:** Kodi 21 as a UPnP renderer (`%APPDATA%/Kodi`, JSON-RPC on 8089 to mute it and read its state). A dev engine with DLNA on: discovery, load at a position, pause, seek, stop, status, on a public-domain torrent through the gateway.
  2. **Position back:** while casting, the UI polls the device's status every 2 s (`/casting/:id/player/status`, already in the engine) and keeps the paused local player's time in step. Stopping then resumes where the TV was, and core's library progress follows the player as it always does. This needs no new engine concept; the engine-side session can replace it once several providers exist (Part 5).
  3. **Subtitles to the TV:** load sends the subtitle URL (core's `subtitles.subtitlesSrc`, if core forwards it) published through the gateway as:
     - Samsung's `sec:CaptionInfoEx` in the DIDL, plus the `?subtitles=` header path;
     - a `res` with `text/srt`, which LG, Sony and Kodi read.
  4. **The cast sheet:** `CastDevicesMenu` becomes the sheet.
     - Header "Cast to a TV".
     - The TVs found, or a "Searching…" message.
     - A divider, then the fixed buttons available now: "Mirror screen to a TV". Parts 4 and 6 add "Can't find your TV?", "Open in the TV's browser" and "Open in the TV's media app".
     - Keeps upstream's structure (a small touch point).
- **Tests:**
  - engine: subtitle DIDL, with a test against the fake AVTransport;
  - UI: jest for the status-to-time mapping (`relTime` "01:02:03" → ms);
  - E2E with Kodi, measured: how long until it plays, whether seek works, and the position read back.
- **Risks:** Kodi's renderer may not honour Seek on a growing torrent file. Kodi may also need its window focused.

## Done (2026-12-06)
- **E2E with Kodi 21 as the TV** (UPnP renderer on this PC; a dev engine with DLNA on; Sintel, public domain):
  - Discovery: 2 s.
  - Load at 1:00 / 2:00 through the gateway: playing about 4 s after the request, at the resume point.
  - Pause, play, stop all worked.
  - Seek while playing: exact.
  - Seek while paused: Kodi refuses it (UPnP 501), so the engine now plays, waits for PLAYING, seeks, waits, and pauses again. 4/4 seeks landed exactly and stayed paused.
  - Subtitles: Kodi lists "subtitles (External)", enabled, from the gateway's `subtitles.srt`.
  - Status now carries the transport `state`.
- **Engine fixes found by the E2E:**
  - A PC with several adapters (VirtualBox here) listed the TV twice; devices are now deduped, preferring the Wi-Fi subnet.
  - Subtitles never reached a DLNA TV (upstream only acknowledged them). Load now adds an SRT `res` (converted by the engine, delay as offset) and Samsung's `CaptionInfoEx` / `CaptionInfo.sec`. A subtitle change reloads at the TV's position; a repeat does nothing.
  - Core (0.67.2's wasm) sends the subtitles separately, right after the load. Within 10 s of a load the TV may still report 0:00 or the previous item's position (Kodi did), so the reload uses the load's own start.
- **UI:**
  - `ui/src/cast/` (new): while a cast plays, the paused local player follows the TV. It polls status every 2 s and moves the player every 30 s and when the cast ends, so core's resume point follows the TV and stopping resumes where the TV was.
  - The cast menu became the sheet: title "Cast to a TV", "Looking for TVs on this Wi-Fi…", the TVs, a divider, then "Mirror screen to a TV".
- **Tests:**
  - engine: subtitles in the DIDL, reload on change only, resume point kept right after load, seek while paused (a stateful fake renderer);
  - UI: `tests/cast/castPosition.test.js`.
  - Checks: `test:go`, `test:ui` (102 tests, lint 0 errors, tsc ceiling).
- **Not verified:**
  - The sheet in the running app: the PC's screen is locked overnight and the dev shell stayed on about:blank. Logic is covered by the API-level E2E, which drives exactly the calls core makes.
  - Real Samsung/LG behaviour with `CaptionInfoEx`.
