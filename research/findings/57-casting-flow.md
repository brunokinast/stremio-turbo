# 57: Casting from the real UI, before and after the cleanup

Every casting path failed on a real TV (Samsung AU7700, Tizen 6, 2021) at an Airbnb, 2026-12-11..13. Earlier casting tests (finding 50) drove the engine's API with Kodi, Macast, headless Edge and scripts; none went through the UI and stremio-core, which is where most of it broke. This finding is the "before" for the casting cleanup (`docs/roadmap/casting-cleanup/plan.md`).

## How it is measured
`research/lab/cast/castrepro.mjs` drives the Windows app's UI through DevTools as a user does (opens a video, taps the cast button, picks a TV or a method) against `faketv.mjs`, a stand-in TV on the PC's LAN address:
- a DLNA renderer with a Samsung-like description and Sink list, which fetches the media like a TV (ranged GET) when told to play;
- a media-app client that finds "Stremio Turbo" by SSDP (its M-SEARCH and the server's NOTIFY), Browses it, refuses a chunked reply, and fetches the first item;
- headless Edge as the TV's browser.

A path passes only when bytes reach the TV (or the video plays in Edge), not when a request returns.

## Results

| Path | Installed release (before 12-13) | Stopgap (58455dc4e6) | Stopgap + Part 0 fix |
|---|---|---|---|
| DLNA from the TV's row | fails: core lists the TV, the sheet says "No cast devices found" | — | works: bytes 0.27 s after the tap; the TV is listed 2–26 s after the sheet opens |
| TV's browser | fails: "That didn't work" | fails the same way | works: playing in Edge 1.7 s after the address is opened |
| TV's media app | fails: not found | — | works through NOTIFY; listed, Browse not chunked, the item serves bytes |

## Causes found
1. **Core refuses every engine device** (fixed by the stopgap). stremio-core 0.67.2 casts only to `type` `chromecast` or `tv` (`casting.rs:53`); the engine reported `dlna`, `googlecast`, `lg` and `browser`. Core failed with "Casting device or source is unavailable" and never asked the engine, and the player's own filter hid the rows.
2. **The cast sheet called the engine on the wrong address** (fixed in Part 0). Its requests went to `streamingServer.baseUrl`, the LAN address the engine advertises to other devices (`http://192.168.0.124:11470`). The API listens on 127.0.0.1 only, so every `/cast/*` call (the browser page, the media app, "Can't find your TV?", "Try another way") was refused. The engine connection in `ui/src/engine/` already used core's loopback `selected.transportUrl`; the cast code now does too.
3. **The browser race** (stopgap): the cast to `browser` was sent before core listed the device.
4. **A TV appears only at the next discovery round:** up to 30 s (the device cache) after it starts answering; 22–26 s in two runs.
5. **The TV's status fails on a missing field:** `GET .../player/status` answers 502 (`strconv.ParseInt: parsing ""`) when the TV leaves out `RelCount`/`AbsCount` in `GetPositionInfo`. The resume-point check then gives up ("the TV didn't go to the resume point").
6. **The media server doesn't answer M-SEARCH on the PC:** its NOTIFY announcements arrive, but searches get no answer (the router's do). A TV that only searches would not list it. Android has no `MulticastLock` either (the Wi-Fi chip may filter incoming multicast). Its items have no `size` or `duration`.
7. **The TV page** still says "Press OK to start." while the video plays.
8. **Smart View** (emulator overlay display): add-on subtitles are HTML in the WebView, so they stayed on the phone (stopgap: `screen-subtitles`); the app took the TV as soon as it appeared, so mirroring the phone turned the TV black (stopgap: only while a video is loaded).

## Engine logs added (Part 0)
- `casting: discovery`: time, LAN address, every SSDP responder (name and model), unreadable descriptions, the listed devices, the SSDP error.
- `casting: cast command`: device, kind, command, status, time, and the engine's reply when it failed.
- `cast: listening for TVs`: the interface the gateway picked and every interface's address.
- `cast: media server request`: who asked what (the TV's user agent, the path, the SOAP action), and whether the address was current.

## After the cleanup (2026-12-13, Parts 1–4)
The same harness, through the new sheet, controller and mini bar (`ui/src/cast/`), on the engine's published `cast` state instead of core:

| Path | Result |
|---|---|
| DLNA (open the TV, press play) | bytes 2.3 s after the tap; the controller shows "Playing on …" with the TV's position |
| Leaving the player | the TV keeps playing; the mini bar shows it, core's player model stays loaded (progress follows the TV), a tap returns to the controller |
| TV's browser | the Connecting screen shows the address; playing in Edge 2.8 s after the page opens |
| TV's media app | listed through NOTIFY, Browse not chunked, the item serves bytes |
| A TV that moved port (restarted) | the load fails as unreachable, the engine searches again and plays where the TV is now: 6.3 s after the tap |
| Smart View (emulator overlay) | the controller shows "Mirroring to …" with the SDR notice; "Play on this phone" brings the video back while the screen stays connected; the notification has Pause and Stop |

What changed, by cause above:
1. Core no longer casts: the UI sends commands to the engine, which keeps the TV list (merged by address, a missed TV kept 2 min) and the session.
2. The cast code uses the engine's loopback address (Part 0).
3. No race: the browser way is loaded as soon as its page is armed.
4. The sheet starts a search when it opens and every 5 s; the list comes through the state stream.
5. The TV's position is read as strings (empty fields allowed) by the engine itself, every 2 s.
6. Items have `size` and `duration` when the source is a torrent file. M-SEARCH on the PC is still unanswered (port 1900 is Windows' SSDP service).
7. The TV page says "Starting …" with a spinner and clears its text when the video plays.
8. Smart View: add-on subtitles go to the TV (`screen-subtitles`, the extra track hidden from the menu); the TV is taken only while a video is loaded, with a 4 s grace so Next episode doesn't flash the phone's screen.

Still to check on the real TV (the AU7700): DLNA of a 4K HEVC HDR file with subtitles, the TV page on Tizen 6's browser, and the media app's list.
