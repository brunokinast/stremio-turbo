# DLNA / UPnP AV (MediaRenderer + AVTransport) for Turbo TV casting

Scope: pushing a phone-served (or PC-served) torrent HTTP stream to a smart TV's built-in DLNA Digital Media Renderer (DMR) with SetAVTransportURI. Research date 2026-12-06. Most evidence is community or project-level (UMS renderer profiles, forum threads). The DLNA Guidelines themselves are paywalled, and Samsung and LG publish nothing official about DLNA subtitle or seek quirks. Note: the UMS profiles describe what the TV plays when it **pulls** from a DLNA server (DMP role). The same media pipeline is generally used when content is **pushed** (DMR role). That is an inference, flagged where it matters.

## Which TVs ship a DLNA renderer (DMR), and does it need enabling?

### Takeaway
Samsung Tizen, LG webOS, Sony Bravia, Philips and Panasonic TVs expose a DLNA renderer that control points like BubbleUPnP and UMS target. Roku and Fire TV have no native DMR: Roku is a DLNA *client* only (Roku Media Player pulls from servers), and Fire TV needs a third-party receiver app. For an Airbnb "unknown TV", DLNA covers mainly Samsung, LG, Sony, Philips and Panasonic, which are exactly the brands without Chromecast built in (Samsung/LG).

