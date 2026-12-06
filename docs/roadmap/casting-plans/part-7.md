# Part 7: format ladder (method 9) and the DLNA media server (method 8)

## What it builds
1. **Progressive variants on the gateway:** `/c/<token>/tx/<variant>/<media path>?t=<secs>`. ffmpeg reads the engine's own URL for the file and streams to the TV:
   - `ts-remux`: video copied, audio to AC-3, MPEG-TS. Fixes MKV/DTS/TrueHD on TVs that take TS but not MKV; keeps 4K HDR.
   - `ts-h264`: H.264 ≤1080p 8-bit + AC-3, MPEG-TS. For TVs without HEVC.
   - `mpeg2-ps`: MPEG-2 PS, the last rung (old TVs).
   - The `<media path>` passes the same Allowed check as direct media. No ffmpeg → no variants.
   - A time seek on a variant reloads the TV at the new `t` (ffmpeg restarts there).
2. **The DLNA ladder:**
   - Before a load, read the TV's `GetProtocolInfo` Sink list (ConnectionManager; cached per device).
   - Pick the first rung the Sink list takes: original (its MIME is listed) → ts-remux → ts-h264 → mpeg2-ps. An empty or failed Sink list means "try the original".
   - If `SetAVTransportURI` is refused (SOAP fault), step down a rung automatically.
   - `POST /cast/retry?device=<id>` ("Try another way") moves the current cast one rung down at the TV's position.
   - Each automatic step down shows a notice (memory: inform on automatic decisions). The load response carries `format`; the UI shows it.
3. **Media server ("Open in the TV's media app"):**
   - `POST /cast/mediaserver {source, title, subtitles?}` publishes the item. `DELETE` stops it; it also stops after 30 min unused.
   - The engine announces a MediaServer "Stremio Turbo" over SSDP (NOTIFY alive every 30 s while on, answering M-SEARCH, byebye on stop). It serves the device description, ContentDirectory `Browse` (root → the title, plus a "compatible" H.264 TS copy) and ConnectionManager `GetProtocolInfo` from the gateway.
   - UI: the "TV's media app" button calls it and shows how to open it on the TV (Roku Media Player, the TV's Source/Media menu).

## Files
- `engine/internal/cast/transcode.go` (variants, ffmpeg runner)
- `engine/internal/cast/mediaserver.go` (SSDP, description, SOAP)
- `gateway.go` (routes `tx/` and `ms/`)
- `api/casting.go` (ladder in `dlnaLoad`, retry), `api/casting_mediaserver.go`
- UI: the `CastSheetExtras` button, i18n

## Reuses
- The gateway's token and Allowed check, and its loopback proxy.
- The DLNA reload path (`reloadAt`).
- goupnp's ConnectionManager client.
- ffmpeg lookup via PATH (as `/hlsv2` does).

## Tests
- Unit:
  - the variant argument builder;
  - the ladder choice from Sink lists (Samsung-like, LG-like, Kodi `http-get:*:*:*`, an empty list);
  - the SOAP-fault step-down with the fake renderer;
  - Browse DIDL;
  - the SSDP M-SEARCH reply.
- Live:
  - Kodi plays `ts-remux` and `ts-h264` of Sintel;
  - Kodi's UPnP browser finds "Stremio Turbo" and plays the item.

## Risks / fallback
- **Android has no ffmpeg:** variants report unavailable and the ladder stays on the original. The LGPL NDK build can't be made on this PC (no make/WSL without UAC); proposed as a CI job later.
- **Windows' SSDP service shares UDP 1900:** use SO_REUSEADDR multicast listening (Go does this). If M-SEARCH replies fail, NOTIFY alone still announces.

## Done
- **Built:**
  - `internal/cast/transcode.go`: three variants (`ts-remux`, `ts-h264`, `mpeg2-ps`) streamed by ffmpeg at `/c/<token>/tx/<variant>/<file>`. Only a torrent's file is accepted, only with the token. `?t=` and DLNA `TimeSeekRange` set the start; ffmpeg dies with the request.
  - `api/casting_ladder.go`: the ladder comes from the TV's Sink list (fetched once per device; an unknown list means try everything). A refused `SetAVTransportURI` steps down automatically (`stepped: true` in the response).
    - A seek on a converted copy reloads it at the new time.
    - Status adds the copy's start offset and reports `format`.
    - `POST /cast/retry?device=` is "Try another way".
    - Variants are on only where ffmpeg is on PATH (Windows); Android stays on the original.
  - `internal/cast/mediaserver.go` + `api/casting_mediaserver.go`: "Stremio Turbo" as a DLNA MediaServer.
    - SSDP: NOTIFY every 30 s, M-SEARCH answers, byebye on stop or after 30 min idle.
    - Description, ContentDirectory `Browse` and ConnectionManager, on the gateway under its own token.
    - Items: the original, a "TV-friendly copy" (ts-remux) and a "compatible copy, 1080p" (ts-h264), each with SRT + Samsung `CaptionInfoEx`.
  - UI:
    - "Open in the TV's media app" (with how-to text).
    - "Try another way" while casting.
    - A toast when the TV plays a converted copy (memory: inform on automatic decisions).
- **Measured (Kodi 21 as the TV, Sintel):**
  - "Try another way" walked original → ts-remux → ts-h264 → mpeg2-ps; each played in Kodi. The next retry answered `ladder_end`.
  - ts-remux started at once. ts-h264 (1080p x264 veryfast) took about 10 s to show its first frame.
  - Seek on a variant to 400 s: status read 6:47–6:50 a few seconds later (offset applied).
  - No ffmpeg left running after stop.
  - Media server: Kodi's UPnP browser listed "Stremio Turbo" 3 s after `POST /cast/mediaserver`, with the 3 items. The original played and seeked (to 5:00); the TV-friendly copy played.
- **Unverified / gaps:**
  - Kodi's UPnP *client* didn't attach the SRT sidecar (Kodi as a renderer does). Samsung/LG read `CaptionInfoEx`; untested.
  - `ts-h264` of an HDR source is not tone-mapped (washed-out colours). The HLS transcoder's tone-map chain could be reused if it matters.
  - **Android ffmpeg:** built later in part 9. At the time: not built. This PC has no make/WSL, and installing WSL needs UAC. Proposed path: a CI job builds an LGPL arm64/x86_64 ffmpeg with the NDK (`--disable-gpl --enable-mediacodec`, no x264; use `h264_mediacodec` for the H.264 rung) and the APK ships it as `libffmpeg.so`. Until then, Android casts originals only and the ladder buttons do nothing there.
  - Real TVs' Sink lists (Samsung, LG, Sony): the parser is tested on representative strings only.
