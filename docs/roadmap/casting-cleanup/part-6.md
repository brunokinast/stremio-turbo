# Part 6: round 2, from the real TV (2026-12-13)

The owner's trip-5 report on a Samsung AU7700 had four problems:
- the TV was listed twice;
- "TV's own player" failed;
- Smart View's Back left the TV mirroring the phone;
- reopening a video under Smart View showed a black phone with subtitles.

A Claude session on a Mac at the same place then measured the TV itself (research/findings/58).

## Plan
1. **Diagnostics:**
   - every cast attempt writes its steps to a trace, `GET /cast/report`: the format list, the formats chosen and why, the DIDL, each request the TV makes, its status changes and why it stopped;
   - "Copy casting report" on a failed cast and in "Can't find your TV?".
2. **DLNA that follows the TV:**
   - the TV's own name for the type, in the DIDL and on the wire;
   - formats chosen from the source's streams, because DTS/TrueHD play silent and Dolby Vision 5 shows wrong colours;
   - a failed load is seen within seconds (ERROR_OCCURRED, `X_GetStoppedReason`) and moves to the next format by itself, named;
   - the TV's events (GENA) wake the session;
   - discovery runs only when asked;
   - the TV's Wi-Fi Direct address comes from its description.
3. **One row per TV:** the Wi-Fi Direct scan and the second screen join the TV by that address, or else by name.
4. **External display as state:** the app resends it after `app-ready`, and one app-wide store holds it.
5. **The parked player:** a player whose video plays on a TV or a second screen stays mounted, hidden, when left.
   - The mini bar shows any cast and opens the player again.
   - Another video opened while a TV plays goes to that TV.
   - CastKeeper is gone.
6. **TV controls:** the TV's volume and mute on the controller.
7. **Subtitles:** a file's own track can't reach a TV that doesn't show it (PGS), so an add-on track in the same language goes instead, named on the controller.
8. **Cleanup:** the DLNA control code moved out of upstream's `casting.go` into `casting_dlna.go`, and the session reads DLNA status typed.

## Done
- **Engine:**
  - `casting_dlna.go` (moved);
  - `casting_events.go` (GENA, through the gateway's `NOTIFY /c/<token>/ev/<id>`);
  - `casting_identity.go` (ProductCap P2P MAC → `mirrorMac`);
  - `casting_volume.go` (`/player/volume`, `/player/mute`; the session's `volume`, `muted`);
  - `casting_ladder.go`:
    - `tvFormats`: formats by source;
    - `sinkSpelling`;
    - `nextFormat`, shared by "Try another way" and the poll;
  - `casting_session.go`:
    - fail-fast;
    - `advance`;
    - typed DLNA status;
    - the trace;
    - `formatReason`, `notice`;
  - `cast/mediainfo.go`: transfer, Dolby Vision profile, `SilentOnTVs`, `NoHDR10Base`, `HLG`;
  - the media server's description uses absolute paths;
  - `GET /casting` no longer starts discovery;
  - CORS allows PUT, which the dev server's `PUT /addons` needs.
- **UI:**
  - `cast/parking.ts` and the router's parked slot (`router/Routes.tsx`);
  - `cast/screens.ts` (ScreensBridge);
  - `cast/mergeScreens.ts`;
  - the mini bar for every cast;
  - the controller's volume row, subtitle note and copy report;
  - texts for the reasons and notices;
  - the subtitles menu stacks on an upright phone;
  - Downloads badges wrap.
- **Android:** `external-display` is resent after `app-ready`. The contract text now says it's state.
- **Harness:** `castrepro` checks that the player stays parked (hidden) and that the same player comes back, and takes phone-size screenshots (`CASTREPRO_SHOTS`).

## Not done in this round
- The fake TV isn't yet rebuilt from the AU7700's recording, which would give a strict Sink list, HEAD vetting and ERROR_OCCURRED for an unlisted type. Unit tests cover fail-fast and the next format.
- Waking the TV (Wake-on-LAN) and turning it off, through the 8002 pairing, both measured to work: a later feature.
- Opening the TV's browser on our page: the TV ignores the URL, so it stays "type this address".
- SetNextAVTransportURI for gapless Next: gapless isn't measured, so `followCast` stays.
- The deeper refactor (one typed renderer interface for DLNA, Google Cast, LG and the browser, so no HTTP-shaped handlers remain): DLNA is typed now, and the other kinds still go through their handlers.
