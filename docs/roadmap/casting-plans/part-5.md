# Part 5: Google Cast (method 4)

## Plan (after exploring)
- **Deviation from the overnight plan.** go-chromecast pulls in cobra, viper, a protobuf runtime and an mDNS library. What Turbo needs is small:
  - find devices;
  - launch the Default Media Receiver;
  - load, play/pause/seek/stop, status.
  - **So:** our own `engine/internal/cast/googlecast`:
    - CASTV2 over TLS (port 8009), with the 7-field CastMessage protobuf hand-coded;
    - mDNS with `golang.org/x/net/dns/dnsmessage` (already a dependency), sent from an ephemeral port so devices answer by unicast (RFC 6762 §6.7) and Android needs no MulticastLock.
- **Formats:**
  - **Direct:** an `.mp4/.m4v/.webm/.mov` URL goes as is.
  - **HLS:** everything else (MKV, AVI, TS) goes through the engine's existing `/hlsv2` transcoder (H.264 + AAC in TS, a VOD playlist with relative segments, so it works through the gateway). Every Chromecast plays it.
  - **Fallback:** if a direct load fails (LOAD_FAILED, e.g. HEVC on an old Chromecast), it's retried once as HLS.
  - **Subtitles:** WebVTT from the engine's `subtitles.vtt` (CORS `*`), as a TEXT track turned on at load.
- **Integration:**
  - Cast devices join `/casting` with `type: "googlecast"`. Core treats `type` as a free string.
  - `/casting/:id/player` commands dispatch to the Cast session, with the same JSON shapes as DLNA. Status maps to `relTime` H:MM:SS and `state`: PLAYING, PAUSED_PLAYBACK, TRANSITIONING (buffering) or STOPPED (idle). So the UI's position follow and the subtitle reload work unchanged.
- **Tests:**
  - a fake CASTV2 device (TLS on loopback, a generated certificate) checks connect, launch, LOAD with time and the subtitle track, play/pause/seek/stop, status, and the HLS retry on LOAD_FAILED;
  - mDNS response parsing from a recorded packet shape;
  - format choice.
- **Unverified:** a real Chromecast or Google TV. None here, and no emulator exists.

## Done (2026-12-06)
- **Built:** `engine/internal/cast/googlecast`, with no new dependency:
  - mDNS discovery (QU bit, unicast answers; audio-only speakers skipped by TXT `ca`);
  - the CASTV2 client (TLS, a hand-coded CastMessage, heartbeat);
  - a Default Media Receiver session (launch/join, LOAD with start time and a WebVTT track, play/pause/seek/stop, status);
  - `Fake`, a receiver for tests.
  - `api/casting_googlecast.go` puts Cast devices into `/casting` (`type: "googlecast"`; mDNS runs beside SSDP, so discovery still takes 2 s). Commands use DLNA's JSON shapes.
  - Formats:
    - MP4/WebM/MOV go direct;
    - anything else goes through `/hlsv2`;
    - a refused direct load is retried as HLS;
    - subtitles come from `subtitles.vtt` through the gateway.
- **Tests:**
  - the CASTV2 round trip;
  - the session against the fake (LOAD fields, media session ids, control order);
  - LOAD_FAILED reported;
  - mDNS answer parsing;
  - API end to end against the fake: an MKV goes to HLS on the gateway, a refused MP4 falls back to HLS, status, pause, seek, a subtitle reload with a VTT track, stop.
- **Measured with Kodi** (as a stand-in for the receiver's HTTP side): the HLS URL a Chromecast would get plays through the gateway. It's a VOD playlist (14:48), the first picture comes after about 8 s of transcoding, and a seek to 6:40 plays within 3 s.
- **Unverified:** a real Chromecast or Google TV (none here). Specifically: launch on a real receiver, its acceptance of the TS HLS, CORS for the VTT, and whether HEVC MP4 direct plays on newer models.
