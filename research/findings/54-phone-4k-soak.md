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
| Frames | 42,862 frames, 286 dropped (0.67%) and 335 late (gap over 1.5 periods): about one skipped frame every 6 s, at the same rate with the download running, paused or finished |

## What it means
- Heat, battery and stalls pass: a 2-hour film costs about 40% of the battery, and the phone stays at moderate thermal status.
- **Frame pacing does not pass** (target under 0.1%). The drops don't follow load (same with the download paused, running or done), so they come from how frames reach the screen: with `vo=mediacodec_embed` mpv releases each decoded buffer to the display at its own clock's time, not aligned to the display's vsync, and two buffers occasionally land in one 24 Hz refresh (SurfaceFlinger drops one) with a gap after. Candidate fixes, to measure: presenting buffers with timestamps (`releaseOutputBuffer(index, timestampNs)`, which SurfaceFlinger aligns to vsync); or a frame-rate vote on the video surface (`Surface.setFrameRate`, fixed source) so the display runs at 120 Hz and a slightly early buffer lands on its own refresh.
