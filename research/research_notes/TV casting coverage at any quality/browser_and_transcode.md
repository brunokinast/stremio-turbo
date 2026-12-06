# TV browser as playback target (A) and universal on-phone transcoding (B)

Research date: 2026-12-06. Budget-limited pass (about 20 web calls). Several primary pages could not be fetched (Samsung forum thread 404, VideoLAN forum behind Anubis bot block), so some findings come from search-result summaries; these are marked "(search summary)". Nothing here was measured on a device.

## A1. Which TV platforms ship a browser preinstalled (2024–2026)

### Takeaway
Samsung Tizen ("Internet"/Samsung Browser) and LG webOS ("Web Browser") are the two big platforms with a documented built-in browser that can also be launched remotely. Fire TV has Silk, but evidence that it is preinstalled on current models is old/undated. Roku has no browser. Google TV, Hisense VIDAA, Vizio, Titan OS and Philips were not confirmed either way in this pass.

### Cited Findings
- LG documents a built-in browser on webOS TV, exposed to developers as `webOSDev.APP.BROWSER` ("The built-in browser on the webOS TV") — [LG webOSDev API](https://webostv.developer.lge.com/develop/references/webostvjs-webosdev)
- An LG developer response says the webOS TV 22 browser app uses Chromium 87, the same engine as web apps (search summary) — [LG webOS forum, HLS in video tag](https://forum.webostv.developer.lge.com/t/problem-with-hls-m3u8-files-not-playing-in-html5-video-tag/2478)
- Samsung Tizen TVs have a browser app with id `org.tizen.browser` that can be launched over the remote-control WebSocket (2018 Q8 model QE55Q8FNA) — [axgkl blog, tv_q8](https://axgkl.github.io/blog/ll/devices/tv_q8)
- A Samsung developer forum thread names a second browser app id, `3202010022079`, alongside `org.tizen.browser` (search summary; thread now returns 404) — [Samsung dev forum](https://forum.developer.samsung.com/t/opening-the-browser-with-a-website-as-parameter/30930)
- A Samsung forum thread reports Tizen 7.0 (2023 models) ships "Samsung Browser 6" (search summary) — [Samsung dev forum, multiple video Tizen 7.0](https://forum.developer.samsung.com/t/issue-with-playing-multiple-video-in-browser-on-tizen-7-0/35315)
- Amazon describes Silk as a browser "available for customers to use on Fire Tablets, Fire TVs, and Echo Show devices"; a third-party article says it is "built right into every Fire TV Stick (and Fire TV Cube)" — undated (search summary) — [AWS Silk docs](https://docs.aws.amazon.com/es_es/silk/latest/developerguide/what-is-silk.html), [BGR](https://bgr.com/1934292/why-use-silk-browser-amazon-fire-tv-stick)
- Silk launched on Fire TV in Nov 2017 as a downloadable app for 1st/2nd gen Fire TV, Fire TV Stick 2nd gen, and Element/Westinghouse Fire TV Edition sets — [TechCrunch 2017](https://techcrunch.com/2017/11/29/amazon-adds-its-silk-web-browser-to-fire-tv/)

### Inferences
- Samsung + LG together are the bulk of non-Roku TVs in Brazil and ~a third of US TVs (see earlier report); since both already have DLNA (and LG 2022+ / Samsung 2026 have Cast), the browser path adds coverage mostly where DLNA fails on codec/audio, not on brand. It does not close the Roku gap.
- Fire TV is the only US gap platform where a browser exists; whether Silk is preinstalled on a guest Fire TV Edition set (vs needing an Appstore install, which a guest can often do without sign-in issues) is unconfirmed.

### Gaps
- No primary 2024–2026 source found for: Google TV browser (widely believed none by default), Hisense VIDAA browser, Vizio SmartCast browser, Titan OS (Philips/JVC in Europe, not US/BR relevant), Philips (Android/Google TV in BR, Titan OS in EU), Roku (no browser; general knowledge, not cited here).
- Whether Silk is preinstalled on current Fire TV Edition TVs (Insignia/Toshiba/Fire TV Omni) in 2025–2026.
- Samsung's browser app id may differ by year (`org.tizen.browser` vs `3202010022079` vs the `3201907018807` in the brief); no source confirmed `3201907018807`.

## A2. What the TV browsers play (HTML5 video, HLS, MSE, codecs, quirks)

### Takeaway
Progressive MP4 (H.264 + AAC) in a plain `<video>` tag is the safest format on both Tizen and webOS browsers. Native HLS in `<video>` is unreliable on Tizen and "basic" with unsupported tags on webOS; MSE exists on both, so hls.js (fMP4/TS via MSE) is the fallback. Expect old browser engines and per-model bugs.

### Cited Findings
- Tizen exposes MSE and EME, which player vendors use for hardware media access instead of Samsung's native AVPlay (search summary) — [Dolby OptiView, Tizen](https://optiview.dolby.com/?p=19649)
- Vendor guidance: Smart TVs, Tizen and webOS in particular, ship outdated browser engines (search summary) — [Dolby OptiView](https://optiview.dolby.com/developers/html5-tizen-webos-sdk/)
- An old (2015) Stack Overflow answer says the Tizen HTML5 video tag does not handle HLS and AVPlay is needed; another report says HLS worked in the emulator's video tag but not on the real TV (old) — [SO mirror](https://kiwix.lema.org/stackoverflow.com_en_all_2023-11/questions/28284567/tizen-samsung-sdk-how-do-you-play-hls-video)
- Tizen 7.0 / Samsung Browser 6: when a second `<video>` plays, the first one stops (same code fine in Chrome 94) — [Samsung dev forum](https://forum.developer.samsung.com/t/issue-with-playing-multiple-video-in-browser-on-tizen-7-0/35315)
- LG lists HLS as supported on webOS TV but requires equal audio and video segment durations — [LG streaming protocol spec](https://webostv.developer.lge.com/develop/specifications/streaming-protocol-drm)
- Dolby: webOS 5+ supports HLS v7, webOS 4.x only HLS v5, and "even HLS support is basic" (search summary) — [Dolby OptiView webOS](https://optiview.dolby.com/?p=19911)
- LG forum: most HLS failures come from unsupported tags; an m3u8 that played in other TV browsers and VLC gave a black screen on webOS; developers report hls.js fixing seeking on an LG C2 and live .m3u8 playing via hls.js or directly (search summary) — [LG forum 28161](https://forum.webostv.developer.lge.com/t/hls-live-streaming-playback-not-working-on-webos-tv/28161), [LG forum 26893](https://forum.webostv.developer.lge.com/t/issue-in-playing-hls-videos-in-lg-tvs/26893)
- LG webOS browser bug: a splash MP4 played audio with a black picture on 2022 models but worked on 2019 models (search summary) — [LG forum 27303](https://forum.webostv.developer.lge.com/t/bug-report-splash-video-audio-plays-but-video-is-black-on-lg-webos-browser/27303)
- THEOplayer documents MSE/EME use on webOS and a list of webOS native-player limitations — [THEOplayer webOS MSE](https://www.theoplayer.com/blog/bringing-media-to-lgs-webos-mse/eme-apis), [THEOplayer limitations](https://www.theoplayer.com/blog/limitations-to-bringing-media-to-lgs-webos)

### Inferences
- For Turbo's browser target, serve a single page that tries `<video src=…mp4>` (progressive, faststart or fragmented MP4, H.264 High ≤1080p + AAC stereo) first, and only uses hls.js over MSE when seeking into not-yet-transcoded positions is needed. Avoid relying on native HLS on either platform.
- A growing (still-transcoding) file can be served as fragmented MP4 with unknown length; whether TV browsers seek in such a stream is untested. A JS page can instead implement seek by reloading `src` with `?t=` (server restarts transcode), which avoids browser seek semantics entirely.
- HEVC in the TV browser: TV SoCs decode HEVC in hardware, and Chromium-based engines on TVs often expose it via MSE, but no source in this pass confirms HEVC/HDR via the Tizen/webOS browsers. Treat browser playback as H.264 SDR only.

### Gaps
- No source on webOS browser memory limits (the brief's "webOS browser memory limits" claim was not found/confirmed).
- No current table of MSE codec support (`MediaSource.isTypeSupported`) for the Tizen "Internet" app vs Tizen web apps; the browser app may differ from the web-app runtime Samsung documents.
- Fire TV Silk video capabilities not researched.

## A3. Can the browser be opened with a URL remotely?

### Takeaway
LG: yes, documented. SSAP `ssap://system.launcher/launch` with `id: "com.webos.app.browser"` and `target: <url>` is reported working and matches LG's documented `params.target`; it needs the one-time pairing prompt on the TV. Samsung: reported working on a 2018 Q8 via WebSocket `ed.apps.launch` with `appId: "org.tizen.browser"`, `action_type: "NATIVE_LAUNCH"`, `metaTag: <url>` on wss port 8002; the REST variant does not pass a URL, and app launch over WebSocket is reported broken on some current firmware. Fire TV needs ADB (dev mode), which is excluded.

### Cited Findings
- LG official: `webOSDev.launch({ id: webOSDev.APP.BROWSER, params: { target: 'http://www.your-web-page.com' } })` — [LG webOSDev API](https://webostv.developer.lge.com/develop/references/webostvjs-webosdev)
- LG SSAP from a phone/PC: `lgtv.request('ssap://system.launcher/launch', {id: 'com.webos.app.browser', target: 'http://google.com/#q=…'})`, reported to force the browser open at that URL (lgtv2 Node library, ws port 3000) (search summary) — [SmartThings community](https://community.smartthings.com/t/smartthings-control-of-lg-webos-3-0-tvs/75302/10)
- openHAB's LG webOS binding (Connect SDK-derived) exposes a `launchBrowser(url)` action — [openHAB LG webOS binding](https://www.openhab.org/addons/bindings/lgwebos/)
- Some LG examples pass `url` instead of `target`; open forum threads ask how to pass a URL from Node-RED and how to open a link without relaunching the browser (search summary) — [Node-RED forum](https://discourse.nodered.org/t/need-help-how-to-send-url-in-com-webos-app-browser/71419), [LG forum 8739](https://forum.webostv.developer.lge.com/t/how-to-open-a-web-link-in-lg-webos-browser-without-relaunching-the-existing-app/8739)
- Samsung WebSocket payload, port 8002 (`wss://IP:8002/api/v2/channels/samsung.remote.control?name=…`, cert verification off): `{"method":"ms.channel.emit","params":{"event":"ed.apps.launch","to":"host","data":{"appId":"org.tizen.browser","action_type":"NATIVE_LAUNCH","metaTag":"<url>"}}}`; author reports it worked without handling the token on a QE55Q8FNA (2018) — [axgkl blog](https://axgkl.github.io/blog/ll/devices/tv_q8)
- Samsung REST `POST http://TV_IP:8001/api/v2/applications/org.tizen.browser` launches the browser, but passing the URL as body (`-d 'http://google.com'`) did not work (search summary; thread 404 at fetch time) — [Samsung dev forum 30930](https://forum.developer.samsung.com/t/opening-the-browser-with-a-website-as-parameter/30930)
- Samsung's secure port requires the user to accept a pairing popup the first time; a token is returned in the connect JSON (search summary) — same sources above
- Earlier report: Samsung WebSocket app launch reported broken on current firmware (UA55DU8300, 2024) — [Samsung forum](https://forum.developer.samsung.com/t/issue-with-websocket-remote-control-on-samsung-tv-model-ua55du8300ulxl/40467)

### Inferences
- Both remote opens require a TV-side "Allow" prompt once per phone, which the guest can accept with the remote; that is still far better UX than typing a URL.
- Discovery for these is SSDP/mDNS on the LAN (same as DLNA), so the same client-isolation failure applies; if the phone can reach the TV for SSAP/WebSocket, it can also serve the page.
- Implementation fits the engine (Go WebSocket client) with no app code: LG SSAP is JSON over ws://IP:3000 (or wss://3001 on newer firmware — not verified here); Samsung over wss://IP:8002.

### Gaps
- No 2023–2026 confirmation that Samsung `ed.apps.launch` + `metaTag` still opens the browser at a URL (the only positive evidence is a 2018 model; a 2024 model reports launch broken).
- No confirmation of whether newer LG firmware requires wss://3001 instead of ws://3000 for SSAP.
- Fire TV: no non-ADB way to open Silk at a URL was found (Matter Casting sends to an installed app only, per the earlier report).

## A4. UX of typing a short URL on a TV remote; captive portals and isolation

### Takeaway
No sources found on measured UX; the design inference is to make the URL as short as possible (IP only, port 80) and fall back to remote-open on LG/Samsung. Client isolation breaks this path exactly as it breaks DLNA/Cast.

### Cited Findings
- LocalCast's top failure "Cannot reach your phone" is usually network isolation ("AP Isolation", "Client Isolation", "Wireless Isolation") — [LocalCast FAQ](https://localcast.app/faq)

### Inferences
- `http://192.168.0.5:8080` is ~22 characters on an on-screen keyboard; binding the media listener to port 80 (not possible unprivileged on Android, <1024) or using `http://192.168.0.5:8` style short ports still leaves ~16–18 characters. Most TV browsers prepend `http://` automatically, so the guest can type `192.168.0.5:8888`. Android cannot bind <1024 without root, so port 80 is out on the phone; on Windows it is possible.
- A hotspot from the S25 gives a predictable address (Samsung hotspot subnets are typically 192.168.x.x; not verified here) and avoids both isolation and captive portals.
- TV browsers sometimes block or warn on plain-HTTP LAN pages less than desktop Chrome does; no source checked.

### Gaps
- No UX study or measurement found for URL entry time on TV remotes.
- No source on whether TV browsers handle captive portals (relevant only if the TV itself is stuck behind one).

## B1. Real-time hardware transcoding on Android (4K HEVC 10-bit HDR → H.264 1080p SDR)

### Takeaway
The hardware is capable in principle (Snapdragon 8 Elite decodes 8K HDR and encodes 4K120 10-bit), and Android's own platform transcoder chains MediaCodec decoder→encoder at ~3× realtime even on a 2018 Pixel 3 for HEVC→AVC. But no source gives measured ×realtime for 4K HDR→1080p SDR with tone mapping on an 8 Elite, nor battery/heat over an hour. Media3 Transformer has the tone-mapping pipeline but is file/progressive-input oriented, with live/unknown-duration input an open feature request. ffmpeg's `h264_mediacodec` encoder exists (since ffmpeg 6.0/7.x) and supports a zero-copy decode→encode path, but avfilters (scale, tone map, subtitle burn) do not work on that zero-copy path.

### Cited Findings
- Snapdragon 8 Elite: 8K HDR playback at 60 fps, 10-bit HEVC capture, 4K capture at 120 fps (search summary of Qualcomm product brief) — [Qualcomm brief](https://qualcomm.com/content/dam/qcomm-martech/dm-assets/documents/Snapdragon-8-Elite-Platform-Product-Brief.pdf)
- Android 12+ platform "compatible media transcoding" converts HEVC→AVC on the fly with a hardware MediaCodec decoder feeding a MediaCodec encoder; a 1-minute HEVC file took ~20 s on a Pixel 3 (~3× realtime); the system service limits sessions (10 consecutive, 3 min total) — limits apply only to that service (search summary) — [AOSP media transcoding](https://source.android.com/docs/core/media/media-transcoding), [Android dev transcoding](https://developer.android.com/media/platform/transcoding)
- Media3 Transformer tone mapping: `HDR_MODE_TONE_MAP_HDR_TO_SDR_USING_OPEN_GL` supported on API 29+, wider device support, more consistent; MediaCodec tone mapping is best quality but API 31+ and only some devices; Transformer falls back to OpenGL when HDR editing is unsupported — [Media3 tone mapping](https://developer.android.com/media/media3/transformer/tone-mapping)
- Media3 Transformer supports remote progressive streams (e.g. MP4 over HTTP); exports can fail when input stalls, workaround `maxDelayBetweenMuxerSamplesMs` (C.TIME_UNSET disables the timeout); Known Issue #10943 is a feature request to support remote live streams of unknown duration — i.e. not supported; the encoder is usually the throughput bottleneck (search summary of troubleshooting page) — [Media3 Transformer troubleshooting](https://developer.android.com/media/media3/transformer/troubleshooting)
- Transformer export can fail per device when MediaCodecInfo says no decoder supports the source resolution/frame-rate combination — [androidx/media #2751](https://github.com/androidx/media/issues/2751)
- ffmpeg MediaCodec encoder was added by a 2022 patch series (h264/hevc_mediacodec encoders, NDK MediaCodec so it runs from the command line without a JVM, e.g. Termux); frames can be fed via buffers or Surface/ANativeWindow; example: `ffmpeg -hwaccel mediacodec -hwaccel_output_format mediacodec -i in.mp4 -an -c:v h264_mediacodec out.mp4`; the author notes the zero-copy decoder→encoder path is "very limited since most of avfilters doesn't work" — [ffmpeg-devel patch 00/12](https://ffmpeg.org/pipermail/ffmpeg-devel/2022-October/303189.html), [patch 10/12](https://ffmpeg.org/pipermail/ffmpeg-devel/2022-October/303194.html)
- Build: `--enable-mediacodec --enable-jni`; encoders link `-landroid` — same patch thread; encoder source present in ffmpeg 7.0/7.1 — [ffmpeg 7.1 doxygen mediacodecenc.c](https://ffmpeg.org/doxygen/7.1/mediacodecenc_8c_source.html)
- ffmpeg 7.1 ticket: `hevc_mediacodec` fails on some inputs, incl. resolutions not aligned to 16 (search summary) — [trac #11368](https://trac.ffmpeg.org/ticket/11368)
- ffmpeg 6.1 on a Pixel 4a: `h264_mediacodec` *decoder* ran ~4.3× realtime vs ~9× for software, but at much lower CPU (closed invalid) (search summary) — [trac #10666](https://trac.ffmpeg.org/ticket/10666)

### Inferences
- The cleanest real-time design on Android is an app-side (Kotlin/NDK) pipeline: MediaCodec HEVC Main10 decoder → Surface → OpenGL ES pass (scale 4K→1080p, PQ/HLG→SDR tone map, ASS/PGS overlay) → encoder input Surface (H.264 High 1080p). This is exactly Media3 Transformer's internal pipeline; Transformer itself is a poor fit because its input must be a finite file/progressive stream and its output is a single file, not segments. Using Media3's `effect` module (GlEffect, tone-mapping shader) without the Transformer wrapper is plausible but unverified.
- ffmpeg-only on Android: `-hwaccel mediacodec` decode to MediaCodec surfaces + `h264_mediacodec` encode is zero-copy but cannot scale or tone map on GPU via avfilters; doing scale/tonemap in software on 4K 10-bit frames (copy-back) would likely not be realtime on a phone. So "ffmpeg does everything" probably means 1080p sources only, or HDR→SDR without proper tone map (washed-out colors). This conflicts with the thin-apps rule (pipeline would live in the app), a trade-off for the owner.
- Speed estimate (inference, not measured): the 8 Elite's encoder handles 4K120 capture, so a 1080p30 encode is ~1/16 of its pixel throughput; the 4K60 HDR decoder runs ~2× a 24 fps source. Realtime or better (likely 2–4×) is plausible; GPU tone map at 4K is a few ms/frame. Thermal load over an hour should be similar to recording 4K video for an hour, which phones sustain with throttling. Needs a device test.
- Upstream Turbo `/hlsv2` already produces MPEG-TS H.264 HLS with ffmpeg; on Windows this is directly usable with NVENC/QSV/AMF encoders and `tonemap_opencl`/`libplacebo`/`tonemap_cuda`-style filters (general ffmpeg knowledge; not re-verified in this pass).

### Gaps
- No measured ×realtime, power draw or thermal data for 4K HEVC HDR → 1080p H.264 SDR on any Snapdragon 8 Elite device.
- No verified concurrent-codec-session limits for the 8 Elite.
- GStreamer Android (`androidmedia` plugin) and libVLC `sout` transcode performance on modern phones: not researched (budget).
- Whether ffmpeg 7.x/8.x MediaCodec decoder outputs 10-bit HDR surfaces that a GLES shader can tone map inside ffmpeg: no source.

## B2. Output packaging for live consumption and seeking

### Takeaway
No new primary sources in this pass; the consensus pattern (Jellyfin/Plex) is a VOD-style HLS playlist with full duration where segments are produced on demand and the transcode restarts at the requested segment on seek. For TV browsers and DLNA, a single progressive MP4/TS stream with `?t=` restart on seek is simpler.

### Cited Findings
- Earlier report: Stremio's server threw "Video segment duration cannot be bounded" on x265's ~10.4 s GOPs and silently fell back to full transcode at 150% CPU — [stremio-bugs #2994](https://github.com/Stremio/stremio-bugs/issues/2994) (from earlier report)
- LG webOS requires equal audio/video segment durations in HLS — [LG spec](https://webostv.developer.lge.com/develop/specifications/streaming-protocol-drm)

### Inferences
- When re-encoding (unlike remux), the encoder controls keyframes, so fixed 2–6 s segments with forced IDR at boundaries are easy; the GOP-bounding problem above applies only to copy mode.
- For DLNA renderers, a live-transcoded MPEG-TS stream without Content-Length usually plays but does not seek; the engine can advertise time-seek (`DLNA.ORG_OP=10`, `TimeSeekRange.dlna.org`) and restart the transcode at the requested time, as Serviio/UMS do (general knowledge, not re-verified).

### Gaps
- No source fetched on how TV browsers handle fMP4 of unknown length or EVENT playlists.

## B3. Audio and subtitles

### Takeaway
LocalCast confirms the "convert only the incompatible track, on the phone" pattern and renders subtitles on the TV rather than burning them in. Burning in ASS/PGS fits naturally in a GPU overlay pass on Android (MediaCodec → GL); in pure ffmpeg it requires the software filter path.

### Cited Findings
- LocalCast: "LocalCast can convert the audio on your phone while it casts"; "Supported files are passed through untouched"; only the unsupported parts are converted; enabled via Settings → Transcoding → "Automatically convert incompatible videos"; "LocalCast renders subtitles on the TV, not burned into the video"; "A 4K HEVC file on an old phone may stutter, 1080p is the normal case" — [LocalCast FAQ](https://localcast.app/faq)

### Inferences
- DTS/TrueHD/E-AC-3 → AAC stereo in ffmpeg software is cheap (decoders and native AAC encoder are LGPL); this can run in the engine's ffmpeg even when video goes through an app-side MediaCodec pipeline, with the two muxed together (complexity).
- For the browser target, WebVTT sidecar via `<track>` is the natural subtitle path for text subs; PGS requires burn-in.

### Gaps
- No measurements of audio-only transcode CPU on Android.

## B4. Licensing and size of shipping ffmpeg in the APK

### Takeaway
Not researched in depth this pass; MediaCodec-based H.264 encoding avoids x264 (GPL), so an LGPL build is feasible.

### Cited Findings
- h264/hevc_mediacodec encoders depend only on `mediacodec` + `-landroid` (no GPL library) — [ffmpeg-devel patch](https://ffmpeg.org/pipermail/ffmpeg-devel/2022-October/303194.html)
- FFmpegKit binaries were pulled in 2025; FFmpegKitNext is source-only (from earlier report) — [arthenica README](https://raw.githubusercontent.com/arthenica/ffmpeg-kit/main/README.md)

### Gaps
- No size figure found for a minimal LGPL arm64 ffmpeg with mediacodec + needed demuxers/decoders (typical minimal builds are a few MB to ~10–20 MB; not sourced).

## B5. Evidence from apps that transcode on phones

### Takeaway
LocalCast transcodes on the phone, but only incompatible tracks, and itself warns 4K HEVC may stutter on old phones. Jellyfin has no Android server and does not use MediaCodec when hacked onto Android via Termux. VLC Android's cast transcoding shows a "conversion will take time and drain battery" warning and has 4K HEVC reports of trouble. No app was found that advertises robust real-time 4K HDR → 1080p SDR transcoding on a phone.

### Cited Findings
- LocalCast transcodes on the phone during streaming, only unsupported tracks; installs receiver apps for Roku and Fire TV — [LocalCast FAQ](https://localcast.app/faq)
- Jellyfin core team: no fork of Jellyfin runs on Android and no plan to make one; a Termux user reports Jellyfin does not support Android MediaCodec so only software encoding is available (search summary) — [Jellyfin forum, server on Android](https://forum.jellyfin.org/t-jellyfin-server-on-android?pid=46622)
- VLC Android casting shows a warning that the file must be converted and "will take time and drain my battery" (search summary; page blocked by bot protection) — [VideoLAN forum](https://forum.videolan.org/viewtopic.php?p=514556)
- VLC Android 3.5.7 crashes casting to Chromecast Ultra; 4K x265 playback problems on Chromecast with Google TV (search summary) — [vlc-android #3118](https://code.videolan.org/videolan/vlc-android/-/issues/3118), [VideoLAN forum](https://forum.videolan.org/viewtopic.php?p=521812)

### Inferences
- The market evidence suggests casters keep video untouched where possible and convert audio; full video transcoding on the phone is treated as a last resort. A universal H.264 transcode would be a differentiator for Turbo but is unproven territory, so a device test on the S25 (4K HDR HEVC → 1080p H.264 SDR, 1 hour, battery %, temperature, sustained fps) is the deciding experiment.

### Gaps
- Web Video Caster: no source found on whether it transcodes on the phone (search returned nothing relevant).
- Plex server on Android (deprecated "Plex Media Server for Android/NVIDIA Shield"), Kodi on phone, Ace Stream: not researched (budget).
