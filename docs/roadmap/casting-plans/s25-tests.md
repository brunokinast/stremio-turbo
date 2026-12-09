# Casting: tests on the Galaxy S25, with the PC as the TV (2026-12-06)

- **Setup:**
  - S25 (SM-S931B, Android 17): debug build, wireless adb, Wi-Fi 5 GHz.
  - PC on Ethernet (100 Mbps link), same LAN.
  - Stand-ins for the TV:
    - headless Edge for the TV's browser;
    - Macast v0.7 (mpv) for a DLNA TV;
    - a UPnP browse script for a TV's media app.
- **Sources:**
  - Sintel (public torrent, 1080p H.264 MP4) for the flows.
  - A 62 s cut of a 4K HEVC 10-bit Dolby Vision 8.1 file (16 Mbps) for speed.
- **No real TV.** Google Cast and LG have no stand-in, so they weren't tested.

## Results
| Step | Result |
|---|---|
| Engine on the S25 | `h264=h264_mediacodec` passes its test encode; LAN address right; work folder in `no_backup/tmp` |
| 4K HDR → 1080p H.264 (`ts-h264`) | hable chain: 82 s for 62 s (**0.76x, would stutter**). Fast single pass: 31 s (**2.0x**); decoding alone takes 30 s |
| `ts-remux` / `mpeg2-ps` | 1 s / 37 s (1.66x) for 62 s |
| HLS from the torrent | 10 of 10 segments: first 0.4 s, after a seek 0.8–3.6 s |
| Gateway throughput, phone → PC | 10 MB/s (80 Mbps): the PC's 100 Mbps Ethernet is the limit, not the phone |
| TV's browser (Edge) | plays the MP4 directly; resume at 1:00; pause, seek, subtitles, status to the phone, stop |
| DLNA (Macast) | discovery; resume at 2:00; pause and seek; "Try another way" through all 4 formats, keeping the position; clean `ladder_end` |
| Media server | the phone answers M-SEARCH; Browse lists the original (`video/mp4`) and two copies, and all three play |
| Background | app in the background for 60 s with a DLNA cast: not frozen, the TV kept playing |
| Hotspot, phone also on Wi-Fi (2026-12-07) | the engine keeps the Wi-Fi address; a device on the hotspot still reaches it (the phone accepts its own addresses on any interface) |
| Hotspot only: Wi-Fi off, mobile data (2026-12-07) | the engine picks the hotspot address over the carrier's (100.64/10); the listener moved; the TV's browser (Edge on the PC, joined to the hotspot): resume at 1:00, seek, pause, subtitles, stop |
| Media server over the hotspot (2026-12-07) | after the fix below: found by M-SEARCH from the hotspot side; description and a 1 MB range at 7.9 MB/s |
| Real 4K remux, TV page (HLS) (2026-12-08) | HEVC Main 10 + DV 7, ~70 Mbps MKV. Before: **0.27x** real time. After the fixes below: conversion 1.35-1.8x where the data is on the phone; 7 min in headless Edge from 10:00 at 1080p, two ~3 s pauses. Thermal status reached 3 with the whole-file download running alongside |
| Real 4K remux, a fresh part while the whole file downloads (2026-12-09) | Stream's read-ahead 2 s → 10 s (findings/52): the stream gets 13-18 MB/s of 21-24 (was 6.6-9.9 of 17-24). TV page from 1:20:00 in headless Edge: 407 s of video in 415 s, no stall after the start, thermal status ≤ 2 |
| Background downloads (2026-12-09, findings/53) | 21.8 GB 4K file: 20-41 MB/s at Home, locked, in light Doze and swiped from recents; after the process is killed the job brings it back in 2 s (the old build stopped). Metered Wi-Fi: "Waiting for Wi-Fi", back in 5 s on unmetered. Pause and Cancel from the notification; offline 4K play |
| Smart View to the PC's Wireless Display (2026-12-09, a4-smart-view.md) | The mirror is display 7, 1920×1080, `FLAG_PRESENTATION`. mpv plays full screen on it (4K HDR10 HEVC + E-AC-3; 4K DV 7 remux with embedded English subtitles drawn on the TV); the phone is the remote (mute, ±10 s, pause, seek bar); ending the mirror brings the video back to the phone at the same position. The cast sheet lists the PC as "screen mirroring" (Wi-Fi Direct); Mirror screen opens Smart View's picker |
| Real 4K remux, DLNA `ts-h264` (2026-12-08) | hardware decoding: 132 s of video in 60 s (**2.2x**), BT.709 tags; hardware vs software frame PSNR 44.7 dB |

