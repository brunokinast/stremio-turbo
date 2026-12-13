# 50. Casting: every method, measured where it could be

2026-12-06. Built in one overnight run (`docs/roadmap/casting-plans/part-1..7.md` hold each part's plan and Done section). The reports behind the choices: `research/reports/TV casting options for Turbo.md` and `research/reports/TV casting coverage at any quality.md`. No real TV was available. Kodi 21 stood in for a DLNA TV and a DLNA media-server client; headless Edge stood in for a TV browser. Google Cast and LG SSAP were tested against fakes written from the protocols.

## Architecture
- **One LAN gateway** (`engine/internal/cast/gateway.go`):
  - A media-only listener on the Wi-Fi address (port 11471), so the API stays on 127.0.0.1.
  - Paths carry a random per-device token. Only GET/HEAD reach a torrent's file, `/hlsv2`, subtitles and the format variants. It closes 6 h after the last use.
  - The browser page and the media server use it too (their own tokens).
- **Every target is a `/casting` device.** The plan was for core and the upstream cast UI to drive them unchanged. Core never could: stremio-core 0.67.2 casts only to `chromecast`/`tv` types, so every cast failed in the UI (finding 57). Since the casting cleanup (2026-12-13) the engine owns the session and publishes it as the state's `cast`, and `ui/src/cast/` sends commands to `/casting/{id}/player` itself; the routes below stay as they were:
  - `dlna`; `googlecast` (our own CASTV2 sender, Default Media Receiver);
  - `browser` (the TV's browser page);
  - `lg` (an LG TV via SSAP → its browser).
  - Status uses DLNA's state names for all of them; the UI's `useCastPosition` keeps the resume point at the TV's position.
- **Format ladder** (DLNA): original → `ts-remux` (video copied, AC-3) → `ts-h264` (1080p) → `mpeg2-ps`. Chosen from the TV's Sink list, stepped down on refusal or by "Try another way". It needs ffmpeg, which only the Windows app has.

## Measurements (this PC, Kodi as the TV, Sintel from the swarm)
| What | Result |
|---|---|
| DLNA discovery (SSDP) | 2 s |
| DLNA load → playing at the resume point | ~4 s |
| Seek while paused (play → seek → pause) | 4/4 landed |
| Subtitles (SRT sidecar) on Kodi-as-renderer | shown as "External" |
| HLS through the gateway: first picture / seek | ~8 s / <3 s |
| "Can't find your TV?" probe, nothing answering | 3 s |
| TV-browser page (Edge): opened → playing at resume point | 3 s, subtitles shown |
| Seek → pause → play to the page | all applied, in order |
| Ladder: ts-remux / ts-h264 first frame | immediate / ~10 s |
| Media server: Kodi's UPnP browser lists "Stremio Turbo" | 3 s after turning it on |

## Bugs found by measuring
- Windows' own SSDP service holds UDP 1900, so a unicast SSDP probe can't reach a TV on the same PC. Fix: also try the known description URLs (`:9197/dmr`, `:52323/dmr.xml`, …).
- Kodi refuses Seek while paused (501), and a Pause sent mid-seek toggles the wrong way. Fix: wait for PLAYING, then seek, settle 300 ms, then pause.
- A subtitle change right after a load went to the previous item's position. Fix: use the load's own start for 10 s.
- The browser page's single "last command" lost a seek sent just before a pause. Fix: a short command queue.
- Desktop Edge says "maybe" to HLS and fails; the start position was lost on the fallback. Fix: applied on whichever source loads.
- A converted copy starts its stream at the resume point, so the TV counts from 0. Fix: the status adds the offset.

## Not verified (needs real hardware)
- Google Cast on a real device (Default Media Receiver, HLS fallback, WebVTT).
- Samsung/LG/Sony DLNA quirks and their Sink lists.
- Real TV browsers (native HLS expected).
- LG SSAP pairing; Roku Media Player against the media server; Wi-Fi Direct sink discovery on the S25.
- The mirror buttons on the S25 (the system picker opened on the emulator; Win+K opened on Windows).

## Gaps
- **Android ffmpeg (fixed, docs/roadmap/casting-plans/part-9.md):** the APK ships an LGPL ffmpeg 9.1 (no x264), so H.264 goes through the phone's MediaCodec encoder. On the emulator, 8 s of 4K HEVC 10-bit HDR became the TS remux in 0.4 s, the 1080p H.264 copy in 6.2 s and MPEG-2 in 4.2 s; HLS segments (4 s) took 1.2–2 s, seeking included. The S25 has hardware codecs, so it should be faster; unmeasured.
- **HDR tone mapping (fixed, part 9 follow-up):** `ts-h264`, `mpeg2-ps` and the HLS transcodes tone-map PQ/HLG sources to BT.709 (zscale+tonemap, hable). On the emulator, tone mapping took a 4K HEVC 10-bit to 1080p H.264 copy from about 15 s to 18.8 s for 8 s of video. The phone decodes 4K HEVC 10-bit in software; whether the S25 keeps up with real time is unmeasured.
- **Measured on the S25 (docs/roadmap/casting-plans/s25-tests.md):**
  - **HDR:** hable's float chain made 4K HDR → 1080p H.264 at 0.76x real time. One zscale pass (`fast`, now the default) does 2.0x, bounded by software HEVC decoding (30 s for 62 s at 16 Mbps).
  - **DLNA on Android** needs its own SSDP search: goupnp's uses `net.Interfaces`, which Android 11+ blocks.
  - **Android freezes a backgrounded app within seconds,** so casting needs a foreground service (state `keepAlive`).
  - **TVs ignore a seek sent before playback starts** (Macast; Samsung by reputation).
  - **A real 4K remux (HEVC 10-bit, ~70 Mbps)** converted at 0.27x real time for the TV page. Capping HLS at 1080p, dropping the 10 s pre-roll for indexed containers and decoding with MediaCodec (`-ndk_codec 1`) brought it to 1.35-1.8x where the data is on the phone; the DLNA H.264 copy runs at 2.2x. What remains is the torrent: a fresh part of the file streams below the bitrate while the whole-file download runs.
- **Android's cacheDir is not a work folder:** at 93% storage use, Android empties app caches every minute, which deleted files ffmpeg was writing. The engine's TMPDIR is now `noBackupFilesDir/tmp`, emptied at each app start.
- Kodi's UPnP client ignored the media server's SRT sidecar.
