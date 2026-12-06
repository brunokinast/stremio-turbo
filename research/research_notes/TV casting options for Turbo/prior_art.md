# Prior art: how existing apps cast local / torrent-streamed video to TVs

Scope: Stremio, Web Video Caster, VLC, LocalCast, BubbleUPnP, AllCast/XCast/Castify, Plex/Jellyfin, torrent streamers (WebTorrent Desktop, Seanime, Ace Stream, Popcorn Time), libraries, remux strategy. Researched 2026-12-06. Many sources are forum posts or commit logs from 2018-2025; dates noted where relevant.

## 1. What can a cast receiver actually play? (the constraint every app works around)

### Takeaway
Google Cast receivers officially take MP4, WebM and MPEG-TS (not MKV), HLS/DASH/progressive, and WebVTT/TTML/CEA-608 subtitles only. HEVC is not allowed in TS, so HEVC HLS must use fMP4. Dolby Vision is listed only in MP4. AC-3/E-AC-3 are passthrough. DTS and TrueHD are not listed. So any 4K HDR MKV torrent needs at least a container remux, audio conversion for DTS/TrueHD, and subtitle extraction to WebVTT before it can reach a Chromecast.

### Cited Findings
- Cast containers: MP2T, MP3, MP4, OGG, WAV, WebM. MKV is not listed. Protocols: DASH, SmoothStreaming, HLS, progressive download. Adaptive streams and subtitles need CORS. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- "HEVC is not supported in Transport Stream containers", so HEVC over HLS needs fMP4 segments. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- Video by device (per Google): Chromecast gen 1-3 support only H.264 up to 1080p and VP8. Ultra supports HEVC Main/Main10 L5.1 4K60, VP9 and HDR (DV, HDR10). Chromecast with Google TV supports HEVC Main/Main10 L5.1 4K60 and VP9 Profile 2. Google TV Streamer adds H.264 L5.2 and AV1 Main L5.1 4K60. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- Dolby Vision media type strings are listed for profiles 05 and 08 (levels 06/07/09 = 4K24/30/60) in MP4 only. Profile 8 is "HEVC-decoder compatible". — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- Audio: AC-3 and E-AC-3 passthrough, MPEG-H, Dolby Atmos (check the `IS_DOLBY_ATMOS_SUPPORTED` device flag). The receiver should check codecs with `canDisplayType()`. DTS and TrueHD are not mentioned. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- Subtitles: TTML, WebVTT, CEA-608/708. Subtitle URLs must send CORS headers. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- LG webOS's native player lists SSA/ASS/SRT as supported embedded MKV subtitle formats. PGS/VobSub are commonly reported as unsupported by TV players. — [LG support](https://www.lg.com/eastafrica/support/product-help/CT20279003-20153220977830); [MakeMKV forum](https://forum.makemkv.com/forum/viewtopic.php?p=63724&style=10)
- LG OLED users report that Dolby Vision only engages from MP4 (it falls back to the HDR10 layer from MKV), which is why people remux MKV to MP4 for DV. These are anecdotal reports. — [Jellyfin forum](https://forum.jellyfin.org/t-remuxing-mkv-to-mp4-for-dolby-vision?pid=31471)

### Inferences
- For a DV/HDR10 HEVC MKV with TrueHD/DTS and PGS, the minimum Cast-compatible pipeline is: copy the HEVC into fMP4 (HLS or progressive), convert audio to E-AC-3/AC-3 (keeps surround, passthrough to the AVR/TV) or AAC (universal), convert text subs to a WebVTT sidecar, and either drop PGS, burn it in (full video transcode, which is impractical for 4K on a phone), or OCR it.
- Older Chromecasts (gen 1-3, H.264 only, 1080p max) cannot get 4K HEVC without a full transcode. Fallback logic needs to detect the device model and capabilities.

### Gaps
- The Google page does not say whether HLS fMP4 with DV signalling (`dvh1`/`dvhe` in CODECS) is honored by the default or Styled receiver on every device. This needs testing.
- Android TV / Google TV TVs (Sony, TCL, Hisense) running the Cast runtime are not on Google's table. Their capabilities come from the TV SoC.

## 2. Stremio (official apps, server, Chromecast receiver)

### Takeaway
Stremio dropped DLNA in v4.5 (2019) because TV quirks and format variety were too costly to test. It went all-in on Google Cast with a custom receiver built on stremio-video, plus server-side HLS conversion (`/hlsv2/`, ffmpeg). The HLS v2 path has a known pitfall: it falls back to a full re-encode of HEVC when keyframe gaps exceed the segment bound, which burns CPU and stalls weak hosts.

### Cited Findings
- Stremio's developer announced: "We're dropping DLNA/UPnP functionality (called 'Cast to TV' in the menus) from Stremio, starting the next major versions (v4.5 onward)." Reasons: a complicated protocol with little documentation, many TVs with quirks and incomplete compliance, impractical testing across TVs, and add-ons serving many formats against a different supported set per TV ("close to impossible" to test every conversion). They chose Chromecast because most modern TVs, especially Android TVs, support it out of the box. Gist last active 2019-07-25. — [Ivshti gist](https://gist.github.com/Ivshti/12bebc0ae07c38804229fe7c291c7344)
- The suggested alternatives at the time were "Play in external player" (VLC) and Web Video Caster on Android. — [Ivshti gist](https://gist.github.com/Ivshti/12bebc0ae07c38804229fe7c291c7344)
- stremio-core still defines playback device types "chromecast", "dlna", "airplay". This conflicts with the removal above, so it may be a vestigial type. — [stremio-core docs (mintlify)](https://www.mintlify.com/Stremio/stremio-core/models/streaming-server)
- Stremio's earlier unified HTTP/JSON casting protocol repo (stremio-cast: Chromecast/DLNA/AirPlay) was archived on 2019-05-25. — [Stremio/stremio-cast](https://github.com/Stremio/stremio-cast)
- The Chromecast receiver is "built on top of stremio-video and is currently used in stremio-web", hosted at stremio.github.io/stremio-chromecast-receiver. Its issue tracker includes #35 "HEVC streams are broken" (opened 2023-05-30). — [stremio-chromecast-receiver](https://github.com/Stremio/stremio-chromecast-receiver); [issues](https://github.com/Stremio/stremio-chromecast-receiver/issues)
- The web sender sends data to the receiver as Cast messages on namespace `urn:x-cast:com.stremio`, with each chunk as a separate message. — [stremio-web Chromecast service docs](https://www.mintlify.com/stremio/stremio-web/reference/services/chromecast)
- HLS v2 API: `/hlsv2/<id>/master.m3u8?mediaURL=...&videoCodecs=h264,h265,hevc&audioCodecs=aac,mp3,opus&maxAudioChannels=N`. `/hlsv2/status` reports `codec`, `transcode`, `override.frameRate`, `segmentDuration`. — [stremio-bugs #2994](https://github.com/Stremio/stremio-bugs/issues/2994)
- Passthrough vs. transcode (server 4.23.0): the segmenter targets 6 s segments with a max of 2x (12 s). x265's default keyint=250 gives about 10.4 s GOPs at 23.976 fps, so a 3.42 s + 10.01 s gap (13.43 s) throws "Video segment duration cannot be bounded". The whole file then gets `requiresTranscoding = true`, even though the client listed HEVC. On a 1.5-core host CPU stayed near 150% and playback stalled. With the bound raised to 30 s, CPU dropped to about 11% and HEVC was copied. The issue is in Backlog as of early Dec 2026. — [stremio-bugs #2994](https://github.com/Stremio/stremio-bugs/issues/2994)
- Related failures: the web client's HLS probe gets SIGKILL (error code 10) when transcoding HEVC MKV, shown only as a generic error ([#2730](https://github.com/Stremio/stremio-bugs/issues/2730)). HEVC MKV plays audio over a black screen in Chromium ([#644](https://github.com/Stremio/stremio-bugs/issues/644)). The hardware-accel probe (qsv/nvenc/vaapi) races or fails in server-docker ([#58](https://github.com/Stremio/server-docker/issues/58), [#1401](https://github.com/Stremio/stremio-bugs/issues/1401)).
- A third-party troubleshooting guide attributes Stremio-to-Chromecast "black screen with sound" to DV/HDR incompatibility, HEVC and MKV issues. Its suggested workarounds are excluding DV/HDR in Torrentio and changing the Chromecast color format. Low-reliability SEO source. — [simturax](https://simturax.com/fix-stremio-black-screen-with-sound-playback-issue/)

### Inferences
- Lesson 1: Stremio's DLNA experience is a strong signal that "push the raw file to any DLNA TV" fails on format variety. A DLNA path only works with a well-tested, conservative output (for example MP4/TS + AAC/AC-3) or by accepting failures.
- Lesson 2: the passthrough decision must be per-segment and keyframe-aware, cutting at the previous keyframe rather than failing the whole file. Otherwise HEVC torrents with long GOPs (the x265 default) silently fall back to a 4K software encode that a phone cannot sustain. A 4K HEVC remux should never fall back to transcoding on a phone. It should fail visibly or fall back to a lower-quality stream, which fits the user's "inform on automatic decisions" rule.
- The Stremio Android app's own Chromecast path and its DV handling could not be confirmed from primary sources (see Gaps).

### Gaps
- I could not find primary documentation or code for a streaming-server `/casting` endpoint (DLNA device listing) in current server.js versions. Whether the current Android app (Stremio 2.x / v5) uses `/hlsv2/` for Chromecast, and with which codec parameters, was not confirmed.
- No reddit/XDA measurements of Stremio Chromecast quality for 4K DV were found (searches returned no reddit threads).

## 3. Web Video Caster (InstantBits), LocalCast, Castify, AllCast, XCast

### Takeaway
The mature general-purpose casters cover Chromecast/AirPlay/DLNA with nothing installed on the TV, and install a free receiver app only where no native protocol fits (Roku, Fire TV) or for extra features on Samsung/LG. LocalCast remuxes or transcodes on the phone with FFmpeg, converting only the incompatible stream to H.264/AAC and rendering subtitles on the TV. Castify forwards the source unchanged and does not support MKV.

### Cited Findings
- Web Video Caster: receiver apps for Roku (channel), Fire TV (Amazon Appstore), Samsung Tizen and LG webOS/Netcast. It is "fully compatible with devices capable of receiving videos over DLNA", but the receiver offers more features, such as subtitle styles. — [webvideocaster.com/receivers](https://www.webvideocaster.com/receivers) (via search snippet; the page did not render for fetch)
- Web Video Caster subtitles: the phone collects the track and the receiver renders it. Roku takes side-loaded SRT/WebVTT/TTML. Many DLNA TVs ignore external subtitles, so the guide recommends a Roku, Fire TV or Chromecast, or the receiver app. Subtitles are auto-detected on the web page, can be loaded from a file, or searched on OpenSubtitles. — [webvideocaster.org/subtitles](https://webvideocaster.org/subtitles/) (domain may be unofficial); [Play Store listing](https://play.google.com/store/apps/details?id=com.instantbits.cast.webvideo&hl=en_US)
- LocalCast targets and install needs: Chromecast/Google TV (none), Android TV (optional receiver), Fire TV (app required), Roku (receiver channel added automatically), Apple TV via AirPlay (none), Samsung/LG/Sony/Philips/TCL/Hisense/Vizio via DLNA (none), any browser via lcast.cc with a pairing code. — [LocalCast FAQ](https://localcast.app/faq)
- LocalCast conversion: done "on the phone during streaming (FFmpeg)". Only the unsupported video or audio part is converted, to H.264/AAC, and supported parts pass through. Typical triggers are MKV on Roku, HEVC 10-bit, DTS, E-AC-3 and AAC 5.1. "a 4K HEVC file on an older phone may stutter." Subtitles (embedded MKV, external SRT/ASS/SSA/VTT) are rendered on the TV, not burned, and are styleable on Chromecast and the web receiver. On DLNA, appearance depends on the TV. — [LocalCast FAQ](https://localcast.app/faq)
- Common failure: AP/client isolation, guest networks, VPNs and firewall apps cause "Cannot reach your phone" on Chromecast. — [LocalCast FAQ](https://localcast.app/faq)
- Castify's Play listing says it does not support MKV and "does not alter video sources", only forwarding the original to receivers. — [Castify Play listing](https://play.google.com/store/apps/details?id=com.castify) (via search snippet)
- AllCast (koush) is listed as discontinued. — [AlternativeTo](https://alternativeto.net/software/allcast); [AllCast wiki](https://github.com/koush/support-wiki/wiki/AllCast-Wiki)

### Inferences
- "Nothing installed on the TV" across unknown Airbnb TVs maps to: Google Cast (Android/Google TV sets, Chromecast dongles), AirPlay (Samsung/LG/Vizio/Sony models since about 2019 embed AirPlay 2), and DLNA as the lowest common denominator. Roku and Fire TV need a receiver channel or app, which conflicts with the constraint.
- LocalCast's "convert only the incompatible stream" model is the same as Plex "Direct Stream" and BubbleUPnP. It is the industry pattern.

### Gaps
- Web Video Caster AirPlay support, its handling of embedded MKV tracks (PGS, multi-audio), and whether it remuxes or transcodes on the phone: no primary source found.
- XCast: no information found.

## 4. VLC (Android and desktop)

### Takeaway
VLC 3.x discovers Chromecasts through its renderer framework and transcodes on the fly whatever the Chromecast cannot play, using H.264 via x264 (VP8 fallback) with a "conversion quality" setting. Users report poor quality and dropped frames for 4K HEVC, and subtitles sometimes disappear. It is a known-weak reference for 4K.

### Cited Findings
- A 2018 VLC 3.0 commit added a Chromecast "conversion quality" option (High/Medium/Low/Low CPU, default Medium). — [vlc-commits 2018-01](https://mailman.videolan.org/pipermail/vlc-commits/2018-January/046291.html)
- The module uses VP8 (vpx) if x264 is missing, otherwise H.264. — [vlc-commits 2018-03](https://mailman.videolan.org/pipermail/vlc-commits/2018-March/048572.html)
- The WebM muxer was fixed in Feb 2018 and stopped being chosen by default in Jan 2019. Vorbis quality was lowered from 6 to 4. — [vlc-commits 2019-01](https://mailman.videolan.org/pipermail/vlc-commits/2019-January/053809.html); [vlc-commits 2018-02](https://mailman.videolan.org/pipermail/vlc-commits/2018-February/047685.html)
- Reported problems: MP4 to WebM (VP8) output "very poor", and bitrate changes ineffective ([VLC #25620](https://code.videolan.org/videolan/vlc/-/issues/25620)). The conversion-quality option had no effect from LibVLCSharp/UWP ([LibVLCSharp #369](https://code.videolan.org/videolan/LibVLCSharp/-/issues/369)). VLC sometimes sends HEVC straight to a Chromecast that cannot decode it, or is "confused about when" to transcode ([forum](https://forum.videolan.org/viewtopic.php?p=490444), [trac #22504](https://trac.videolan.org/vlc/ticket/22504)).
- Subtitles lost when rendering to Chromecast. — [VLC #27021](https://code.videolan.org/videolan/vlc/-/issues/27021)
- A VLC developer on Chromecast subtitles: "there's no guarantee the chromecast does not expect a complete file... We would need to extract/transcode all subtitles first." — [trac #19310](https://trac.videolan.org/vlc/ticket/19310)
- VLC Android on Chromecast with Google TV (as a local player): 4K x265 MKV plays with "lots of dropped frames and slowdowns" (2021). — [vlc-android #2213](https://code.videolan.org/videolan/vlc-android/-/issues/2213); [forum](https://forum.videolan.org/viewtopic.php?p=521590)

### Inferences
- VLC's design (decode then re-encode the whole stream on the sender) is the anti-pattern for 4K HDR: it loses HDR, it is CPU-bound, and subtitle sync is fragile. Remux-first with sidecar WebVTT is better.
- The WebVTT "complete file" note means subtitles for a torrent should be extracted up front (scan all subtitle packets, which in MKV are interleaved across the file). For a not-yet-downloaded torrent this means either waiting for the needed pieces or serving a growing VTT/segmented WebVTT in HLS.

### Gaps
- No primary source found on VLC DLNA renderer output (VLC 4 nightlies) or current 3.0.2x behavior with HEVC Cast devices (whether it now passes HEVC through to CCwGTV).

## 5. BubbleUPnP (+ BubbleUPnP Server)

### Takeaway
BubbleUPnP is a strong DLNA control point (push to any renderer). Video transcoding exists only for Chromecast, through a separate BubbleUPnP Server on a PC/NAS with ffmpeg. It converts only what is needed (for example DTS to MP3, keeping H.264), but targets only H.264 up to 1080p. HEVC/4K/HDR is not covered, and DLNA targets get no video transcoding.

### Cited Findings
- It transcodes only when needed and only the required stream. Example: an MKV with H.264+DTS keeps H.264 and converts DTS to MP3. Standalone FLAC/WMA becomes WAV. If transcoding fails, the original is sent. — [BubbleUPnP Server CC transcoding](https://bubblesoftapps.com/bubbleupnpserver2/docs/cc_transcoding.html)
- Software transcode targets up to 720p. GPU transcode (NVENC Kepler+, QSV Sandy Bridge+, VA-API) targets 1080p60 on Chromecast Ultra or 1080p30 on other models, always H.264, with one GPU job at a time. — [BubbleUPnP Server CC transcoding](https://bubblesoftapps.com/bubbleupnpserver2/docs/cc_transcoding.html)
- It extracts embedded text subtitles from MKV/MOV/MP4 for Chromecast display, only for files on LAN media servers (not files on the phone). Image-based subtitles are not covered. — [BubbleUPnP Server features](https://bubblesoftapps.com/bubbleupnpserver2/docs/features_and_requirements.html)
- The developer limits video transcoding to Chromecast, and a 2025 feature request for DLNA video transcoding was turned down. — [BubbleUPnP group](https://groups.google.com/g/bubbleupnp/c/8dONdZAiJJ8)

### Inferences
- Even the most respected DLNA app refuses DLNA transcoding, which agrees with Stremio's conclusion that DLNA renderer variety makes server-side adaptation unmaintainable.

### Gaps
- BubbleUPnP's DLNA subtitle delivery (for example the `CaptionInfo.sec` header for Samsung, or `sec:CaptionInfoEx` in DIDL) is not confirmed by a source found here.

## 6. Plex and Jellyfin (capability-profile decision engines)

### Takeaway
Both use the client-declared capability profile to choose Direct Play (file as-is), Direct Stream / remux (copy video, change container and/or audio) or Transcode. Subtitles are the most common reason for an unnecessary full video transcode: image subtitles (PGS) and often ASS get burned in for Chromecast. Jellyfin remuxes HEVC MKV to HLS for Chromecast, and fMP4-HLS is what preserves DV on some TVs. DV tags (`dvh1` vs `hvc1`) break playback on some devices.

### Cited Findings
- Plex defines Direct Play, Direct Stream (container or audio changed, video passed through), and Transcode, chosen per device capabilities. — [Plex: Direct Play and Direct Stream](https://support.plex.tv/articles/200250387-streaming-media-direct-play-and-direct-stream/); [Plex streaming overview](https://support.plex.tv/articles/200430303-streaming-overview/)
- Plex on Chromecast: PGS cannot be shown by the Chromecast, so the server burns it into the video, while SRT works without burning. Forum explanation: when direct streaming, burning keeps video, audio and subtitles in sync. Android TV clients (Shield) can show PGS/VobSub/SRT even while transcoding. Setting "Burn subtitles: Only image formats" keeps ASS direct but loses styling. — [Plex forum: Chromecast won't transcode](https://forums.plex.tv/t/chromecast-wont-transcode/462231?page=3); [Plex forum: PGS](https://forums.plex.tv/t/why-does-plex-transcode-internal-subtitles-pgs-can-i-prevent-it/309545?page=3); [Plex forum: PGS unthrottled transcoding](https://forums.plex.tv/t/using-pgs-subs-triggers-unthrottled-transcoding/931543)
- Plex 4K HEVC MKV to Chromecast Ultra often transcodes. Users suspect audio (codec or channel layout) as the trigger, even though the CCU decodes 4K HEVC HDR. — [Plex forum](https://forums.plex.tv/t/4k-hevc-direct-play-to-chromecast-ultra-not-working/624329); [Plex forum: CCU profile HEVC](https://forums.plex.tv/t/chromecast-ultra-profile-doesnt-support-hevc/166722?page=8)
- A Plex forum note says recent ffmpeg can stream Dolby Atmos (E-AC-3 JOC) from MKV into fMP4 HLS. — [Plex forum](https://forums.plex.tv/t/ffmpeg-now-supports-streaming-dolby-atmos-from-mkv-to-fmp4-hls-it-works-natively-on-ios/924366)
- Jellyfin moved DLNA out of core into a first-party plugin in 10.9, and its custom profiles are no longer editable in the UI. — [Jellyfin DLNA docs](https://jellyfin.org/docs/general/post-install/networking/dlna); [10.9.0 release](https://jellyfin.org/posts/jellyfin-release-10.9.0/); [forum: no more DLNA profiles](https://forum.jellyfin.org/t-no-more-dlna-profiles)
- Jellyfin Chromecast (10.9.2+): HEVC in MKV gets remuxed so Chromecast can play the streams, and the Chromecast receiver reports its capabilities to the server. — [Jellyfin forum: why remuxing](https://forum.jellyfin.org/t-why-remuxing)
- jellyfin-plugin-dlna #90 reports unnecessary HEVC transcoding to Samsung TVs. — [ecosyste.ms issues list](https://issues.ecosyste.ms/hosts/GitHub/repositories/jellyfin%2Fjellyfin-plugin-dlna/issues)
- Jellyfin transcodes tag DV as `dvh1`, which breaks some devices, and there is no config override. Enabling the client's "Prefer fMP4-HLS Media Container" restored DV on an LG C1 after 10.11. — [Jellyfin forum: DV tag](https://forum.jellyfin.org/t-issue-with-playback-of-hevc-files-in-jellyfin-dolby-vision-tag-misconfiguration); [Jellyfin forum: DV after update](https://forum.jellyfin.org/t-solved-problem-dolby-vision-after-update)
- HEVC HLS on Apple needs fMP4 + `hvc1` (`-tag:v hvc1 -hls_segment_type fmp4`). ffmpeg trac #10490: HLS packaging did not preserve DV metadata (2023). — [Emby forum](https://emby.media/community/topic/97428-feature-request-add-support-for-mkv-hevc-hdr-playback-using-apple-tv-without-tone-mapping/page/2/); [ffmpeg trac #10490](https://trac.ffmpeg.org/ticket/10490); [ffmpeg-trac mail](https://ffmpeg.org/pipermail/ffmpeg-trac/2023-July/066685.html)
- `dvh1` is Apple's tag for DV without a backward-compatible base layer (profile 5). Profile 8 (HDR10-compatible) should be `hvc1`/`hev1` with a dvcC/dvvC box. Profile 7 (dual-layer, common in UHD Blu-ray remuxes) is not a streaming profile. — [Plex forum](https://forums.plex.tv/t/plex-displays-wrong-colours-with-dolby-vision-on-appletv-4k/702274?page=17); [ffmpeg trac #10257](https://fftrac-bg.ffmpeg.org/ticket/10257)

### Inferences
- Copy the decision-engine idea: query the receiver's capabilities (Cast `canDisplayType` with exact codec strings such as `hvc1.2.4.L153.B0`, `dvh1.08.06`, `ec-3`) and choose per stream: copy video, copy or convert audio, sidecar or drop subtitles. Never burn subtitles for 4K on a phone.
- Torrent DV releases are mostly profile 8 (WEB-DL) or profile 7 (Blu-ray remux). Profile 7 to MP4 for Cast should be signalled as profile 8.1-compatible HEVC (HDR10 fallback) or converted to P8 with dovi_tool. Otherwise expect HDR10-only or broken DV. This needs device testing.

### Gaps
- Plex's exact Chromecast profile XML and the current Plex Chromecast receiver's handling of HEVC/DV were not fetched.
- Kodi as UPnP renderer/controller and Elementum casting: not researched (budget). From general knowledge, Kodi can act as a UPnP renderer and Elementum serves an HTTP stream to Kodi's player, but this is unsourced here.

## 7. Torrent streamers (WebTorrent Desktop, Seanime, Ace Stream, Popcorn Time) and libraries

### Takeaway
Torrent streamers usually point the TV at the engine's local HTTP URL with no transcoding (WebTorrent Desktop sends `video/mp4` for anything). Subtitles reach Chromecast via a temporary CORS-enabled WebVTT server, and DLNA and AirPlay get no subtitles. Ace Stream transcodes only audio (AC3 in MKV) for Chromecast and warns about start and seek delays. Seanime has no native casting and relies on external players and browser transcoding.

### Cited Findings
- WebTorrent Desktop `cast.js` lazy-loads `airplayer`, `chromecasts` and `dlnacasts`. The media URL is `state.server.networkURL + '/' + fileIndex` for all three. For Chromecast subtitles it spins up a temporary HTTP server on a random port serving `text/vtt` with CORS, passed as `subtitles` with `autoSubtitles`. DLNA and AirPlay get no subtitles. Seeking uses `seek()` (Cast/DLNA) and `scrub()` (AirPlay). It polls status every 1 s, resumes DLNA from `currentTime` if over 10 s, and sends the last position back to local playback on stop. No transcoding: content type is always `video/mp4`. — [webtorrent-desktop cast.js](https://raw.githubusercontent.com/webtorrent/webtorrent-desktop/master/src/renderer/lib/cast.js)
- WebTorrent Desktop added the Chromecast/AirPlay/DLNA cast menu in 0.8.0 (2016). — [softpedia changelog](https://www.softpedia.com/progChangelog/WebTorrent-Changelog-251969.html)
- castnow (Node CLI): has a `--tomp4` transcode mode (ffmpeg) and play/pause is unsupported while transcoding. stream2chromecast supports only WebVTT subtitles and none when transcoding. chromecast-api passes subtitle tracks by URL, which must send CORS headers. — [castnow fork](https://github.com/sammymax/castnow); [stream2chromecast](https://github.com/dancardy/stream2chromecast); [chromecast-api](https://npmjs.com/package/chromecast-api)
- Gnomecast and chromecastplay convert subtitles to WebVTT because Chromecast does not accept SRT. — [gnomecast](https://www.github.com/keredson/gnomecast); [chromecastplay](https://github.com/thotypous/chromecastplay/blob/master/README.md)
- vishen/go-chromecast (Go): loads a local file or URL, and for "an unknown video file" uses ffmpeg to transcode to MP4 and stream it. Subtitle support is undocumented. — [vishen/go-chromecast](https://www.github.com/vishen/go-chromecast)
- Ace Stream: Google Cast, plus its own "Ace Cast", which requires Ace Stream on both devices. It has a transcoding option for MKV with AC3 on devices without AC3 (Apple TV, Chromecast), with output "auto" by default. Its own warning: transcoding "leads to considerable delays when starting playback and increases response when seeking (especially on low-powered devices)". Release notes include "reuse UPnP sessions" and "working with Chromecast improved". Latest seen is 3.2.19.x (May 2026). — [APKMirror Ace Stream](https://www.apkmirror.com/apk/innovative-digital-technologies-llc/ace-stream/ace-stream-3-2-15-1-release/); [3.2.7.1](https://www.apkmirror.com/?p=6426504)
- Seanime: torrent streaming (BitTorrent/TorBox/Real-Debrid) to mpv/VLC/MPC-HC or mobile external players through URL schemes. It has FFmpeg transcoding/direct play for browsers (NVENC/QSV/VAAPI, "mediastream" module) and a libmpv desktop player. No native Chromecast/DLNA was found. — [Seanime README](https://cdn.jsdelivr.net/gh/5rahim/seanime@main/README.md); [v2.0.0 notes](https://newreleases.io/project/github/5rahim/seanime/release/v2.0.0); [issue #215](https://github.com/5rahim/seanime/issues/215)

### Inferences
- The WebTorrent pattern (raw file URL plus a VTT sidecar) works only when the TV natively plays the container and codecs (MP4/H.264). It fails for MKV/HEVC/TrueHD on Chromecast. Its useful parts are the sidecar subtitle server with CORS, 1 s status polling, and handing the position back to local playback.
- For Go (the Turbo engine), go-chromecast (Cast v2 protocol) and huin/goupnp (DLNA/AVTransport control) are the natural building blocks. Remux needs an ffmpeg binary or library (see section 8).

### Gaps
- Popcorn Time fork device plugins: the code was not located. They reportedly use Node `chromecast-api`/`airplayer`/`dlnacasts`, but this is unconfirmed here.
- npm `chromecasts`/`dlnacasts` maintenance status and huin/goupnp / jUPnP details were not fetched. Elementum and Torrent Stream Controller were not researched.

## 8. Remux tooling on Android (ffmpeg-kit retirement, Media3) and remux mechanics

### Takeaway
FFmpegKit was retired in 2025 (binaries pulled from Maven by April 2025). The official continuation, FFmpegKitNext, is source-only, so you build it yourself, LGPL unless GPL parts are enabled. Several community Maven forks exist. Media3 Transformer can transmux (no re-encode) into MP4 or fragmented MP4, including the HEVC base layer of DV profile 8. It reads containers ExoPlayer extracts (MKV included), but it is file-oriented (not live HLS), and audio conversion would be a re-encode through MediaCodec, which has no TrueHD/DTS decoders on most phones.

### Cited Findings
- FFmpegKit retirement was announced 2025-01-06, with binaries removed by 2025-04-01 (another source says maintained until 2025-04-21). Builds pulling `com.arthenica:ffmpeg-kit-*` fail. — [arthenica README](https://raw.githubusercontent.com/arthenica/ffmpeg-kit/main/README.md); [dev.to](https://dev.to/lucquebec/ffmpegkit-is-retired-heres-how-to-fix-your-android-build-ndk-r26c-patch-35j0)
- FFmpegKitNext is the "actively maintained continuation", source-only, with releases up to 9.0.2. — [FFmpegKitNext README](https://raw.githubusercontent.com/arthenica/ffmpeg-kit-next/main/README.md)
- Community forks: `com.moizhassan.ffmpeg:ffmpeg-kit-16kb:6.1.1` (16 KB pages, API 35), `dev.ffmpegkit-maintained:ffmpeg-kit-video` (drop-in groupId swap), neuralgpt407/ffmpeg. Play requires 16 KB page-size support for apps targeting API 35+ from 2025-11-01. — [moizhassankh fork](https://github.com/moizhassankh/ffmpeg-kit-android-16KB); [mvnrepository](https://mvnrepository.com/artifact/dev.ffmpegkit-maintained/ffmpeg-kit-video/books); [neuralgpt407](https://github.com/neuralgpt407/ffmpeg)
- Media3 Transformer writes MP4 by default (InAppMp4Muxer). `InAppFragmentedMp4Muxer.Factory` gives fMP4. It supports "transmuxing the backward-compatible base layer (such as HEVC) from Dolby Vision (profile 8) media without re-encoding", or tone-mapping to SDR. — [Media3 Transformer supported formats](https://developer.android.com/media/media3/transformer/supported-formats)

### Inferences
- Licensing: an LGPL ffmpeg build (no x264/x265/fdk-aac) is enough for remux plus native ffmpeg AC-3/E-AC-3/AAC encoders and TrueHD/DTS decoders. GPL is unnecessary because the video is not re-encoded. LGPL requires dynamic linking and allowing relinking, which is fine on Android with .so files.
- Since Turbo's engine is Go and already serves HTTP, a simpler option on both Android and Windows is to ship an LGPL ffmpeg executable (or libav* via cgo) driven by the engine, producing HLS fMP4 (`-c:v copy -tag:v hvc1 -c:a eac3 -hls_segment_type fmp4`) with WebVTT from `-c:s webvtt`. This mirrors Stremio's `/hlsv2/` and Jellyfin.
- Start latency and seeking: a copy-remux is I/O-bound (Ace Stream warns that audio transcode adds start and seek delay). Segment boundaries must follow keyframes, and stremio-bugs #2994 shows that rigid segment-duration bounds cause failures. On-demand segment generation at seek (restart ffmpeg at `-ss` aligned to a keyframe and a segment index, as Jellyfin/Stremio do) is the usual way to seek in a live remux.

### Gaps
- No measured numbers for start latency of an HEVC 4K copy-remux to HLS on a phone-class SoC were found. This needs local instrumentation.
- Whether Media3 Transformer can mux E-AC-3 passthrough into fMP4 and accept MKV input with TrueHD (it cannot decode TrueHD via MediaCodec on most phones) was not confirmed.
- ffmpeg's current state (7.x/8.x) on writing DV config boxes (dvcC/dvvC) into fMP4 HLS: the trac tickets are from 2023. Whether this is fixed now is unverified.
