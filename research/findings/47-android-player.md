# 47. The Android player: mpv with `mediacodec_embed`, gpu-next as the fallback

2026-12-04, plan 22 step 2. The Android app plays video behind the UI's WebView, as the Windows app does with mpv. Question: which player gives real HDR on the phone screen, works on Android phones in general (not only the owner's Samsung S25) and plays what torrents carry?

## Background (research, 2026-12-04)
- **Android HDR is solved on the platform path:** MediaCodec decoding straight to a Surface, which is what Media3 (ExoPlayer), Netflix and Just Player do. mpv's own Android renderers (`vo=gpu`, `vo=gpu-next`) draw the picture themselves, so HDR depends on the device's Vulkan or GL support.
- **Stremio's official Android TV app (1.13.0) has the same problem** (stremio-bugs #2968). Its mpv shows no HDR, and its ExoPlayer shows HDR but plays DTS-HD MA silently. A user prototype with mpv's `vo=mediacodec_embed` got HDR10 and Dolby Vision on a TV with mpv still decoding audio.
- **`mediacodec_embed`** hands each decoded frame to the Surface untouched. mpv can't draw subtitles or filters over the video, and there is no software fallback inside it: a file the hardware decoder can't take shows nothing.
- **Dolby Vision profile 5 has no HDR10 base layer.** Without a Dolby Vision decoder, the picture is only correct after libplacebo applies the Dolby Vision RPU, and in mpv only `vo=gpu-next` does that.

## How it was measured
- **The player lab** (`apps/android/playerlab`): a SurfaceView under a transparent WebView, as the app will have. The same activity runs:
  - mpv (`io.github.makd:libmpv` 1.2.0: mpv 0.42, FFmpeg, libplacebo, Vulkan) in several setups;
  - Media3 1.11.1 with Jellyfin's FFmpeg audio decoder (`org.jellyfin.media3:media3-ffmpeg-decoder`).
  - It logs JSON lines: the first frame, the decoder, input and output colour, drops, battery current, temperature and thermal headroom.
  - Every 4 s it checks whether the hardware path can show the file; when it can't, it switches to the fallback at the same position. That is the app's own fallback rule.
- **The runner** (`research/lab/android/playerlab.mjs`) drives the matrix over adb. Every 5 s it samples the compositor for the video layer's dataspace (`BT2020_PQ` means HDR reaches the panel). It also checks a mid-run screen recording for green frames, the sign of a misread decoder buffer.
- **Paused frames for colour:** the lab can hold the first frame at a given time without the overlay. `adb screencap` of the phone is compared in CIELAB with a reference rendered on the PC by libmpv (gpu-next, software decoding, so libplacebo applies the RPU).
- **Clips, on the phone's storage** (Wi-Fi adb moves 1–2.6 MB/s, too slow to stream 4K):
  - **dv8:** DV profile 8.1, HDR10 base, 4K HEVC, 150 s.
  - **dv5:** DV profile 5, 4K HEVC, 150 s.
  - **formats:** the dv8 video with DTS, TrueHD and E-AC3 5.1 tracks and an ASS subtitle track, 60 s.
  - **hi10p:** 1080p 10-bit H.264, 30 s; no phone decodes it in hardware.
- **Devices:** the Samsung S25 (Snapdragon 8 Elite, Android 17, an HDR panel, no Dolby Vision decoder), and the Android emulator (x86_64, API 36, no HDR panel, no HEVC hardware decoder) for "Android in general".

## Results