### Cited Findings
- UMS ships per-model renderer profiles for Samsung (C/D/E/F/H/J series, 2018 QLED, "Samsung-TV-2019+", "Samsung-TV-2021-0..4", The Frame, OLED), LG (WebOS, OLED, OLED-2020+, OLED-2022, TV-2023+, TV-2025+), Sony (Bravia X, XR, XBR-OLED, "X-Series-TV-2019-and-later"), Philips (Android TV, PUS, PFL), Panasonic (Viera many), Hisense (only K680, old), Roku (Roku TV, Roku TV 4K) and Amazon (only "FireTVStick-VimuPlayer", a third-party app) — [UMS renderers dir](https://github.com/UniversalMediaServer/UniversalMediaServer/tree/main/src/main/external-resources/renderers)
- A 2023 Samsung TV (TQ43Q68CA) advertises `modelDescription=Samsung TV DMR`, `modelNumber=AllShare1.0` in its UPnP description. The 2019+ profile covers model codes through the 2024 DU series and the 2025 "F" series (e.g. QA98QN990F, U8000F, S85H/S90H/S95H, QN80H, QN990H appear in the detection regex) — [UMS Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf), [Samsung-TV-2021-4.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2021-4.conf)
- Samsung's DLNA user agent looks like `DLNADOC/1.50 SEC_HHP_[TV] Samsung Q6 Series (65)/1.0 UPnP/1.0`, and the friendly name and user agent can be changed in the TV menu, so UMS matches on `modelName` — [UMS Samsung-TV-2018-QLED.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2018-QLED.conf), [Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf)
- Sony Bravia (2019+, X80J, X80L, XR-55X90K) identifies with `X-AV-Client-Info: av=5.0; cn="Sony Corporation"; mn="BRAVIA KD-50X80J"` — [UMS Sony-X-Series-TV-2019-and-later.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Sony-X-Series-TV-2019-and-later.conf), [Sony-BraviaXR.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Sony-BraviaXR.conf)
- Roku: Roku Media Player plays from a DLNA server on another device (tested with WMP, Serviio, Plex, Twonky). A Roku community feature request asks Roku to "advertise itself as a renderer", which confirms it does not — [Roku support](https://support.roku.com/article/208754908), [Roku community feature request](https://community.roku.com/t5/Suggest-a-Feature/Feature-Request-DLNA-casting/m-p/467983)
- Casting apps reach Roku through Roku's own "Play on Roku" / ECP path, not through DLNA — [Firecore community](https://community.firecore.com/t/play-on-roku/12135.md)
- Windows "Play To" (the Windows-side DLNA push) requires the TV to be DLNA-certified as a DMR — [Windows blog 2011](https://blogs.windows.com/windowsexperience/2011/03/28/using-play-to-with-a-dlna-certified-tv/) (old)

### Inferences
- The UMS profile list shows that Samsung, LG and Sony get continuous updates through 2025 model years. Hisense, TCL and Fire TV have almost no DLNA profiles, which suggests weak or absent DMR use in practice.
- Fire TV: the only UMS profile is for a third-party player app (Vimu), consistent with no native DMR. Google TV and Android TV sets (TCL, Hisense Google TV, Philips Android, Sony) primarily offer Chromecast built-in. Sony and Philips add their own DMR on top (the Philips profile exists), but generic TCL Google TV likely has none.

### Gaps
- No primary-source confirmation (manual or settings path) was found for: Samsung's first-connect "Allow/Deny" access prompt (Device Connection Manager), LG's "Screen Share / DMR" toggle, Sony's "Renderer" settings, Hisense VIDAA "Content Sharing", or TCL. These are believed to exist but were not verified in this session.
- Panasonic DMR on 2020+ models (Panasonic exited the US TV market; UMS profiles are mostly old Viera) was not verified.

## Container and codec support per brand (MKV, HEVC 4K, HDR10, Dolby Vision, E-AC3/TrueHD/DTS)

### Takeaway
HEVC 4K in MKV, MP4 and TS plays on Samsung (2016+), LG, Sony and Philips. **E-AC3 is the safe audio.** DTS is dead on Samsung (2019+ per UMS, officially "not supported since 2023 TV models running Tizen 7.0"). TrueHD is unreliable everywhere (only Samsung 2018 QLED and Philips list it). **Dolby Vision is impossible on Samsung** (HDR10+ only), and in MKV it works on LG only from the 2023/2025 generation and on Sony 2019+. A typical 4K DV/HDR10 MKV with TrueHD/DTS plus E-AC3 will play its video on Samsung and LG, but the TV picks its own audio track. If only DTS/TrueHD tracks exist, the result is silence or refusal.

### Cited Findings
**Samsung**
- Samsung 2023 spec: "HEVC: Supported only for MKV/MP4/TS containers". UHD HEVC up to 3840x2160 at 120 fps, about 80–100 Mbps depending on model, Level 5.1 or 5.2. "Media with higher bit or frame rate than specifications can cause video or audio playback to stall." Audio list: AC-3, AC-4, AAC, HE-AAC, DD+, LPCM, WMA, MP3, Opus, Vorbis; TrueHD is not listed. "The DTS Audio codec is not supported since 2023 TV models running Tizen 7.0." — [Samsung 2023 TV video specs](https://developer.samsung.com/smarttv/develop/specifications/media-specifications/2023-tv-video-specifications.html)
- UMS says DTS and DivX were "removed from all Samsung TVs in 2019". The 2019+ profile lists MKV h265 up to 4096x2160 at 1 Gbps with audio `ac3|lpcm|adpcm|aac|he-aac|wma|eac3|mp3` (no dts, no truehd), internal subs `ASS|SUBRIP|VOBSUB`, and 8/10/12-bit — [UMS Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf). Samsung's own support page is titled "DTS is not supported on Samsung TV" — [Samsung MY support](https://www.samsung.com/my/support/tv-audio-video/how-to-troubleshoot-using-dts/). (Conflict in dating: 2018 vs 2019 vs 2023 depending on source; the 2023 developer page note is the official one.)
- Samsung 2018 QLED profile lists `truehd` in MKV and TS (4K h264/h265) and 8/10-bit only. It uses `SeekByTime = exclusive` and `ChunkedTransfer = true` — [UMS Samsung-TV-2018-QLED.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2018-QLED.conf)
- Samsung 2021+ Neo QLED 8K adds AV1, AC4 and Opus in MKV, H.265 up to 7680x4320 — [UMS Samsung-TV-2021-4.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2021-4.conf)
- Samsung TVs (including 2025 OLED and mini-LED) still do not support Dolby Vision; Samsung uses HDR10+ — [TechRadar](https://techradar.com/televisions/samsung-is-being-weirdly-cagey-about-supporting-netflixs-big-hdr-upgrade-thats-basically-custom-made-for-its-tvs)
- Samsung's built-in player plays only a supported audio track and hides unsupported ones. Workarounds are audio transcoding or remuxing — [Samsung community](https://eu.community.samsung.com/t5/tv/problems-changing-audio-language-on-mkv-file-samsung-smart-tv/td-p/1658105/page/7), [Tizen dev forum](https://developer.tizen.org/node/57687)
- Plex users report Samsung 2023 transcoding DTS, and one says E-AC3 7.1 was also transcoded — [Plex forum](https://forums.plex.tv/t/audio-transcodes-in-new-setup/820510.md)

**LG webOS**
- LG 2025+ profile (OLEDxxB5/C5/G5, QNED 2025): MKV `av1|h264|h265|vp9` with `eac3|ac3|aac|flac|opus|lpcm` (no DTS, no TrueHD), embedded subtitles `ASS|SUBRIP`, `hdr:dolbyvision|hdr10|hlg` in MKV, MP4 and TS. External subtitle formats: ASS, MicroDVD, SAMI, SubRip, text, WebVTT. `SeekByTime = exclusive`, `ChunkedTransfer = true` — [UMS LG-TV-2025+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/LG-TV-2025%2B.conf)
- LG OLED 2020/2021 profile: MKV HDR lists only `hdr10|hlg` (no DV in MKV), while DV is supported in MP4 and TS — [UMS LG-OLED-2020+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/LG-OLED-2020%2B.conf)
- A Plex user reports LG G4 began direct-playing Dolby Vision from MKV after the webOS 25 update, but HDR MKV with SRT subtitles then stopped direct-playing — [Plex forum](https://forums.plex.tv/t/lg-g4-can-not-direct-play-mkv-hdr-with-srt-subs-after-webos-25-update/931714). An Emby user reports DV MKV showing as HDR10 instead — [Emby](https://emby.media/community/topic/134591-subtitles-and-dolby-vision-are-not-playing-on-lg-webos-tv)
- LG 2023 OLEDs (C3/G3) and QNED85+ re-added DTS/DTS:X decoding (LG Korea via FlatPanelsHD), while 2020–2022 LG dropped DTS — [TechRadar](https://techradar.com/news/lgs-new-oled-tvs-will-get-an-audio-upgrade-to-please-home-theater-lovers), [Plex forum](https://forums.plex.tv/t/lg-webos-subtitle-without-transcoding/708908.md). Note that the UMS 2025 profile does not list DTS (possible conflict or profile lag).

**Sony**
- Sony X-series 2019+: MKV h265 with `aac|ac3|dts|eac3`, subs `ASS|SUBRIP`, `hdr:dolbyvision|hdr10|hlg`. MPEG-TS lists h264 only. `SeekByTime = true` — [UMS Sony-X-Series-TV-2019-and-later.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Sony-X-Series-TV-2019-and-later.conf)
- Sony Bravia XR: MKV h265 with DTS, 8/10-bit, `SendDLNAOrgFlags = false`, `DLNALocalizationRequired = true` — [UMS Sony-BraviaXR.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Sony-BraviaXR.conf)
- Sony support: SRT subtitles are "not supported by the DLNA server" path — [Sony support](https://www.sony.ca/en/electronics/support/audio-video-home-video/articles/00018587)

**Philips / Hisense / Roku**
- Philips Android TV: MKV h265 (8/10-bit) with `ac3|eac3|truehd`, max 60 Mbps, uses Samsung's `CaptionInfo.sec` subtitle header — [UMS Philips-AndroidTV.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Philips-AndroidTV.conf)
- Hisense K680 (old, about 2016): MKV h264 only, no HEVC listed — [UMS Hisense-K680.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Hisense-K680.conf)
- Roku TV 4K (as a DLNA client): MKV `h264|h265|vp9` with `ac3|eac3|dts|...`, 8/10-bit — [UMS Roku-TV-4K.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Roku-TV-4K.conf)

### Inferences
- For DV torrents: profile 8.1 (HDR10-compatible base layer) should fall back to HDR10 on Samsung and older LG. Profile 5 (IPTPQc2, no HDR10 base) would show wrong (green/purple) colours on any non-DV renderer. Profile 7 (dual layer, from Blu-ray remuxes) in MKV is generally not played as DV by TV apps. These follow from DV profile definitions and are not verified per TV here.
- Multiple audio tracks: the DMR chooses the track, and AVTransport has no standard "select audio track" action. Turbo cannot pick E-AC3 over TrueHD remotely unless it remuxes the stream to drop or reorder tracks. Samsung's "hide unsupported tracks" behaviour helps when an E-AC3 track exists.

### Gaps
- No per-model DV profile 5/7/8 test matrix over DLNA was found.
- Hisense VIDAA and TCL DMR codec support is undocumented (no modern UMS profiles).

## Subtitles via DLNA

### Takeaway
There is no standard. Samsung uses its own extension, a `CaptionInfo.sec` HTTP header plus `sec:CaptionInfoEx` in DIDL-Lite, also honoured by Philips. Other renderers use DIDL `res` entries with `text/srt` or the Twonky `pv:subtitleFileUri` attribute. All of it is model- and firmware-dependent. Embedded MKV text subtitles (SRT, ASS) generally render on Samsung, LG and Sony, but selecting a track is done with the TV remote, not through UPnP. **Burn-in or relying on embedded tracks are the only predictable paths.**

### Cited Findings
- Samsung TVs send `getCaptionInfo.sec: 1` in the HTTP HEAD/GET request. The server answers with a `CaptionInfo.sec: http://.../sub.srt` header, and the DIDL carries `<sec:CaptionInfoEx sec:type="srt">URL</sec:CaptionInfoEx>` — [GNOME bugzilla 606305](https://bugzilla.gnome.org/show_bug.cgi?id=606305) (2010, old but still used)
- The `sec` prefix requires `xmlns:sec="http://www.sec.co.kr/"` on the root DIDL element. Emby's malformed element failed, while Serviio's correct `sec:CaptionInfoEx sec:type="srt"` worked — [Emby bug thread](https://emby.media/community/topic/41721-bug-in-emby-dlna-server-when-serving-external-subtitles-to-samsung-smart-tv-dlna-client)
- Rygel supports "the two most common extensions, CaptionInfoEx from Samsung and PV from Twonky" — [rygel-list 2015](https://lists.gnome.org/archives/rygel-list/2015-January/msg00019.html)
- UMS forum: "DLNA doesn't have support for subtitles at all", so Samsung and Panasonic each built undocumented solutions. A 2015 Tizen TV showed subtitles with `UseClosedCaption = true` and no header. SRT files with Unix line endings failed while DOS (CRLF) endings worked — [UMS forum](https://www.universalmediaserver.com/forum/viewtopic.php?p=18196), [UMS forum](https://www.universalmediaserver.com/forum/viewtopic.php?p=14926)
- UMS still sets `SubtitleHttpHeader = CaptionInfo.sec` and `UseClosedCaption = true` for Samsung 2019+ and 2021+ — [UMS Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf)
- External SRT failures reported on Samsung: November 2025 BubbleUPnP group, Tizen smart monitor with no SRT while the same setup works on LG webOS — [BubbleUPnP group](https://groups.google.com/g/bubbleupnp/c/dGlpCa4N65I). A 2017 UE32M5502 report — [Samsung community](https://eu.community.samsung.com/t5/tv/external-subtitles-not-working-ue32m5502/m-p/913060/highlight/true). Two Tizen TVs, one works and one doesn't — [Plex forum](https://forums.plex.tv/t/two-tizen-samsung-tvs-one-works-with-subtitles-srt-one-doesnt/647868)
- Embedded VobSub in MKV over DLNA failing on a Samsung Q60D (Dec 2024) — [Samsung community](https://eu.community.samsung.com/t5/tv/dlna-streamed-mkv-contained-vobsub-subtitles-do-not-work-with/td-p/11250489)
- LG: embedded MKV subtitles positioned wrongly (top-left), while sidecar SRT displayed correctly — [Emby](https://emby.media/community/topic/145454-subtitles-in-upper-left-corner/page/4/). LG's manual recommends its SmartShare PC software for DLNA subtitles — [LG manual via manualslib](https://www.manualslib.com/manual/466897/Lg-60ph670v.html?page=135)
- BubbleUPnP gets SRT onto some Samsung J-series sets where servers alone failed — [Serviio forum](https://forum.serviio.org/viewtopic.php?p=101650)

### Inferences
- A practical Turbo strategy is to send everything at once: the `CaptionInfo.sec` response header on the video URL (when the TV sends `getCaptionInfo.sec`), `sec:CaptionInfoEx` plus a `<res protocolInfo="http-get:*:text/srt:*">` sidecar plus `pv:subtitleFileUri` in DIDL. Serve the SRT with CRLF line endings, UTF-8 (possibly with a BOM). Turbo can extract embedded text subtitles from the MKV with the engine. Image subtitles (PGS) would need burn-in, which means a transcode and loses HDR.
- Plex/Emby reports that "subtitles force a transcode on LG" are about server-side decisions, not the DMR itself.

### Gaps
- No official Samsung or LG documentation for DLNA subtitle extensions exists. No source confirmed whether 2022–2025 Tizen still honours `CaptionInfo.sec` in the push (SetAVTransportURI) case versus the browse case.

## Seeking, HTTP headers, Content-Length, slow sources, resume

### Takeaway
TVs seek either with HTTP Range (byte seek, `DLNA.ORG_OP=01`) or by sending AVTransport `Seek REL_TIME`. The player then maps time to a byte offset itself, which works for MKV/MP4 with a known full Content-Length. Torrent servers reporting the full file size is *correct and required*: TVs need Content-Length and 206 Range support to seek and to read the MKV cues/MP4 moov. The risks are the TV's read timeouts when a requested range isn't downloaded yet, and some Samsung firmware bugs on seek.

### Cited Findings
- `DLNA.ORG_OP` is two bits: first = time-seek (TimeSeekRange.dlna.org), second = byte range. `01` = byte seek only, `10` = time only, `11` = both, `00` = none — [Serviio forum](https://forum.serviio.org/viewtopic.php?p=14199). async-upnp-client defines RANGE = 0x01 and TIMESEEK = 0x10 — [async_upnp_client dlna.py](https://sources.debian.org/src/async-upnp-client/0.45.0-2/async_upnp_client/profiles/dlna.py)
- `DLNA.ORG_FLAGS=01700000000000000000000000000000` sets streaming transfer mode, background transfer mode, connection stalling and DLNA 1.5 flags. Byte seek is signalled by OP, not FLAGS — [Netgear community](https://community.netgear.com/discussions/readynas-use/error-714-at-dmr/909151), [Emby DlnaFlags enum](https://betadev.emby.media/reference/pluginapi/MediaBrowser.Model.Dlna.DlnaFlags.html)
- Servers return `contentFeatures.dlna.org` (protocolInfo 4th field) and `transferMode.dlna.org: Streaming`, which the DLNA spec requires — [Serviio forum](https://forum.serviio.org/viewtopic.php?p=97182), [GNOME bug 674736](https://bugzilla.gnome.org/show_bug.cgi?id=674736)
- Samsung requests with a Range header, and Serviio replies 206 with Content-Length and Content-Range — [Serviio forum](https://forum.serviio.org/viewtopic.php?p=97210)
- peerflix (torrent streamer) added DLNA headers for TV compatibility — [peerflix PR 242](https://www.github.com/mafintosh/peerflix/pull/242)
- UMS uses `SeekByTime = exclusive` with chunked transfer for LG 2020+, LG 2025+ and Samsung 2018 QLED (time seek for transcoded streams). Samsung 2019+ uses `SeekByTime = true` — [UMS LG-TV-2025+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/LG-TV-2025%2B.conf), [UMS Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf)
- When transcoding, seeking doesn't work normally because the file is generated on the fly — [UMS forum](https://www.universalmediaserver.com/forum/viewtopic.php?p=42175)
- A 2019 Samsung switches input when seeking in a Jellyfin DLNA stream (suspected TV firmware bug) — [Jellyfin forum](https://forum.jellyfin.org/t-dlna-stream-to-a-samsung-tv-fails-when-attempting-to-seek). "Samsung TV: seeking doesn't always work" — [UMS forum](https://universalmediaserver.com/forum/viewtopic.php?p=35403)
- Samsung: media above spec bitrate "can cause video or audio playback to stall" — [Samsung 2023 spec](https://developer.samsung.com/smarttv/develop/specifications/media-specifications/2023-tv-video-specifications.html)

### Inferences
- For Turbo: advertise `DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000`, the full Content-Length, Range/206, and `transferMode.dlna.org: Streaming`. Answering HEAD requests matters because Samsung probes with HEAD. When a range isn't downloaded yet, keep the connection open and trickle data (the engine already prioritises pieces) rather than erroring, since TVs drop to "unsupported file" on errors. Pre-fetch the MKV tail (cues) before SetAVTransportURI so the TV's first seek-index read is instant.
- Resume: issue `Seek REL_TIME` after `TransportState` reaches PLAYING. Many DMRs reject Seek in TRANSITIONING or STOPPED (UPnP error 701), so a retry loop is needed.
- Remuxing MKV to fragmented MP4/TS on the phone would break Content-Length and byte seek (UMS's "exclusive time seek + chunked" model). Keeping direct play is preferable.

### Gaps
- No measured TV HTTP read-timeout values (Samsung/LG) were found; these would need instrumentation. Behaviour of TimeSeekRange.dlna.org on push was not verified.

## Brand quirks, eventing, next-track

### Takeaway
Samsung needs a Samsung-specific DIDL (namespace, versioned object IDs, protocolInfo with DLNA.ORG_PN omitted or correct), and Sony wants no DLNA.ORG_FLAGS. Most control points poll GetPositionInfo/GetTransportInfo about once a second instead of relying on GENA, because eventing is unreliable across TVs.

### Cited Findings
- Samsung profiles set `NeedVersionedObjectId = true`, `TranscodeFastStart = true`, `UseClosedCaption = true` — [UMS Samsung-TV-2019+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2019%2B.conf). The 2018 QLED uses `PushMetadata = false` and `TranscodedVideoFileSize = 1000000` (a fake size for streams of unknown length) — [UMS Samsung-TV-2018-QLED.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Samsung-TV-2018-QLED.conf)
- Sony XR: `SendDLNAOrgFlags = false`, `DLNALocalizationRequired = true` — [UMS Sony-BraviaXR.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Sony-BraviaXR.conf)
- LG 2020+/2025+: `DisableUmsResume = true`, `MuxNonMod4Resolution = true` — [UMS LG-TV-2025+.conf](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/LG-TV-2025%2B.conf)
- BubbleUPnP's developer attributed a seek failure to a specific renderer and server combination — [Serviio forum](https://forum.serviio.org/viewtopic.php?p=97182)

### Inferences
- GENA vs polling: goupnp (Turbo's library) has no documented GENA subscription helper (see Libraries). Polling GetTransportInfo and GetPositionInfo at 1 Hz is the pragmatic choice. GENA would require an HTTP callback server on the phone, which is also blocked by some client-isolated Wi-Fi.
- SetNextAVTransportURI is optional in AVTransport:1 and inconsistently implemented. Not needed for single-movie playback; for episodes, fall back to a new SetAVTransportURI on STOPPED.

### Gaps
- No source found listing which TVs implement SetNextAVTransportURI or GENA LastChange reliably.

## Libraries and how existing apps do DLNA push

### Takeaway
Go: huin/goupnp (BSD-2-Clause), already in Turbo. Android/Java: jUPnP (CDDL-1.0, maintained fork of Cling). Cling (LGPL/CDDL) is unmaintained. BubbleUPnP, the reference DLNA push app, does **not** transcode video for DLNA renderers (only for Chromecast), so it relies on direct play. Turbo would be in the same position unless it remuxes.

### Cited Findings
- huin/goupnp: BSD-2-Clause. `dcps/av1` provides clients for MediaServer v1 and MediaRenderer v1 (AVTransport, RenderingControl, ConnectionManager). `v2alpha` is experimental. No GENA eventing API is advertised in the README — [github.com/huin/goupnp](https://github.com/huin/goupnp)
- jUPnP: CDDL-1.0, forked from pre-2.0 Cling, describes Cling as no longer maintained — [github.com/jupnp/jupnp](https://github.com/jupnp/jupnp)
- Cling: LGPL or CDDL at your option — [4thline/cling](https://awesome.ecosyste.ms/projects/github.com%2F4thline%2Fcling); UMS users moved to jUPnP — [UMS forum](https://universalmediaserver.com/forum/viewtopic.php?p=27240)
- BubbleUPnP (Nov 2025, developer reply): no video transcoding for DLNA renderers, since every TV differs and can't be tested; transcoding is for Chromecast — [BubbleUPnP group](https://groups.google.com/g/bubbleupnp/c/dGlpCa4N65I), [Feature request: DLNA video transcoding](https://groups.google.com/g/bubbleupnp/c/8dONdZAiJJ8)
- Jellyfin and Emby use per-device DLNA profiles that users edit (e.g. a Samsung profile to allow HEVC plus ASS without transcoding) — [Jellyfin forum](https://forum.jellyfin.org/t-new-user-quite-confused?pid=13670). Gerbera lists per-device quirks — [Gerbera supported devices](https://gerbera.readthedocs.io/en/latest/supported-devices.html)
- UMS's approach: match the renderer by UPnP modelName or user agent, then direct-play if the `Supported` line matches, otherwise transcode to the `TranscodeVideo` target (Samsung: MPEGTS-H264-AC3; LG: MPEGTS-H265-AC3) — [UMS renderers](https://github.com/UniversalMediaServer/UniversalMediaServer/tree/main/src/main/external-resources/renderers)

### Inferences
- Since the Go engine already uses goupnp, the Windows and Android apps can share one Go DLNA controller (gomobile) instead of adding jUPnP. A CDDL dependency would add licence friction, while BSD-2 is trivial.
- An audio-only remux (copy video, convert DTS/TrueHD to E-AC3 or AC3) on the phone is the highest-value transform for Samsung. Doing this on a Galaxy S25 needs ffmpeg (LGPL build) and loses byte-accurate Content-Length. It is a trade-off to measure, not a given.
- Web Video Caster and LocalCast behaviour could not be sourced (no docs found).

### Gaps
- No primary documentation found for Web Video Caster, LocalCast, VLC (VLC Android renders to Chromecast, not DLNA DMR push), Kodi (Kodi is a DMR itself) or Plex (Plex removed its DLNA player/cast features) DLNA push internals in this session.

## Discovery: SSDP, Android multicast lock, client isolation

### Takeaway
Discovery uses SSDP M-SEARCH to 239.255.255.250:1900 for `urn:schemas-upnp-org:device:MediaRenderer:1`. The TV must then fetch nothing from the phone except the media URL, but the phone must reach the TV's control URL and the TV must reach the phone's HTTP server. Guest/Airbnb Wi-Fi with client isolation or multicast filtering breaks both discovery and playback.

### Cited Findings
- LG manuals: "DLNA feature cannot be used with some access points that do not support multicast" — [LG manual via manualslib](https://www.manualslib.com/manual/441336/Lg-50la6200.html?page=114)
- goupnp performs SSDP discovery via its `ssdp` package and `goupnp.DiscoverDevices` — [huin/goupnp](https://github.com/huin/goupnp)

### Inferences
- On Android, receiving SSDP multicast responses generally requires holding a `WifiManager.MulticastLock` (Android drops multicast to save power). Unicast replies to M-SEARCH often arrive without it, but NOTIFY announcements do not. A Go engine inside the app still needs the Java side to acquire the lock. This comes from Android API knowledge and was not re-verified this session.
- Fallbacks for broken discovery: let the user enter the TV IP and fetch `http://TV:port/description.xml` directly (Samsung DMR is commonly on port 9197, LG on 1528/1990+ ranges; unverified), and remember renderers per Wi-Fi SSID.

### Gaps
- Real-world prevalence of client isolation on Airbnb networks is unmeasured. Samsung's first-connection "Allow" prompt on the TV, believed to appear in Device Connection Manager, was not verified.
