# Casting: review pass (2026-12-06)

This reviews the casting work (commits 0a09764e8..HEAD, about 6,300 lines across engine, UI and apps), after parts 0–9.

## Fixed
- **Tokens expired for good.** The engine kept each TV's gateway token forever, but the gateway drops tokens after 6 h without use. A cast the next day got 404 until a restart. The same applied to the browser page and the media server.
  - Fix: `Gateway.Renew` keeps a live token and replaces an expired one. The cache, the browser page and the media server all go through it.
- **A TV's own seek in a converted copy jumped to the wrong spot.** The copy's timeline starts at `?t=`, and a DLNA `TimeSeekRange` is on that timeline.
  - Fix: ffmpeg now starts at `t + npt`.
- **A Google Cast session could freeze.** A second answer to the same request blocked the reader for good: no heartbeat replies, so the receiver dropped the session.
  - Fix: a second answer is dropped instead. The fake receiver now answers LOAD three times, as real ones do.
- **The ladder was tracked by position.** The list grows when the H.264 check finishes after start, so a seek or retry could switch format.
  - Fix: it is tracked by format name. Covered by a test.
- **Phone as the hotspot.** The gateway took the address of the route to the internet, which on a phone sharing mobile data is the carrier's. The TV couldn't reach it.
  - Fix: a non-private route address falls back to the device's private interface address, listed with anet (Android 11+ blocks `net.Interfaces`).
  - The listener also moves when the network changes instead of staying on the first address.
  - **Unverified:** whether DLNA, Cast and mDNS discovery work over the hotspot. That needs the S25.
- **"Try another way" outside DLNA.** It answered "nothing is casting" for Google Cast, LG and the browser page.
  - Fix: it shows only when the TV's status carries a format, which only DLNA's does.
- **A stream without a cast URL.** The sheet listed TVs that did nothing when tapped.
  - Fix: it now shows a message and the mirroring rows only.
- **Engine error text in the UI.** The sheet showed the engine's English errors.
  - Fix: errors are typed by code (`CastError`) and mapped to i18n keys.
- **Smaller fixes:**
  - The LG match needs a whole word, so "Olga's room" no longer matches.
  - The media server reads the whole SOAP body.

## Architecture: where it differs from the plan
The plan (`playful-yawning-kettle`, root `CLAUDE.md`) said the engine owns casting state, with one provider interface. What was built works, but three things differ. I recommend fixing them after the real-TV tests, because the tests will show which methods matter.

1. **The TV's position doesn't reach the engine's play session.**
   - Today: the UI polls `/casting/<id>/player/status` every 2 s and moves the paused local player. The app then reports the player's facts to `PUT /play/{id}/player`.
   - So the engine learns its own facts back through the UI and mpv.
   - The rule "whoever owns the facts decides" puts this in the engine. Its cast session should feed the TV's status into the play session as player facts, and publish `cast` (devices, session, format) in `/state`.
   - With that, `useCastPosition` disappears, and resume, watched and Next work the same while casting.
2. **One provider interface instead of per-method branches.**
   - Today DLNA, Google Cast, LG and the browser page each have their own handler in `internal/api`. Each has its own status shape, and Google Cast maps its states onto UPnP strings. The format ladder exists only for DLNA.
   - Proposal: a `cast.Provider` (load, play, pause, seek, stop, status) and one `cast.Session` that owns the ladder and "Try another way" for every method. Google Cast's ladder would be HLS remux, then H.264.
3. **Small touch points in upstream files.**
   - `internal/api/casting.go` is upstream's file, and it grew by 605 lines.
   - Moving the DLNA control into `internal/cast` as the first provider would leave `casting.go` with core's `/casting` routes only. That keeps upstream merges easy.

All three are one refactor: the engine's `internal/cast` becomes the casting system, with `api` only routing. It needs its own plan.