**The S25, dv8** (unplugged; current is the whole phone's draw)

| Player | First frame | HDR layer samples | Drops | Green frames | Draw |
|---|---:|---:|---:|---:|---:|
| **mpv, `mediacodec_embed`** | **127 ms** | 18/19 | 0 | 0 | **~170 mA** |
| Media3 | 227 ms | 17/18 | 0 | 0 | ~260 mA |
| mpv, gpu-next (Vulkan, `mediacodec-copy`) | 598 ms | 17/19 | 0 | 0 | (charging) |

- All three put a `BT2020_PQ` layer on the panel. gpu-next outputs PQ/BT.2020 with `target-colorspace-hint`, so it is real HDR too on this phone.
- **The owner's visual check, same scene:** mpv-embed and Media3 looked the same, and a flame was equally bright in both.

**The S25, formats** (audio track picked per run)

| Audio | mpv-embed | Media3 + FFmpeg |
|---|---|---|
| DTS 5.1 | ✅ mpv | ✅ FFmpeg `dca` |
| TrueHD 5.1 | ✅ mpv | ✅ FFmpeg `truehd` |
| E-AC3 5.1 | ✅ mpv | ✅ Dolby hardware decoder |
| ASS subtitles | ✅ 23 `sub-text` events (text only) | — |

- With `mediacodec_embed`, mpv still decodes text subtitles and reports them as the `sub-text` property. The UI's own HTML subtitles can draw them; bitmap subtitles (PGS) can't go that way.

**The S25, dv5:** colour error against the PC reference (mean ΔE of the a\*/b\* chroma), at 60 s / 110 s

| Path | Chroma error | HDR layer | What it looks like |
|---|---:|---|---|
| mpv-embed (hardware) | 12.9 / 16.9 | no | green-yellow cast, purple instead of red |
| mpv gpu (GL, `mediacodec-copy`) | 12.6 / 16.6 | no | the same cast |
| mpv gpu (GL, software decoding) | — | no | the same cast (`vo=gpu` ignores the RPU) |
| Media3 | — | — | no video at all (no decoder for profile 5) |
| **mpv gpu-next, software decoding** | **1.5** | **yes** | correct; 4K played with 0 drops |

- **Every hardware-decoded path is wrong.** Android's decoder returns the base layer without the RPU, so even libplacebo has nothing to apply.
- **Software decoding keeps the RPU,** and gpu-next applies it. The S25 decodes 4K HEVC in software in real time: 0 drops over 60 s.
- **The owner's visual check:** after the switch the picture looked right.

**The fallback**

| Case | Device | What happened |
|---|---|---|
| dv5 on mpv-embed | S25 | detected profile 5 without a Dolby Vision decoder; gpu-next on software decoding from the same position, first frame 1.3 s later, PQ out |
| hi10p on mpv-embed | S25 | no hardware decoder; the fallback played 1080p in software with 0 drops |
| dv8 on mpv-embed | emulator | no HEVC hardware decoder; the fallback took over at 8 s with no crash |
| dv8 on Media3 | emulator | "Decoder failed", with no fallback of its own |

- The emulator's drops under software 4K (300+ per 30 s) reflect its slow CPU emulation, not phones.

**Battery and heat, unplugged** (a local clip on a loop, the screen on, Wi-Fi adb connected; the battery is 4,000 mAh)

| Run | Length | Avg draw | ≈ Battery per hour | Battery temperature | Thermal headroom (max) | Drops |
|---|---:|---:|---:|---|---:|---:|
| **mpv-embed, dv8** | 20 min | **188 mA** | **~5%** | 33.7 → 30.5 °C (cooled) | 0.72 | 0 |
| gpu-next, software decoding, dv5 | 10 min | 1,063 mA | ~27% | 29.2 → 40.0 °C (still rising) | 0.90 | 0 |

- **mpv-embed costs almost nothing beyond the screen:** the phone cooled down while playing 4K HDR.
- **Software decoding of 4K costs about 6× the battery** and heats the phone by 11 °C in 10 minutes. Android reported thermal status 1 ("light"), and headroom 0.90 means throttling was close. Over a whole episode it would likely throttle.
- These runs read a local file. Streaming adds the engine and Wi-Fi.

## Decision
- **Main player: mpv with `vo=mediacodec_embed`, `hwdec=mediacodec`.**
  - It gives real HDR through the platform path, the same way Media3 does, on any phone with an HDR panel and a hardware decoder for the file.
  - It had the fastest first frame and the lowest draw.
  - mpv keeps audio (DTS, TrueHD), containers and tracks, so the bridge stays mpv's vocabulary and the app behaves like the Windows one.
- **Fallback: mpv with `vo=gpu-next` (Vulkan), `hwdec=no`, from the same position.** It's used when the hardware can't decode the file, or for DV profile 5 on a phone without a Dolby Vision decoder (`MediaCodecList` has no `video/dolby-vision`).
- **Media3 is not used.** It matched mpv-embed on HDR, but it adds no format mpv lacks, fails outright where the hardware can't decode, and would be a second player vocabulary in the bridge.

## What this means for the app (roadmap steps 3 and 4)
- **Check before the first frame.** Probe the file's tracks before choosing the video output, so profile 5 or an unsupported codec goes straight to gpu-next. The lab's 4-second check showed green frames first.
- **Size the SurfaceView to the video's aspect ratio.** `mediacodec_embed` fills the whole surface, and on the S25 it stretched 16:9 to 19.5:9 until the lab resized the view.
- **Subtitles:** with `mediacodec_embed` mpv can't draw them (it never touches the frame), but it still decodes them.
  - For the trip, embedded **text** subtitles (SRT, what WEB-DLs carry) get on screen from mpv's text (`sub-text`); add-on subtitles are drawn by the UI as before.
  - **Styled ASS and PGS wait until after the trip** (roadmap item 10). mpv exposes everything libass needs for faithful ASS, verified on the formats clip: `sub-ass-extradata` (the style header) and `sub-text/ass-full` (each full event). PGS images aren't exported by upstream mpv.
- **Capabilities in INIT:** `dolbyVisionProfile5` (false on the S25), so the race and the UI's ranking prefer profile 8 or HDR10 releases.
- **Software decoding is the safety net, not the plan:** about 27% battery an hour, heat close to throttling, and weaker phones may not keep up.
- **Tell the user when the fallback is used,** with a visible notice ("Dolby Vision 5: software decoding, uses more battery"), as with the app's other automatic choices.
- **The engine on Android:**
  - `librivulet-engine.so` (cgo with the NDK clang for bionic's DNS) started in-process and answered `/settings` 0.27 s after start, then stopped cleanly.
  - **UPnP can't list network interfaces,** because Android blocks netlink, so there is no port mapping on the phone.

- **Licence:** the libmpv build is GPL-3 (FFmpeg with GPL parts), so a distributed APK is GPL-3. That's fine for personal installs; it matters before publishing the Android app.

## Checked against others' work (2026-12-04)
- **Fushi**, the other app that fixed profile 5 on Android, also forces software decoding, because `hevc_mediacodec` never attaches the RPU.
- **Yonto Player** decodes profile 5 in hardware instead: it parses the RPU (NAL type 62) from each access unit and applies it in a GL shader through a 3D LUT. That would avoid the 6× battery cost, but it needs `GL_EXT_YUV_target` and a Main 10 decoder, outputs SDR only, and is closed source. **A later option, not trip work.**
- **Subtitles:** upstream mpv won't add a subtitle API for one VO (mpv #14176, closed "not planned"). Stremio's prototype drew subtitles, PGS included, on a second translucent SurfaceView through `android-osd-wid` in FongMi's mpv fork. **A later option for PGS.**
- **Green output with `mediacodec_embed`** is reported on some cheap Android TV boxes (mpv-android #853, #1088), not on phones; the fallback covers it.

## Lessons
- **Cut test clips with ffmpeg, not mpv's `stream-record`.** The first clip, recorded by mpv, kept 1 of every 4 frames, and played green, smeared and slow. ffmpeg 9.1 (`-c copy`) kept every frame and the Dolby Vision record. The ffmpeg 4.4 bundled with the repo can't read DOVI in MKV.
- **Samsung caps the screen timeout at 10 minutes.** Unattended runs need `setShowWhenLocked`, `setTurnScreenOn` and `FLAG_KEEP_SCREEN_ON` in the lab, plus `svc power stayon` while charging.
- **A charging phone hides drain and adds heat,** so battery numbers come only from unplugged runs.

Sources: [stremio-bugs #2968](https://github.com/Stremio/stremio-bugs/issues/2968), [mpv `mediacodec_embed`](https://mpv.io/manual/master/#video-output-drivers-mediacodec-embed), [mpv `gpu-next`](https://mpv.io/manual/master/#video-output-drivers-gpu-next), [libmpv for Android](https://github.com/MakD/libmpv-android), [Jellyfin media3-ffmpeg-decoder](https://github.com/jellyfin/jellyfin-androidx-media).
