# 54. 30 minutes of 4K HDR on the S25: heat, battery, stalls, frame pacing

2026-12-09. The first real 4K HDR playback measured on the phone: until 025545b8e (`window.qt` in the Android shim) every HEVC / E-AC-3 / embedded-subtitle file reached mpv as a 1080p SDR copy made by ffmpeg (finding 50's casting notes, s25-tests.md).

## Setup
- Galaxy S25, on battery (wireless adb, USB unplugged), screen on at the owner's brightness, muted.
- The healthy 4K HDR10 HEVC + E-AC-3 file (21.8 GB, `research/data/phone-speed/torrents.txt`), from a fresh state: the stream and the whole-file download (playing keeps it) ran together until the file completed at about 14 min; playback then read from disk.
- `research/lab/android/soak.mjs`: every 30 s, battery (`dumpsys battery`: level, charge counter, temperature, current), thermal status, the app's CPU, the video layer's frame pacing (SurfaceFlinger timestats: frames, drops, present-to-present gaps over 1.5 frame periods), stalls and position from the app's mpv signals, and the engine's rate. Data: `research/data/phone-soak/` (local).
- **Battery caveat:** an earlier test had left `dumpsys battery` overridden (frozen at 26%); reset at 12.7 min, so the battery and temperature columns are real only from there. Thermal status, frames and stalls were real throughout.

## Results
| | Result |
|---|---|
| First frame | 13.8 s from a fresh torrent (metadata, peers and the first pieces included) |
| Stalls | 1, at the start (0.3 s); none in 30 min after it |
| Download | 21.8 GB in about 14 min alongside playback (about 26 MB/s) |
| Thermal status | 2 (moderate) throughout, never higher |
| Battery temperature | 43.4 °C at most while downloading; 41.7-41.9 °C playing from disk |
| Drain | about 960 mA while downloading; playing from disk 193 mAh in 15.5 min (about 750 mAh/h), level 39 → 34%: about 5 h of playback from full |
| App CPU | 165-190% while downloading (the engine's threads), 120-135% playing from disk |
| Frames | 42,862 frames, 286 dropped (0.67%) and 335 late (gap over 1.5 periods): in bursts about every 38 s (diagnosis below), the same with the download running, paused or finished |

## What it means
- Heat, battery and stalls pass: a 2-hour film costs about 40% of the battery, and the phone stays at moderate thermal status.
- **Frame pacing does not pass** (target under 0.1%). The drops don't follow load: the same with the download paused, running or done. The diagnosis below says why.

## Frame pacing: the diagnosis
Tools: a debug-only switch (`am start ... --ez mpv-diag true`, optionally `--es mpv-opts "name=value;..."`) logs mpv's frame counters every 2 s (tag PlayerDiag); 100 s Perfetto traces (gfx, view, video, sched atrace; SurfaceFlinger frame timeline) analysed with `research/lab/android/framepacing.py`. In the trace, SurfaceFlinger names each frame of the video layer `setBuffer <layer> - N` on arrival and `latchBuffer <layer> - N` when shown: a frame set but never latched was discarded.

| | Discarded / 100 s | Wrong time on screen | Frame phase against the refresh |
|---|---|---|---|
| Turbo, 24 Hz panel (the phone's own choice) | 39, in 3 bursts 38.6-39.2 s apart (each 9-13 frames over 1-2 s) | 42 frames held 83 ms | drifts +1.08 ms/s |
| Turbo, panel forced to 120 Hz | 0 | 142 frames 8 ms early or late, in bursts every 7 s | drifts +1.2 ms/s |
| Turbo, mpv `video-sync=display-resample` + `display-fps-override` | 627; mpv: 2,964 mistimed, A/V sync 9 s off | (unusable) | none: frames irregular (sd 19.9 ms) |
| Samsung's video player, same file and panel | 0 | 3 single repeats, one per ~38 s | locked at 33.5 ms, no drift |

- **mpv is not dropping anything:** frame-drop, decoder-drop and delayed-frame counts stay 0, A/V sync within 0.01 ms. It runs `video-sync=audio` and doesn't know the display (`display-fps` unavailable with `vo=mediacodec_embed`).
- **The frames reach the display evenly but on mpv's own clock:** queueBuffer every 41.708 ms (sd 0.78) for 23.976 fps content, while the panel runs at 24.0021 Hz (41.663 ms). The frames' position within the refresh drifts by about 1.1 ms per second and crosses SurfaceFlinger's latch deadline every 1 / (24.0021 - 23.976) = 38.4 s (measured 38.6-39.2 s).
- **At each crossing the release jitter (sd 0.78 ms) flips frames back and forth over the deadline:** two frames arrive for one refresh (the older is discarded) and the next refresh repeats, many times over 1-2 s, instead of the single repeat the frame-rate mismatch makes unavoidable.
- **A vsync-aware player shows what it should look like:** Samsung's player (MediaCodec with presentation timestamps, which Android schedules onto vsync) keeps the frames at a fixed phase and turns each crossing into one repeated frame. 120 Hz only makes the bursts finer (8 ms errors every 7 s); mpv's display-sync modes can't work on this output because it gives mpv no vsync feedback.
- **Root cause:** with `vo=mediacodec_embed`, mpv hands each decoded frame to the display immediately at the time its audio clock says (no presentation timestamp and no vsync alignment), so frame release drifts against the panel and jitters across SurfaceFlinger's deadline.
