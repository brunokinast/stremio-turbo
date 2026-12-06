# Push the raw file first, remux second

Turbo should cast in three layers. **First, DLNA push of the untouched MKV** to the TV's built-in renderer. This reaches Samsung, LG, Sony, Philips and Vizio with no remux, so 4K HEVC, HDR10 and the embedded subtitles keep working, and the engine already has most of the code. **Second, Google Cast through Google's Default Media Receiver**, fed by a new engine mode that copies the video into HLS with fMP4 segments, converts only the DTS or TrueHD audio to E-AC-3, and extracts text subtitles to WebVTT. This adds Google TV sets, Chromecasts, LG 2022+ and 2026 Samsungs. **Third, a USB-C to HDMI cable** as the only path that works with no network. Phone hotspot is the network fallback. On rough estimates from mixed market data, DLNA plus Cast reaches about 85–90% of Brazilian TVs but only 55–65% of US TVs. The US gap is Roku and Fire TV, which no protocol reaches without something installed on the TV, and US Airbnb hosts are told to buy Roku TVs. AirPlay, Matter Casting, DIAL and the Samsung, LG and Roku vendor APIs cannot play an arbitrary URL with nothing installed, so they are not worth building now. Screen mirroring is capped at 1080p SDR. Before any of this ships, the owner must decide one thing: the engine binds to 127.0.0.1 because its API has no authentication, and a TV can only play a URL it can reach over the LAN.

## Coverage is decided by Samsung in Brazil and Roku in the US