## Bugs found and fixed
- **DLNA discovery never worked on Android.** goupnp starts its search with `net.Interfaces`, which Android 11+ blocks. `cast.DiscoverRoots` searches from the addresses anet lists.
- **Android froze the app when the screen locked or the user left it** (`isFrozen=true`), which stops any cast.
  - The state document has `keepAlive`: "cast" means a TV fetched within 2 min, or within 1 h while a cast is loaded; the other reason is "downloads".
  - The app runs a foreground service (mediaPlayback/dataSync, "Casting to a TV") while it isn't empty.
- **HDR to SDR was too slow on the phone.** It's now `RIVULET_TRANSCODE_TONEMAP=fast`: one zscale pass with white at 100 nits, scaled in zscale. The owner chose it over hable at 720p.
- **The DLNA resume seek was ignored.** It was sent before the TV played. It now waits until the position moves, then checks the TV got there and retries once.
- **A torrent URL has no extension.** The gateway now probes the file once (`MediaInfo`):
  - an MP4 was announced as MKV to the ladder, the media server and the TV;
  - the TV page always took HLS, which made the phone transcode files any browser plays as they are.
- **The TV page:**
  - it falls back to the file when HLS loads nothing for 20 s (desktop Edge says "maybe" to HLS, then stalls);
  - stop now reaches it (the media sequence wasn't bumped).

- **A real 4K remux played at 0.27x on the TV page** (found 2026-12-08). Three causes, all fixed:
  - HLS converted at full 4K: `RIVULET_TRANSCODE_MAX_HEIGHT=1080` now, like the DLNA copies;
  - each 4 s segment decoded 10 s first: `RIVULET_HLS_SEEK_PREROLL=0` (MKV/MP4 seek exactly; the full margin stays as the retry);
  - HEVC was decoded in software: casting conversions now decode HEVC and H.264 with MediaCodec (`hevc_mediacodec -ndk_codec 1`, no Java needed), 0.87x → 1.85x on the same chain. A failed hardware decode is retried in software; three failures turn it off until the app restarts (one SIGABRT happened once and never again).
  - `RIVULET_HLS_TRANSCODE_AHEAD=2` converts the next segments while the TV plays.
- **The media server was deaf on the hotspot** (found 2026-12-07). It picked its interface with `net.Interfaces`, which Android blocks, so it joined the SSDP group on the default route, which is mobile data when the phone shares it. It now joins on every LAN interface (by index, through x/net) and sends NOTIFY from each address.

- **The phone transcoded every HEVC, E-AC-3 or embedded-subtitle file** (found 2026-12-09). stremio-video sends a file to the server's HLS transcoder (H.264 1080p, tone-mapped) when the WebView's `<video>` can't play it, unless `window.qt` exists. The Windows app defines it; the Android app didn't, so mpv got a 1080p SDR copy made by ffmpeg instead of the 4K HDR original. The Android shim now defines it too (apps/contract/bridge.md); the same file now opens as 3840×2160 HEVC with E-AC-3 and no ffmpeg runs.
- **Mirror screen opened a "Google Cast" page that finds no Miracast TV** (One UI's `ACTION_CAST_SETTINGS`). It now opens Samsung's Smart View picker (`smartmirroring/.CastingDialog`) first.
- **The cast sheet said "No cast devices found" above a listed mirroring screen.** The line is hidden while mirroring-only screens are listed.

## Not verified
- **Subtitles over DLNA.** Macast ignores sidecar subtitles. Real TVs use Samsung's `CaptionInfo.sec` header or an SRT resource.
- **Transcode-ahead depth:** kept at 2. With the larger stream window (findings/52) the 2-segment run had no stalls, so deeper wasn't compared.
- **Smart View on a network that isolates devices,** and on a real TV (the PC's receiver is SDR, 1080p). Windows' receiver also needed a restart before it accepted a second connection.
- **Over the hotspot:** DLNA discovery of a renderer (no renderer on the PC side) and the mobile data a fresh torrent uses (Sintel was already cached).
- **Google Cast, LG, and real TV firmware.**

## PC notes for later DLNA tests
- **Windows' SSDP Discovery service** (`SSDPSRV`) binds `<lan ip>:1900` and takes M-SEARCH before any other renderer on the PC. Stop it while testing with a PC renderer.
- **Kodi** worked before because it uses its own discovery.
