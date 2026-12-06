# Part 9: ffmpeg on Android

The owner travels with the phone only, so every casting method that needs ffmpeg has to work on Android: the format ladder (method 9), the media server's copies (method 8), and the HLS route used by Google Cast and the TV's browser.

## Plan
- **Build:** `scripts/ffmpeg-android.sh` makes ffmpeg 9.1 and ffprobe for arm64-v8a and x86_64.
  - It uses the NDK that apps/android pins (r29, API 29) and runs on Linux, in the `ffmpeg-android` workflow. This PC has no WSL.
  - LGPL only: `--disable-gpl`, so no libx264.
  - MediaCodec handles H.264/HEVC, zimg provides `zscale` (the engine's HDR tone mapping), and only the components the engine runs are enabled.
  - The workflow publishes `ffmpeg-android-<rev>` as a prerelease that is never marked latest, so app updates aren't affected. `scripts/binaries.json` pins its URL and sha256.
- **Package:** `Get-AndroidMediaBinaries` (scripts/Upstreams.psm1) unpacks the binaries as `libffmpeg.so` and `libffprobe.so` into the engine module's jniLibs. It runs from `build-android.ps1`, the same script CI uses.
  - The app uses `useLegacyPackaging`, so the libraries are files in `nativeLibraryDir`. That is the only place Android lets an app run programs from.
- **Run:**
  - `Engine.kt` links `files/bin/ffmpeg` and `files/bin/ffprobe` to those files.
  - The contract gives the engine `PATH={binDir}:/system/bin`. The engine already runs ffmpeg by name from PATH, and the c-shared engine mirrors PATH into its environment.
- **Engine:**
  - The `ts-h264` variant takes the best working H.264 encoder: libx264 on the PC, h264_mediacodec on the phone, found by a one-frame test encode at start.
  - The ladder and the media server offer only the variants the gateway can actually serve.
  - The HLS transcoder gained a MediaCodec backend.

## Done
- **Built:** everything above. Four workflow runs (r1–r4); each build takes about 3 minutes.
  - r2 added `wrapped_avframe` (the encoder test's source).
  - r3 fixed the MPEG-PS muxer's component name (`mpeg2vob`).
  - r4 added `apad` (the HLS audio filter) and the raw MPEG video demuxer.
  - Each ABI adds about 10 MB compressed to the APK.
- **Found and fixed:** the engine on Android wrote its temp files (HLS segments, archives) to Go's default `/data/local/tmp`, which apps can't write. HLS for Google Cast and the TV browser therefore failed on the phone even before ffmpeg existed.
  - The contract now sets `TMPDIR={tmpDir}` (the app's cache), and the c-shared engine mirrors it into its environment.
- **Measured on the emulator** (x86_64, Android 16; its MediaCodec encoder is software). Source: an 8 s 4K HEVC 10-bit HDR10 clip with E-AC-3 5.1 audio:
  - ts-remux: 0.4 s; HEVC 10-bit HDR10 kept, AC-3 5.1.
  - ts-h264: 6.2 s; H.264 1080p, AC-3.
  - mpeg2-ps: 4.2 s; MPEG-2 1080p.
  - The PC's ffprobe reads all three outputs.
  - The engine logs `h264=h264_mediacodec` for casting and `encoder=h264_mediacodec` for HLS.
- **HLS from a real torrent** (Sintel, public domain) through the engine:
  - The 223-segment playlist came back at once.
  - Segment 0 took 1.2 s; segments 75, 76 and 150 took 1.8–2 s each. Segment 150 starts at 599.98 s.
  - The very first segment-75 request right after the app started failed once (ffmpeg wrote no output) and worked on retry. Not reproduced.
- **Unverified:**
  - Speed on the S25 (hardware MediaCodec; should be faster than the emulator).
  - A full cast from the phone to a real TV.
  - `ts-h264` still doesn't tone-map HDR sources. zimg is now in both builds, so the HLS tone-map chain could be reused.
