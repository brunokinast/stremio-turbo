# Part 1: Engine: one cast session, published

**Explored.** Every method already answers one command shape, `POST /casting/{id}/player` (load, play, pause, seek, subtitles, stop, status), with a DLNA-style status (`state`, `relTime`, `trackDuration`, `format`). Core uses it; so can the UI, directly.

**Simpler than the plan:** no new `/cast/load` or `/cast/session` routes. `/casting/{id}/player` stays the one command route, for core and the UI alike. Below it are two additions: the engine tracks the session itself, and publishes it.

## Steps
1. **One dispatch.** `handlePlayerControl` parses once and calls `playerCommand(w, dev, cmd, params)`. The session code reuses the same path internally, so it never has a second implementation per method.
2. **The session** (`casting_session.go`):
   - one live cast at a time: device, kind, title, source, status, position, duration, format, error code;
   - started by a successful load from anyone (core or the UI); ended by stop;
   - a poller runs every 2 s (the status command) in its own goroutine and kicks the state feed;
   - status: `connecting` → `playing`/`paused`/`buffering`, then `ended` (the TV stopped by itself), `taken` (the TV plays something else), `stopped`, or `failed` (`tv_no_start` after 45 s, `tv_unreachable` after 10 s without answers).
3. **State:** `cast` in `/state` (`types.CastState`):
   - `devices`: one entry per TV, merged by host, with its methods (DLNA before Google Cast before the LG launcher; the UI offers the rest as "Other ways");
   - `session`;
   - `searching`;
   - `mise run gen`.
4. **Discovery never blocks:**
   - `/casting` and commands read the cache, and a stale cache starts a background round;
   - `POST /cast/search` kicks a round;
   - a TV stays listed until unseen for 2 minutes.
5. **Robust status:** `GetPositionInfo` read as strings (a TV that omits `RelCount`/`AbsCount` answered 502).
6. **Typed errors:** `device_gone`, `bad_source`, `not_castable`, `tv_refused`, `tv_unreachable`, `no_lan`, `ladder_end`, `no_session`.
7. **Stop ends the cast's HLS conversion.** The media server's `DELETE` is called by the UI's Stop (Part 3); its 30 min idle timeout stays.
8. **Network:** the LAN pick and the SSDP search skip Wi-Fi Direct (`p2p*`) and cellular (`rmnet*`, `ccmni*`) interfaces.
9. **Media server:** each item's DIDL carries `size` (from a HEAD of the source).
10. **TV page:** the "Press OK to start" text clears once the video plays.

**Moved to Part 3:** automatic switching to another method. The UI offers the next way with the failure's reason; within DLNA, the format ladder already steps down by itself.

**Checks:** Go tests (session lifecycle with the fake DLNA renderer, `taken`, `failed`, status without counts, discovery merge and staleness, the state block, typed errors), `mise run test:go`, and the harness from the real UI.

## Done
- **One command path.** `handlePlayerControl` parses once and calls `playerCommand`, which core, the UI and the session's own status poll all use. Each method is still one handler; there is no second implementation.
- **The session** (`api/casting_session.go`, `types/cast.go`):
  - a load starts it and Stop ends it;
  - the TV's own status moves it every 2 s: position, duration, play and pause, buffering;
  - the TV stopping by itself ends it as `ended`; another URI on the TV ends it as `taken`;
  - `failed` comes with `tv_no_start` (45 s) or `tv_unreachable` (10 s without answers);
  - an ended session stays in the state for a minute so clients can show how it ended.
- **The state's `cast` block:**
  - `devices`: TVs merged by host, each with its methods in order (dlna, googlecast, lg, browser), named after the TV's own name;
  - `session` and `searching`;
  - types generated with `mise run gen`.
- **Discovery never blocks.** `/casting`, the commands and the state read the cache; a stale cache, `POST /cast/search`, a manual TV, or a load that finds its TV unreachable starts a background round. Rounds merge, and a TV stays listed until it has been unseen for 2 minutes.
- **Typed errors** on every command failure: `device_gone`, `bad_source`, `not_castable`, `tv_refused`, `tv_unreachable` (dial errors and timeouts, including goupnp's flattened text), plus the existing `no_lan` and `ladder_end`.
- **Status works on TVs that leave `RelCount`/`AbsCount` empty.** `GetPositionInfo` is now read as strings; goupnp's typed call answered 502 on such TVs.
- **Stop and every new load end the previous HLS conversion** of the Google Cast and browser casts.
- **Network:** the LAN address pick, the SSDP search and the media server's announcements skip `p2p*`, `rmnet*`, `ccmni*`, `dummy*` and `tun*`. The route's own address is dropped when it sits on one of them (carrier NAT is a private 10.x address).
- **One DIDL builder** (`cast.MediaItem.DIDL`) for DLNA push and the media server. For a torrent file it adds `size` and `duration` from the gateway's cached ffprobe. There is one `xmlEscape`, the named-entity one that Samsung reads.
- **The TV page** clears "Press OK to start." once the video plays.

**Harness (real UI, PC):** DLNA OK (bytes 265 ms after the tap), browser OK (playing after 1.5 s, no stale message), media server OK. Size and duration show for torrent files only; the harness serves a plain URL.

**Left for later parts:**
- **The TV took 25 s to show in the sheet** on a fresh engine. Core asks `/casting` only on its own schedule. Part 3's sheet reads `cast.devices` from the state stream and calls `/cast/search` when it opens.
- **The session's title is "Stremio Turbo"**, because core sends none. Part 3 sends the title.
- **The media server still isn't heard through M-SEARCH on the PC** (NOTIFY works, and the Samsung TV found it). Look at Windows' SSDP service sharing port 1900 when the PC is in front of a real TV.
- **Automatic switching to another method** moved to Part 3 (see the top of this file).