The two markets the owner travels in look different. In Brazil, **Samsung alone reports more than 23–25 million active smart TVs** ([Samsung Ads Brazil](https://www.samsung.com/us/business/samsungads/life/brazil)). **Tizen, Android TV and webOS hold 72.4% of the Latin American installed base** ([Dataxis](https://dataxis.com/researches-highlights/1635294/hacia-los-193-millones-de-smart-tvs-el-mapa-de-la-television-conectada-en-america-latina/), figures from a search summary). Roku appears mainly on cheap Philco, AOC, Semp and TCL sets ([Promobit](https://www.promobit.com.br/blog/melhores-marcas-de-tv/)). In the US, **Roku led TV OS unit sales with 34% in 1Q25, ahead of Tizen at 22% and Fire TV and Vizio at 12% each** ([Omdia via summary](https://omdia.tech.informa.com/blogs/2025/july/the-smart-tv-os-shakeup-amazon-walmart-and-the-coming-age-of-shoppable-media)). Parks Associates measures usage at **Roku 28% and Tizen 23%** ([Parks](https://www.parksassociates.com/blogs/press-releases/roku-and-samsung-dominate-connected-tv-platforms)). Rentals tilt further toward Roku. Host guides call the **TCL 4-Series Roku TV "the most recommended smart TV among experienced vacation rental hosts"**, because Roku Guest Mode signs guests out at checkout ([Hello Guest Screen](https://helloguestscreen.com/blogs/best-smart-tv-vacation-rental/)). No survey of the TVs actually found in Airbnbs exists for either country.

The protocols split along brand lines. Google Cast is built into every Google TV and Android TV set and into Vizio. It reached **LG with webOS 24, and was backported to some 2022–23 models** ([9to5Google](https://9to5google.com/2024/10/14/lg-2023-tvs-google-cast-update/)). It is **on all 2026 Samsung TVs and rolling out to some 2023–25 models**; sources disagree on how many ([9to5Google, Apr 2026](https://9to5google.com/2026/04/02/google-cast-support-rolling-out-to-samsung-tvs-and-not-just-the-newest-ones/)). Most older Samsungs, which are the largest single group in Brazil, therefore have no Cast but do expose a DLNA renderer ("Samsung TV DMR"). UMS keeps renderer profiles for Samsung through the 2025 models, and for LG, Sony, Philips and Panasonic ([UMS renderers](https://github.com/UniversalMediaServer/UniversalMediaServer/tree/main/src/main/external-resources/renderers)). Roku is only a DLNA *client*: its Media Player pulls from servers, and users ask Roku to "advertise itself as a renderer" ([Roku support](https://support.roku.com/article/208754908), [Roku community](https://community.roku.com/t5/Suggest-a-Feature/Feature-Request-DLNA-casting/m-p/467983)). Fire TV has no native renderer.

The researchers combined the market shares into rough coverage estimates. These are judgements from mixed metrics, not measurements:

| Market | DLNA renderer | Google Cast | DLNA or Cast | Left uncovered |
|---|---|---|---|---|
| Brazil | ~70–80% | ~45–50% | **~85–90%** | Roku TVs, old Hisense/TCL |
| US | ~50–60% | ~25–35% (more with a Chromecast attached) | **~55–65%** | Roku (~30%), Fire TV (~12%) |

Two products cover the US gap: **LocalCast** and **Web Video Caster**. Both work with nothing installed on Chromecast and DLNA TVs, but they **install a receiver app for Roku and Fire TV** ([LocalCast FAQ](https://localcast.app/faq), [Web Video Caster receivers](https://www.webvideocaster.com/receivers)). The mature casters reached the same limit Turbo would hit.

## Every protocol except DLNA and Cast fails the "nothing installed" test

**AirPlay 2** is built into most Samsung, LG, Vizio and Sony TVs and many Roku TVs, but it is not a usable target from Android or Windows. pyatv, the open-source sender, supports URL playback only against Apple TV. An LG webOS TV returned **HTTP 404 on `/play`**, and the maintainer said the TV does not implement it ([pyatv](https://pyatv.dev/documentation/supported_features), [issue](https://lightrun.com/answers/postlund-pyatv-airplay-play_url-play-404-response)). Third-party receivers appear to implement only the authenticated AirPlay 2 path that iOS senders use. Even iOS senders fail with HLS to LG and Samsung TVs ([Bitmovin](https://community.bitmovin.com/t/ios-airplay-lg-samsung-tv-playing-m3u8-videos-via-airplay-is-not-supported-and-returns-error-code-2101-12927/3123)). No Android caster lists AirPlay to TVs.

The **vendor APIs launch apps; they do not play URLs.**

- **Samsung:** the WebSocket remote (ports 8001/8002) sends keys and launches apps by ID. App launch is reported broken on current firmware ([Samsung forum](https://forum.developer.samsung.com/t/issue-with-websocket-remote-control-on-samsung-tv-model-ua55du8300ulxl/40467)). Commercial "cast to Samsung" apps make users install a receiver from Smart Hub.
- **LG:** SSAP's `media.viewer/open` hangs at `WAITING_FOR_APP` ([webOS forum](https://forum.webostv.developer.lge.com/t/mediaplayer-api/18982)). Connect SDK (Apache 2.0) remains useful as reference code but shows a low release cadence ([Connect-SDK-Android-Core](https://github.com/ConnectSDK/Connect-SDK-Android-Core)).
- **Roku:** ECP has no official play-URL call. The unofficial "Play on Roku" input (`/input/15985`) was **reported broken around Roku OS 11.5** ([Roku community](https://community.roku.com/t5/Solving-playback-issues/OS-11-5-Roku-11-5-broke-Play-on-Roku-video-playback/td-p/827302/page/6)). Roku staff point to deep links into a channel that has been installed ([Roku forum](https://forum.developer.roku.com/t/roku-media-player-launch-parameters/8619)).

**DIAL** only launches an app that is already registered on the TV ([Samsung forum](https://forum.developer.samsung.com/t/how-to-use-dial-protocol-on-samsung-tizenos-tv/28278)). **Matter Casting** replaced Amazon's retired Fling SDK, but it sends commands to "your Fire TV app" on the player, and **Fire TV (Fire OS 7+) and Echo Show are the only shipping players** ([Amazon](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html), [TCL](https://support.tcl.com/en_US/what-is-matter-casting)). A sender also needs Device Attestation Credentials ([Matter Casting APIs](https://project-chip.github.io/connectedhomeip-doc/examples/tv-casting-app/APIs.html)).

**Screen mirroring** works almost everywhere. On Fire TV, for example, Miracast is still in Amazon's Fire OS 8 spec ([Amazon specs](https://developer.amazon.com/docs/device-specs/device-specifications-fire-tv-streaming-media-player.html)). It fails the quality bar, though. Since Android 14, Smart View on Galaxy phones is reported as a **pure screen mirror capped at 1080p with HDR unavailable** ([Samsung EU community](https://eu.community.samsung.com/t5/galaxy-s23-series/problema-smartview-e-bassa-qualit%C3%A0/m-p/12359662)). Surround audio would also be downmixed.

The **USB-C to HDMI cable** is the opposite case: it bypasses the network, isolation included. The S25 supports DeX and mirroring over HDMI, and Samsung's EE-HG950 adapter carries **4K at 60 Hz** ([Samsung](https://www.samsung.com/us/mobile/mobile-accessories/phones/usb-c-to-hdmi-adapter--black-ee-hg950dbegww)). Two things are uncertain. The default output is 1440p, and 4K needs Good Lock MultiStar or One UI 8's resolution picker ([SamMobile](https://www.sammobile.com/news/samsung-dex-enable-4k-resolution-guide/)); that toggle failed for one reviewer ([Android Authority](https://www.androidauthority.com/new-samsung-dex-not-good-enough-yet-3581067)). And **no source confirms or denies HDR10 output over the S25's DisplayPort Alt Mode.** The most promising design renders mpv directly on the external display through Android's Presentation API, rather than mirroring the phone screen, so the video can play at the display's native mode. Whether that works is the most valuable single test before the trip.

## Capability matrix: what survives each path

The table compares the protocols Turbo can drive with nothing installed on the TV, for a typical torrent: 4K HEVC Main10 MKV, HDR10 and/or Dolby Vision, E-AC-3 plus TrueHD or DTS, and embedded SRT or ASS subtitles.

| | DLNA push (raw MKV) | Google Cast, Default Receiver + fMP4 HLS remux | USB-C HDMI (app on external display) | Screen mirroring |
|---|---|---|---|---|
| **TVs reached** | Samsung, LG, Sony, Philips, Panasonic, Vizio; not Roku/Fire TV | Google/Android TV sets, Chromecast w/ Google TV, Google TV Streamer, LG 2022+, Samsung 2026 (+some 2023–25), Vizio | Any TV with HDMI | Almost any (Miracast/Smart View/Cast mirror) |
| **Container** | MKV direct on Samsung ([2023 spec](https://developer.samsung.com/smarttv/develop/specifications/media-specifications/2023-tv-video-specifications.html)), LG, Sony | MKV not listed; fMP4/HLS required. **HEVC not allowed in TS** ([Cast media](https://developers.google.com/cast/docs/media)) | Any (mpv decodes) | n/a |
| **4K HEVC Main10** | Yes on 2016+ Samsung, LG, Sony, Philips | Yes on CCwGTV/Streamer (L5.1); **no on Chromecast gen 1–3** | Depends on resolution unlock (1440p default) | No (1080p) |
| **HDR10** | Yes (TV decodes natively) | Device-capable, but **Cast docs list HDR only for Chromecast Ultra** | **Unknown** (test) | No |
| **Dolby Vision** | **Never on Samsung** (HDR10+ only, [TechRadar](https://techradar.com/televisions/samsung-is-being-weirdly-cagey-about-supporting-netflixs-big-hdr-upgrade-thats-basically-custom-made-for-its-tvs)); LG MKV DV only on 2025+ profile ([UMS LG 2025+](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/LG-TV-2025%2B.conf)); Sony 2019+ | Only profile 5/8 codec strings documented, in MP4; P7 not | Unknown | No |
| **E-AC-3 / AC-3** | Yes (safe audio) | Passthrough | PCM likely; passthrough untested | Stereo mix |
| **TrueHD / DTS** | **DTS dropped on Samsung** ("not supported since 2023 TV models running Tizen 7.0"); TrueHD unreliable; the TV picks the track | Not listed: must convert to E-AC-3/AC-3/AAC | mpv decodes to PCM | Downmixed |
| **Embedded text subs** | Usually render (SRT/ASS on Samsung, LG, Sony); chosen with TV remote; LG positioning bugs ([Emby](https://emby.media/community/topic/145454-subtitles-in-upper-left-corner/page/4/)) | Must extract to WebVTT sidecar, served with CORS | mpv renders all, including PGS | Burned in by the phone |
| **Image subs (PGS)** | Mostly unsupported | Unsupported; burn-in means a 4K transcode | Yes | Yes |
| **Seeking** | Byte Range or `Seek REL_TIME`; needs full Content-Length; Samsung seek bugs reported | VOD HLS playlist; seek past the remux point needs on-demand segments | Native (mpv) | Native on phone |
| **Resume** | `Seek` after PLAYING, with retry (error 701) | `currentTime` in LOAD | Native | Native |
| **Phone CPU** | None | Copy-remux plus audio encode (light, unmeasured) | Full decode on phone (thermals) | Full re-encode |
| **Start time** | Seconds once MKV head + cues are fetched | Seconds after the first GOP + segment (estimate) | Same as local play | Instant |

What the matrix shows: no single path carries everything. DLNA preserves HDR10 and subtitles but leaves the choice of audio track to the TV. If the torrent has only DTS or TrueHD, a Samsung plays it silently or refuses it, and **Samsung's player hides unsupported tracks** ([Samsung community](https://eu.community.samsung.com/t5/tv/problems-changing-audio-language-on-mkv-file-samsung-smart-tv/td-p/1658105/page/7)). Cast can carry everything except image subtitles, but only after a remux, and Google never documents HDR through a web receiver on current devices.

The practical rule, which falls out of Turbo's existing source race, is to **rank sources by castability when a cast target is active**. Prefer E-AC-3 audio, HDR10 or DV profile 8 over profile 7 or 5, and text subtitles over PGS. Then show the owner a notice explaining the choice, per the inform-on-automatic-decisions rule. **DV profile 5 shows wrong colours on any non-DV renderer**, and **profile 7 falls back to HDR10** at best; this follows from the profile definitions and has not been tested per TV.

## Build order, ranked by coverage per day of work

### 1. DLNA push of the raw stream (engine-first, mostly built)

The engine already contains most of this path. `engine/internal/api/casting.go` discovers MediaRenderers with **huin/goupnp (BSD-2-Clause)** and maps `load` to `SetAVTransportURI` + `Play` + `Seek(REL_TIME)`. It also implements `play`, `pause`, `stop`, `seek` and `status` (`GetPositionInfo`). It is off by default (`RIVULET_ENABLE_DLNA`), and its `subtitles` command is "acknowledged only". The stream handler in `engine/internal/api/api.go` already sends `transferMode.dlna.org: Streaming`, `contentFeatures.dlna.org: DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=0170…`, `Accept-Ranges`, and a `CaptionInfo.sec` header when `?subtitles=` is given. These match the values the research recommends ([Serviio forum](https://forum.serviio.org/viewtopic.php?p=14199), [GNOME bug 606305](https://bugzilla.gnome.org/show_bug.cgi?id=606305)). Stremio dropped DLNA in v4.5 because it tried to convert every format for every TV ([Ivshti gist](https://gist.github.com/Ivshti/12bebc0ae07c38804229fe7c291c7344)). BubbleUPnP still refuses DLNA video transcoding ([BubbleUPnP group](https://groups.google.com/g/bubbleupnp/c/8dONdZAiJJ8)). Turbo avoids that trap by doing what BubbleUPnP does: send the original and pick sources that fit.

Most of the remaining work lives in the **engine**:

- Write a Samsung-correct DIDL-Lite: the `xmlns:sec` namespace, `sec:CaptionInfoEx sec:type="srt"`, a `text/srt` `<res>`, and Twonky's `pv:subtitleFileUri` ([Emby bug](https://emby.media/community/topic/41721-bug-in-emby-dlna-server-when-serving-external-subtitles-to-samsung-smart-tv-dlna-client), [rygel-list](https://lists.gnome.org/archives/rygel-list/2015-January/msg00019.html)).
- Serve extracted SRT with CRLF line endings ([UMS forum](https://www.universalmediaserver.com/forum/viewtopic.php?p=14926)).
- Answer HEAD requests.
- Prefetch the MKV tail (the cues) before `SetAVTransportURI`.
- Hold an unready range open and trickle data instead of returning an error.
- Retry the resume `Seek` until the transport reaches PLAYING.
- Poll status at 1 Hz, because GENA eventing is unreliable and goupnp has no GENA helper.

The **UI** reaches the TV through `ui/src/player/target.ts` as a new target, and reports position into the engine's player session the way mpv does. The **apps** only hold Android's `WifiManager.MulticastLock` and pass in the Wi-Fi IP. Windows needs no app changes. No jUPnP (CDDL-1.0, [jUPnP](https://github.com/jupnp/jupnp)) and no Connect SDK are needed.

### 2. Google Cast via the Default Media Receiver (engine remux, engine or app sender)

Stremio's existing Cast path cannot be reused. The Turbo UI casts to Stremio's hosted Custom receiver `1634F54B` over `urn:x-cast:com.stremio`. It forces `forceTranscoding: forceTranscoding || casting` (`ui/src/routes/Player/Player.js:611-622`). Its `window.cast` sender exists only in desktop Chrome, not in WebView or WebView2. The receiver has an open "HEVC streams are broken" issue ([stremio-chromecast-receiver](https://github.com/Stremio/stremio-chromecast-receiver/issues)). Turbo should bypass it and load the **Default Media Receiver (CC1AD845)**, which needs no registration ([Google](https://developers.google.com/cast/docs/web_receiver)). A Custom receiver is a poor fit for travel. Until published, it runs only on devices registered by serial number, which takes about 15 minutes and a reboot ([Cast registration](https://developers.google.com/cast/docs/registration)). It must also be served over HTTPS, so it risks blocking `http://192.168.x.x` media as mixed content ([MDN](https://developer.mozilla.org/Security/MixedContent)). The cost of the Default receiver is that **it cannot switch audio tracks** ([Google](https://developers.google.com/cast/docs/web_sender/advanced)), so the remux must carry exactly the one wanted audio track.

The **engine** needs a new remux-only HLS mode. Today `/hlsv2` (`engine/internal/media/hls.go`) writes **MPEG-TS segments** and encodes video to H.264 (libx264 or hardware), which is wrong for Cast HEVC on both counts. The new mode copies the video and tags it `hvc1`. It converts audio to E-AC-3 only when the source is TrueHD or DTS, writes fMP4 segments under a full VOD playlist cut at keyframes, and exposes text subtitles as WebVTT. That last part reuses the engine's existing subtitle extraction (`-f webvtt` already appears in `hls.go`). Every response must send CORS headers allowing `Range`, `Content-Type` and `Accept-Encoding`. Stremio's own server shows the pitfall to avoid: **a 6 s target with a 12 s hard bound threw "Video segment duration cannot be bounded" on x265's ~10.4 s GOPs, silently fell back to a full transcode, and burned 150% CPU** ([stremio-bugs #2994](https://github.com/Stremio/stremio-bugs/issues/2994)). Segments must follow the source's keyframes, and the mode must **never** fall back to a 4K video encode on a phone. It should fail visibly instead. Jellyfin and LocalCast use the same remux pattern ([Jellyfin](https://forum.jellyfin.org/t-why-remuxing), [LocalCast FAQ](https://localcast.app/faq)), and Jellyfin found that fMP4-HLS is what restored DV on an LG C1 ([Jellyfin forum](https://forum.jellyfin.org/t-solved-problem-dolby-vision-after-update)).

**Android has no ffmpeg today.** The engine runs `ffmpeg` from PATH, and the APK ships none. FFmpegKit's binaries were pulled in 2025, and FFmpegKitNext is source-only ([arthenica](https://raw.githubusercontent.com/arthenica/ffmpeg-kit/main/README.md), [FFmpegKitNext](https://raw.githubusercontent.com/arthenica/ffmpeg-kit-next/main/README.md)). The clean path is an **LGPL ffmpeg executable built for arm64 with 16 KB pages**, packaged in `jniLibs` and pointed to by an engine env var. Remux plus the native E-AC-3 encoder and the TrueHD and DTS decoders need no GPL parts. Media3 Transformer can transmux DV profile 8 into fMP4 ([Media3](https://developer.android.com/media/media3/transformer/supported-formats)), but it is file-oriented. It cannot decode TrueHD or DTS on most phones, and it would split the logic across two platforms.

The **sender** has two options:

| | Option A: engine-side Go sender | Option B: Android Cast SDK |
|---|---|---|
| What it is | **vishen/go-chromecast (Apache-2.0)**: CASTV2 on port 8009, mDNS discovery ([repo](https://github.com/vishen/go-chromecast)) | `play-services-cast-framework` or Media3 `RemoteCastPlayer` ([Media3 Cast](https://developer.android.com/media/media3/cast)), bridged from the WebView |
| Coverage | One implementation for Windows and Android | Android only |
| Licence and terms | Apache-2.0; sender libraries are widely used. Google's terms bar circumventing registration, which the Default receiver does not require ([terms](https://developers.google.com/cast/docs/terms)) | Proprietary SDK; requires the official Cast button and design checklist |
| Fits project rules | Yes (thin apps) | Puts product logic in the app |
| Main risk | mDNS from Go on Android is blocked by netlink restrictions, the same problem the roadmap found for UPnP | None identified for the S25 |

Option A fits the thin-apps rule. Its fix for Android is that the app discovers with `NsdManager` and hands addresses to the engine through the bridge, behind a capability flag. Option B is the fallback.

### 3. Network and cable fallbacks (app and UI)

Client isolation breaks every LAN protocol at once. Google's own Cast troubleshooting begins with "Disable AP isolation" ([Google](https://support.google.com/chromecast/answer/3213084?hl=en)). LocalCast lists isolation, guest networks and VPNs as its top failure ([LocalCast FAQ](https://localcast.app/faq)). The UI should diagnose the failure instead of saying "no devices":

- If discovery fails but unicast works, probe a TV IP the user typed or remembered: 8008/8009 for Cast, the DLNA description URL, 8060 for Roku.
- If nothing is reachable, offer the S25 hotspot. Turbo keeps downloading over the rental Wi-Fi with Wi-Fi sharing, or over mobile data, while the TV joins the phone's private network.
- Finally, offer the HDMI cable.

On a hotspot, the TV's stream never touches the carrier, because only the phone's own torrent traffic is WAN data. Brazilian mobile plans are mostly capped at tens of GB, so a 50–80 GB remux over cellular is unrealistic. The roadmap already names the cable as the "if late" backup.

### Not now

Roku and Fire TV need a Turbo receiver app (a Roku channel, or a Fire OS build of the Android app reached by Matter Casting or DIAL). That breaks the nothing-installed goal and is a separate project. One cheap probe is worth running first. Roku Media Player *pulls* from DLNA servers, and UMS's Roku TV 4K profile lists **MKV with h265 and ac3/eac3/dts** ([UMS Roku-TV-4K](https://github.com/UniversalMediaServer/UniversalMediaServer/blob/main/src/main/external-resources/renderers/Roku-TV-4K.conf)). A minimal DLNA *MediaServer* in the engine, exposing only the current stream, could therefore reach US Roku TVs, if Roku Media Player is present or can be added on a guest TV. goupnp is a control-point library, so this server would be new engine code. AirPlay, Matter, DIAL and the Samsung, LG and Roku vendor APIs stay out.

## The 127.0.0.1 bind is the first decision, not a detail

`apps/contract/engine-defaults.json` sets `BIND_ADDRESS=127.0.0.1` because "the API is unauthenticated: loopback only", and the project rules repeat "Bind services to 127.0.0.1". Every casting path except HDMI needs the TV to fetch media from the phone or PC over the LAN, so this is the owner's call. The narrowest option keeps the API on loopback. It adds a **second, media-only listener on the Wi-Fi address**, opened only while a cast session is active. That listener serves just the stream, the HLS segments and the subtitle files for that session, under an unguessable per-session path token, because TVs cannot send auth headers. It carries the DLNA and CORS headers. On Android, the app supplies the Wi-Fi IP, because Go's `net.Interfaces` is blocked there. Windows Firewall will prompt on first use.

Other constraints shape the work. The Cast Web Sender SDK does not exist in WebView, so the UI's Chromecast service cannot simply be enabled. Cast and DLNA targets must come in behind `target.ts` with a bridge capability flag, and the forced transcode at `Player.js:611` must not apply to them. Bandwidth matters as well. 4K remuxes need about **80–100 Mbps at peaks**, and many Samsungs have **100 Mbit Ethernet** ([Pocket-lint](https://www.pocket-lint.com/ethernet-port-tv-not-fast-not-worth-it/)), so Wi-Fi is often faster than the cable. When the phone downloads and serves on the same 5 GHz channel, airtime roughly halves. The roadmap already measured the S25 at **2–3.5 MB/s against the PC's 8–11 MB/s**, which is below a remux's bitrate. For remuxes, the cast flow should lean on download-ahead (or a full download before play) rather than live streaming from the swarm.

## Tests to run on real devices before the trip

These tests decide the open questions. Each one names what to measure and which decision depends on it.

| # | Test | Measure | Decides |
|---|---|---|---|
| 1 | S25 + EE-HG950 (or HDMI 2.0 adapter) to a 4K HDR TV; play 4K HDR10 and DV P8 in mpv on the external display (Presentation API), then in plain mirroring | TV info overlay: resolution, refresh, HDR10/DV flag; audio format at the TV | Whether HDMI is a true 4K HDR fallback or a 1080p/1440p SDR one |
| 2 | DLNA push of a raw 4K HDR10 MKV (E-AC-3 + TrueHD, SRT) to a 2019+ Samsung and a 2022+ LG with the existing `/casting` API over a LAN listener | Click-to-first-frame; HDR badge; which audio track plays; SRT shown; Samsung "Allow" prompt | Whether DLNA ships as-is; audio-track ranking rule |
| 3 | Same as 2, then seek 30 min ahead into undownloaded pieces | Seconds to resume; TV error or wait; TV HTTP read timeout (engine log of open connections) | Trickle-vs-error behaviour; prefetch window |
| 4 | Samsung subtitle delivery: `CaptionInfo.sec` header vs `sec:CaptionInfoEx` DIDL vs embedded track, CRLF vs LF | Which renders on 2019–2025 Tizen in push mode | DIDL template |
| 5 | Resume: `load` with `time` on Samsung and LG | Whether `Seek` lands, number of 701 retries | Resume retry loop |
| 6 | Cast Default Receiver with the *unchanged* MKV URL to a CCwGTV/Google TV/LG 2024 | Plays or errors; HDR; audio | Whether some targets can skip the remux |
| 7 | Cast Default Receiver with remuxed fMP4 HLS (copy HEVC Main10, `hvc1`, E-AC-3, WebVTT sidecar) | Start time; HDR10 on the TV overlay; DV P8 as DV or HDR10; subtitle timing; seek | The Cast build's viability and HDR claim |
| 8 | ffmpeg copy-remux on the S25 of a 4K HEVC MKV with TrueHD 7.1 → E-AC-3 5.1 | Time to first segment; CPU %; battery/thermals over 30 min | Whether phone-side remux meets "seconds"; audio encode cost |
| 9 | go-chromecast mDNS discovery inside the Android engine vs `NsdManager` in the app | Devices found; MulticastLock needed | Sender placement (engine vs app) |
| 10 | goupnp SSDP discovery from the Android engine process | Renderers found with and without MulticastLock | Whether DLNA discovery needs an app-side helper |
| 11 | iperf3 / HTTP pull from the S25 to a Samsung and an LG on 5 GHz, phone simultaneously downloading on the same AP; repeat on the S25 hotspot with Wi-Fi sharing | Sustained Mbps to the TV; stalls on an 80 Mbps remux | Whether remuxes need download-ahead; hotspot viability |
| 12 | Isolation drill: guest SSID on a home router | Discovery result, unicast reachability, diagnostic message shown | Fallback UX copy and flow |
| 13 | Roku TV: Roku Media Player present on a fresh guest TV? Pull a 4K HEVC MKV from a minimal engine DLNA server; also ECP `/input/15985` | Plays, HDR, audio; whether "Play on Roku" still works on Roku OS 13–15 | Whether a US Roku path exists with nothing installed |
| 14 | DV profile 7 and 5 sources on Samsung (DLNA) and Google TV (Cast) | Colours correct / HDR10 fallback / green-purple | Source-ranking rule for DV |

## Conclusion

Stremio and BubbleUPnP both concluded that "DLNA is too varied to support", and both were reacting to the problem of *converting* everything for every TV, not to DLNA itself. Turbo has two things those apps did not use. Its engine already sends the DLNA headers and does the AVTransport control, and its source race can pick a torrent the TV will play. So the cheapest route to the most TVs is to push the original file and let the race prefer E-AC-3, HDR10 or DV profile 8, and text subtitles. That route avoids the remux pipeline that Stremio's Cast path, VLC and Ace Stream show to be the source of most failures.

Cast remains necessary for Google TV sets and Chromecasts, but its HDR promise is undocumented until test 7 settles it. Test 1, the HDMI cable, could make all of this moot on a bad network. Roku-heavy US rentals remain an unsolved problem: no app on the market solves it without installing something on the TV. The trip itself is the cheapest way to learn how big that gap really is.
