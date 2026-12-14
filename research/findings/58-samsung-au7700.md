# 58: A real Samsung TV (AU7700, Tizen 6, 2021), measured

Every cast check before this one ran against stand-ins written for the purpose (finding 57's `faketv.mjs`, Kodi, Macast). Their list of what the TV plays was invented, so the tests confirmed guesses. On 2026-12-13 a Claude session on a Mac at the same Airbnb drove the owner's AU7700 directly (UPnP, GENA, its 8001/8002 APIs, the S25 over adb); the owner confirmed on screen what the TV showed. These are the facts the round-2 casting work is built on (`docs/roadmap/casting-cleanup/part-6.md`).

## Identity
- The DMR is at `http://<tv>:9197/dmr`.
- `sec:ProductCap` in the description names `ScreenMirroringP2PMAC=b2:99:d7:34:48:de`. The same address shows up three ways:
  - the phone's Wi-Fi Direct peer;
  - the saved group `DIRECT-FASamsung AU7700 55 TV`;
  - the Smart View display's id, `wifi:b2:99:d7:34:48:de`.
- `:8001/api/v2/` gives `wifiMac B0:99:D7:34:48:DE`, which is the same adapter with the locally administered bit clear.
- One TV is matched across DLNA, the Wi-Fi Direct scan and the second screen by that address.

## What it plays (its own player, over DLNA)
- **Sink list:** 292 entries. MKV appears only as `video/x-mkv`; there's no `video/x-matroska` and no HLS. The only subtitle type is `smi/caption`.
- **Containers and video:**
  - MKV plays, whether it's announced `video/x-matroska`, `video/x-mkv` or mismatched;
  - HEVC 10-bit MKV plays, and seeks;
  - TS remux plays as `video/mpeg` or `vnd.dlna.mpeg-tts`, chunked, `OP=10;CI=1`, including HEVC 10-bit, AC-3 5.1 and a start mid-file.
- **HDR:**
  - HDR10 (PQ, mastering metadata) switches the TV to HDR;
  - HLG plays without HDR;
  - Dolby Vision wasn't tested; the model has none.
- **Audio:**
  - AAC, AC-3 5.1 and E-AC-3 5.1 play;
  - with two AAC tracks, the default plays and the TV's Options → Audio language switches between them;
  - **DTS and TrueHD play the picture without sound** ("Audio data not supported") while the transport reports PLAYING/OK. The app can't see this over UPnP: it has to decide before casting.
- **Subtitles:**
  - embedded SRT shows by itself;
  - a sidecar SRT shows when it's named by `sec:CaptionInfoEx` in the DIDL or by the `CaptionInfo.sec` response header (the TV asks with `getCaptionInfo.sec: 1`); a plain `<res text/srt>` alone is ignored;
  - UTF-8 is fine, Portuguese accents included, and SMI works too;
  - the TV fetches the whole file once with User-Agent `DLNA-Host`;
  - `RenderingControl X_GetCaptionState` says whether it took one;
  - embedded PGS isn't shown, and the TV offers no subtitle option for it.

## How it fetches
In order:
1. HEAD with `getcontentFeatures.dlna.org: 1` and `getCaptionInfo.sec: 1`;
2. a probe GET (it reads part, then closes);
3. HEAD with `Connection: close`;
4. HEAD with `TimeSeekRange.dlna.org: npt=0-`;
5. the streaming GET (`transferMode.dlna.org: Streaming`, `getMediaInfo.sec: 1`).

It sends no Range and no User-Agent. The engine's `nosniff` and CSP headers are fine.

**Why trip-5 failed** ("An unexpected error occurred"):
- the ladder wanted the exact name `video/x-matroska`, so it sent a converted copy;
- the converted copy answered TimeSeekRange with `npt=0.000-` (no end, no total), so the TV stopped with ERROR_OCCURRED. The full form `npt=a-b/total` works.

Both were fixed in trip-6, and the original now plays.

## Control and events
- **GetCurrentTransportActions:** "Play,Seek,X_DLNA_SeekByte,X_DLNA_SeekTime" when stopped, plus Pause and Stop while playing.
- **Pause** reports TRANSITIONING then PLAYING, never PAUSED_PLAYBACK. Still to check whether it really pauses.
- **Volume:** RenderingControl Get/SetVolume and Get/SetMute work.
- **SetNextAVTransportURI** is accepted, and LastChange reports it 20 ms later. Gapless play wasn't tested.
- **Samsung extras:**
  - AVTransport: `X_GetStoppedReason` (after an error: `STOPPED_ERROR` / `ERR_NOT_SUPPORTED_FORMAT`), `X_PrefetchURI`, `X_PlayerAppHint`;
  - RenderingControl: `X_ControlCaption`, `X_GetCaptionState`.
- **GENA:**
  - SUBSCRIBE to `/upnp/event/AVTransport1` gives a SID with `Second-300`, and the first NOTIFY arrives 0.5 s later.
  - Change latency:
    - SetAVTransportURI 30–70 ms;
    - PLAYING 2.4 s after Play (MKV);
    - Seek 40 ms (TRANSITIONING), then 230 ms (PLAYING);
    - Stop 300 ms;
    - a failed load's ERROR_OCCURRED 3.0 s after Play.
  - Each change comes as a burst of 10–20 NOTIFYs, most of them empty repeats.

## Smart View (the app's second screen)
- **The display:** "Samsung AU7700 55 TV", WIFI, 2560x1440 at 60 Hz, `FLAG_PRESENTATION`, `hdrCapabilities` null (no HDR). It connects about 8 s after a tap in Samsung's picker.
- **Back from the player (trip-6):**
  - the Presentation was dismissed with the player, so the TV went back to mirroring the phone;
  - reopening from Downloads put the video back.
  - Fixed in trip-8 by the parked player.
- **Resume:** reopening into the second screen resumed correctly on trip-7 (15:11 → 15:18).

## The TV's own APIs
- **Pairing works over `wss://:8002` only.**
  - The TV reports `TokenAuthSupport=true`, so `ws://:8001` answers `ms.channel.unauthorized` at once.
  - On `wss://:8002`, the TV shows Allow; once pressed, the upgrade completes and `ms.channel.connect` carries a token. Reconnecting with `&token=` needs no prompt.
- **Power:**
  - `KEY_POWER` turns the TV to standby;
  - Wake-on-LAN to the `wifiMac` wakes it in 1.3 s;
  - the REST API stays up in standby.
- **The browser:**
  - `POST :8001/api/v2/applications/org.tizen.browser` opens it, but ignores every URL form tried;
  - `ed.apps.launch` gets no reply.
  - So the TV's browser method stays "type this address".

## Phone layout (trip-6 → trip-7)
- **The controller was locked in landscape:** the player asked for fullscreen while casting, and with auto-rotate off it stayed landscape too. In 832x384, rows shrank: the heading was cut in half, and Subtitles/Stop were tappable in a 17 px strip.
- **trip-7:**
  - fullscreen only while the phone shows the picture;
  - rows that don't shrink;
  - poster beside the controls in landscape;
  - all buttons hit-test clean in both orientations.
