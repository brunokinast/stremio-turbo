# Google Cast for playing Turbo's local torrent stream on a TV

Research date: 2026-12-06. Sources are Google developer docs (pages undated, read Dec 2026), Google Store and support pages, forum threads (mostly 2019 to 2025), and the Turbo repo itself (`ui/`, the stremio-web fork, and `ui/node_modules/@stremio/stremio-video`). Older or second-hand items are marked as such.

## 1. Which devices have Cast built in, and how many TVs that reaches

### Takeaway
Cast is built into every Chromecast, the Google TV Streamer, and every Android TV / Google TV set (Sony, TCL, Hisense, Philips and others). LG webOS has had it since 2024. Samsung added it to all 2026 consumer TVs and rolled it out to some 2023 to 2025 models. So in late 2026 Cast reaches most TVs sold in recent years, but older Samsung and LG sets in rentals may still lack it. I found no reliable figure for the share of TVs.

### Cited Findings
- Google renamed "Chromecast built-in" back to "Google Cast" in 2024. Retail listings still use both names. The Google TV OS ships on Sony, Hisense and TCL TVs. Philips Google TV models list Chromecast built-in / Google Cast. — [Tom's Guide best Google TVs 2026](https://www.tomsguide.com/best-picks/best-tvs-with-chromecast); [Philips US](https://www.usa.philips.com/c-m-so/tv/smart-tv/all)
- LG announced Chromecast built-in for webOS TVs at the start of 2024. — [gagadget roundup](https://gagadget.com/en/729186-tvs-with-built-in-chromecast-under-500/) (second-hand)
- Samsung: Google Cast first appeared on Samsung's commercial and hotel displays. It is now rolling out to select 2023, 2024 and 2025 consumer models, and all 2026 Samsung TVs appear to support it. — [9to5Google, Apr 2026](https://9to5google.com/2026/04/02/google-cast-support-rolling-out-to-samsung-tvs-and-not-just-the-newest-ones/); [TechRadar](https://www.techradar.com/televisions/the-chromecast-may-be-dead-but-samsung-is-rolling-out-google-cast-support-to-its-tv-line-ups-for-free); [SamMobile, Mar 2026](https://www.sammobile.com/news/samsung-tvs-launched-2026-feature-google-cast/). The sources disagree on how far the rollout to older models goes.
- Google TV Streamer (4K, 2024): 4K HDR at 60 fps with Dolby Vision, HDR10, HDR10+ and HLG; audio in Dolby Digital, Dolby Digital Plus and Dolby Atmos; 4 GB RAM; Wi-Fi 802.11ac; gigabit Ethernet; HDMI 2.1. — [Google Store specs](https://store.google.com/us/product/google_tv_streamer_specs?hl=en-US); [Google support](https://support.google.com/googletv/answer/15273676?hl=en)
- Google's support comparison table lists older Chromecast models as "Dolby-encoded audio (HDMI passthrough)" only, while the Streamer gets Dolby Atmos. — [Google support](https://support.google.com/chromecast/answer/15273676) (as summarized by search)

### Inferences
- In an Airbnb, the TV is likely to be a Google TV set, a recent LG, or a 2026 Samsung, or to have a Chromecast attached. Older Samsung and LG sets without Cast still need DLNA or their own apps.
- Vizio SmartCast: I found no current source in this pass. It is widely known that SmartCast TVs had Chromecast built-in, but this is not verified here.

### Gaps
- No reliable market-share figure for Cast-capable TVs, globally or in Brazil.
- Which of these TVs run the Cast receiver with the same codec support as a Chromecast with Google TV is not documented. Each TV's own SoC decides.

## 2. Receivers (Default, Styled, Custom/CAF) and media support per device

### Takeaway
On Google's official Cast media page, **MKV is not listed as a container** (listed: MP2T, MP3, MP4, OGG, WAV, WebM). HEVC Main10 4K60 is listed for Chromecast with Google TV and Google TV Streamer, but the page lists **HDR (Dolby Vision, HDR10) only for Chromecast Ultra**. The Google Store says the Streamer outputs DV, HDR10, HDR10+ and HLG. AC-3 and E-AC-3 are passthrough only. **DTS and TrueHD are not listed at all.** The Default and Styled receivers handle only text tracks; switching audio tracks needs a Custom receiver.

### Cited Findings
- **Containers:** MP2T, MP3, MP4, OGG, WAV, WebM. MKV is not mentioned. "HEVC is not supported on Transport Stream containers." Receivers can test support at runtime with `CastReceiverContext.canDisplayType()`. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- **Video codecs per device** — [Google Cast supported media](https://developers.google.com/cast/docs/media):
  - Chromecast 1st and 2nd gen: H.264 High up to level 4.1 (720p60 or 1080p30); VP8.
  - Chromecast 3rd gen: H.264 up to level 4.2 (1080p60); VP8.
  - Chromecast Ultra: H.264 level 4.2; HEVC Main/Main10 up to level 5.1 (4K60); VP9 Profile 0/2 up to level 5.1; **HDR: Dolby Vision and HDR10**.
  - Chromecast with Google TV (a single entry; 4K and HD models are not split): H.264 up to level 5.1 (4K30); HEVC Main/Main10 up to level 5.1 (4K60); VP9 Profile 2 4K60; no HDR listed.
  - Google TV Streamer: H.264 up to level 5.2 (4K60); HEVC Main/Main10 up to level 5.1; VP9 Profile 2; **AV1 Main up to level 5.1 (4K60)**; no HDR listed on this page.
  - Nest Hub / Hub Max: 720p H.264 and VP9 only.
- **Conflict:** the Cast media page lists no HDR for the Streamer, but the [Google Store](https://store.google.com/us/product/google_tv_streamer_specs?hl=en-US) lists DV, HDR10, HDR10+ and HLG for the device. The device can output HDR; whether the Cast web receiver passes HDR through is not stated. Localized copies of the media page include Dolby Vision codec strings `dvhe.05.06` and `dvhe.05.07` (profile 5 only). — [Cast media page, hi](https://developers.google.com/cast/docs/media?hl=hi) (search snippet; device section unclear)
- **Audio:** passthrough codecs are AC-3, E-AC-3, MPEG-H and Dolby Atmos. The Web Receiver SDK supports AC-3 passthrough. Atmos support is checked with `cast.framework.system.DeviceCapabilities.IS_DOLBY_ATMOS_SUPPORTED`. The Streamer supports Dolby Atmos "(no passthrough)". MIME examples: `audio/mp4; codecs="ac-3"` and `"ec-3"`. Decoded audio codecs include HE/LC-AAC, MP3, Opus, Vorbis, FLAC and WAV. **DTS and TrueHD do not appear.** — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- **Streaming protocols:** progressive download ("without adaptive switching"), HLS (AES-128, SAMPLE-AES, Widevine), DASH (Widevine L1), SmoothStreaming. "Adaptive protocols require CORS." — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- **Default Media Receiver:** uses a built-in app ID (`chrome.cast.media.DEFAULT_MEDIA_RECEIVER_APP_ID`, CC1AD845) and "does not require you to register with the Google Cast SDK Developer Console". Its UI cannot be customized. **Styled Media Receiver:** registered, with styling through a CSS URL. **Custom Web Receiver:** a hosted HTML5 app built on CAF, needed for DRM, custom business logic or custom messages. — [Choose a Web Receiver](https://developers.google.com/cast/docs/web_receiver)
- "To work with the audio and video tracks, you must develop a Custom Receiver." The Styled and Default Media Receivers support text tracks only. — [Web sender advanced](https://developers.google.com/cast/docs/web_sender/advanced)
- **MKV in practice (user reports, not Google docs):**
  - Chromecast plays only some codecs inside MKV, and Jellyfin remuxes HEVC MKV for Chromecast. — [Jellyfin forum "why remuxing"](https://forum.jellyfin.org/t-why-remuxing)
  - "there's some cases where MKV works, but most of the time you can assume they won't". — [Yatse community](https://community.yatse.tv/t/mkv-files-not-casting-on-chromecast/955) (old)
  - A Plex user on Chromecast with Google TV reports that HEVC MKV direct-plays only for 8-bit content, while 10-bit needs transcoding. A 2022 Plex log shows a 4K HEVC MKV being transcoded. — [Plex forum, CCwGTV HEVC 4K](https://forums.plex.tv/t/chromecast-with-google-tv-official-plex-app-cant-play-h265-hevc-4k-content/792158)
  - Note that Plex and Jellyfin decide this with their own server-side profiles; their choices do not prove what the receiver can do.
- **Stremio's own capability table** (in the Turbo repo) assumes a Cast receiver (`window.cast`) can play the `matroska,webm` container and H.264. HEVC is deliberately left out ("chrome only has partial support for h265/hvec"). Max audio channels is forced to 2 on Cast. — `ui\node_modules\@stremio\stremio-video\src\mediaCapabilities.js`
- High-bitrate files: Chromecast "can only handle about 10-11mbps tops" (Emby moderator, old, probably about older Chromecasts). — [Emby forum](https://emby.media/community/topic/43723-chromecast-not-direct-playing)

### Inferences
- An MKV, HEVC Main10 HDR file sent to the Default Media Receiver is unsupported by the docs, and real-world reports are mixed. It cannot be relied on. The safe input for the receiver is fMP4 or HLS with fMP4 segments (HEVC is not allowed in TS) carrying HEVC Main10.
- HDR10 inside fMP4/HLS on a CCwGTV 4K, a Streamer or a Google TV TV likely works because the hardware supports it, but Google's Cast docs do not promise it. Dolby Vision profile 7 (UHD Blu-ray remuxes) and profile 8 are not in the documented codec strings. Test on the device with `canDisplayType('video/mp4; codecs="hvc1.2.4.L153.B0"', ..., eotf)` or the equivalent, using a Custom receiver.
- Audio: E-AC-3 and AC-3 can pass through. TrueHD and DTS must be transcoded (to E-AC-3, AC-3 or AAC). The Default receiver cannot switch audio tracks, so pick or remux the single wanted track.
- An unsupported audio track will most likely cause a load or decode error or silent playback (not documented; forum evidence shows servers transcode audio to avoid this — [Plex](https://forums.plex.tv/t/why-is-my-plex-transcoding-to-play-on-chromecast/223264)).

### Gaps
- No official statement on HDR output through Cast web receivers on CCwGTV, the Streamer or Google TV TVs.
- No official per-device statement on MKV demuxing. The Cast receiver is Chromium-based, and Chromium's MKV support is limited; the behaviour on a given TV SoC is unknown.
- No test data found for Dolby Vision profile 7 or 8 over Cast.

## 3. Subtitles

### Takeaway
Cast officially renders only TTML, WebVTT and CEA-608/708. Text tracks are side-loaded by URL, must be served with CORS, and can be styled with `TextTrackStyle`. Embedded MKV subtitles (SRT, ASS, PGS) are not rendered by the Default receiver. They must be extracted and converted to WebVTT on the phone (text formats), or burned in (PGS, ASS styling).

### Cited Findings
- Subtitle formats: TTML, WebVTT, CEA-608/708. "Subtitle resources must implement CORS." — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- A text track is a `Track` of type `TEXT` with `trackContentId` (URL) and `trackContentType: 'text/vtt'`. It is activated through `activeTrackIds` in the load request or later with `EditTracksInfoRequest`. Styling covers foreground and background colour and opacity, edge type and colour, font scale, family and style. "even simple mp4 media streams require CORS if they include Tracks". The CORS headers to allow are `Content-Type`, `Accept-Encoding` and `Range`. — [Web sender advanced](https://developers.google.com/cast/docs/web_sender/advanced)
- go-chromecast accepts WebVTT, SRT, ASS or subtitles embedded in the video (it converts them), with an option to pick the track. — [vishen/go-chromecast](https://github.com/vishen/go-chromecast)

### Inferences
- Turbo can extract an embedded text subtitle track with ffmpeg (`-map 0:s:N -f webvtt`), or reuse whatever subtitle extraction the engine already has, then serve it at `/subs/<id>.vtt` with CORS. The text arrives instantly for SRT; for ASS, styling is lost. PGS needs OCR or burn-in, and burn-in forces a video transcode, which is not realistic for 4K on a phone.

### Gaps
- Whether in-band subtitles in HLS (WebVTT renditions) are picked up automatically by the Default receiver was not confirmed in this pass.

## 4. Seeking, start position, HTTP headers, CORS, http vs https

### Takeaway
Progressive HTTP playback supports seeking through Range requests, and the load request takes a start time (`currentTime`). CORS is required for HLS/DASH, for subtitles, and for any media that has tracks. A Custom receiver must be hosted on HTTPS once published, and an HTTPS receiver page fetching `http://192.168.x.x` media risks mixed-content blocking. The Default receiver commonly plays LAN http URLs (go-chromecast and VLC both work this way).

### Cited Findings
- "Google Cast fully supports CORS". Streaming protocols fetch with XHR, so the content server's CORS headers decide. — [Web Receiver basic](https://developers.google.com/cast/docs/web_receiver/basic)
- "Published Web Receiver apps must be hosted on TLS-capable servers." — [Web Receiver basic](https://developers.google.com/cast/docs/web_receiver/basic). Receiver URLs must use HTTPS when published; HTTP is allowed only during development. — [Cast registration](https://developers.google.com/cast/docs/registration)
- CORS headers for media with tracks: allow `Content-Type`, `Accept-Encoding`, `Range`. The page says wildcard `*` origins should not be used for protected content. — [Web sender advanced](https://developers.google.com/cast/docs/web_sender/advanced)
- Mixed content: browsers auto-upgrade http audio and video to https, but block the request if the host is an IP address. — [MDN Mixed content](https://developer.mozilla.org/Security/MixedContent). A developer with an HTTPS-hosted custom receiver hit mixed-content and secure-context errors loading an http video. — [StackOverflow archive](https://kiwix.lema.org/stackoverflow.com_en_all_2023-11/questions/34063841/mixed-content-blocking-in-chrome-cast-receiver-app). Emby users report http LAN casting failing with their hosted receiver. — [Emby forum](https://emby.media/community/topic/53095-cant-stream-to-chromecast)
- go-chromecast plays local files by starting its own HTTP server and pointing the device at it, with `seek` and `seek-to` commands. — [vishen/go-chromecast](https://github.com/vishen/go-chromecast)

### Inferences
- The Range support the Go engine already has for mpv is enough for progressive seeking. Seeking far ahead triggers torrent piece prioritisation, the same as with mpv today.
- If Turbo writes a Custom receiver, plain-HTTP LAN media may be blocked. Ways around this: (a) use the Default or Styled receiver, whose Google-hosted page is known to play http LAN URLs in practice; (b) serve HTTPS from the phone with a certificate for a real hostname that resolves to the LAN IP (as Stremio does with its `*.strem.io` local certificate setup; Plex does the same with `plex.direct`). Option (b) was not verified for Stremio in this pass.
- Resume: send `currentTime` = the saved library offset in the load request. For HLS with remuxing, the playlist must cover the whole duration (VOD playlist) so the receiver can seek.

### Gaps
- Not verified: the exact `currentTime` field docs (the CAF `LoadRequestData.currentTime` is in Google's reference docs but was not fetched here); whether Default receiver progressive playback needs CORS when no tracks are attached (the docs imply not).

## 5. Stremio's own receiver and casting path

### Takeaway
Stremio Web casts to its own Custom receiver (app ID `1634F54B`). The sender does not send a standard LOAD; it proxies every player action as JSON over the custom namespace `urn:x-cast:com.stremio`. The receiver runs Stremio's video stack, which **always forces transcoding when casting** (`forceTranscoding: forceTranscoding || casting`) and fetches HLS from the streaming server's `/hlsv2/<id>/master.m3u8`. Stremio desktop dropped DLNA "cast to TV" in v4.5.

### Cited Findings
- `CHROMECAST_RECEIVER_APP_ID = '1634F54B'` — `ui\src\common\CONSTANTS.js:3`; also [Mintlify stremio-web docs](https://www.mintlify.com/stremio/stremio-web/reference/services/chromecast)
- `MESSAGE_NAMESPACE = 'urn:x-cast:com.stremio'`; messages are split into 20,000-character chunks. — `ui\src\services\Chromecast\ChromecastTransport.js`
- The player load in the Turbo UI passes `forceTranscoding: forceTranscoding || casting`, `maxAudioChannels: settings.surroundSound ? 32 : 2`, and, when casting, `streamingServerURL: streamingServer.baseUrl` (instead of the selected transport URL). — `ui\src\routes\Player\Player.js:611-622`
- ChromecastSenderVideo only forwards `observeProp`, `setProp` and `command` actions and re-emits receiver events; subtitles, including `addExtraSubtitlesTracks`, are handled on the receiver. — [stremio-video ChromecastSenderVideo.js](https://github.com/Stremio/stremio-video/blob/master/src/ChromecastSenderVideo/ChromecastSenderVideo.js)
- How withStreamingServer decides between direct play and HLS:
  - It probes `/hlsv2/probe?mediaURL=...`, then requires a supported container and codecs, audio channels ≤ max, and **no embedded subtitles and fewer than two supported audio tracks**. Otherwise (or when forced) it builds `streamingServerURL + '/hlsv2/' + id + '/master.m3u8?mediaURL=…&videoCodecs=…&audioCodecs=…&maxAudioChannels=…[&forceTranscoding=1]'`.
  - Source: [stremio-video withStreamingServer.js](https://github.com/Stremio/stremio-video/blob/master/src/withStreamingServer/withStreamingServer.js)
- Stremio's official streaming server (server.js) is closed source. A Go reimplementation (stremio-server-go) implements HLS transcode with ffprobe and hardware acceleration, plus optional DLNA. — [pkg.go.dev stremio-server-go](https://pkg.go.dev/github.com/M0Rf30/stremio-server-go@v0.8.4)
- Stremio removed DLNA/UPnP "Cast to TV" in v4.5, saying TVs support too many different format sets to test every conversion. — [Ivshti gist](https://gist.github.com/Ivshti/12bebc0ae07c38804229fe7c291c7344) (old)
- The official Stremio Android/Google TV path: Stremio can also be installed directly on Chromecast with Google TV. — [firesticktvstream guide](https://www.firesticktvstream.com/?p=4325) (low-quality source)

### Inferences
- The Turbo engine must expose `/hlsv2/...` with transcoding to work with Stremio's receiver 1634F54B, and that receiver is Stremio's hosted app, which Turbo does not control. For 4K HDR, a forced transcode on a phone is a non-starter. Remux-only HLS would need control over the receiver's decision logic, so in practice Turbo needs its own receiver, or the Default receiver.
- The Turbo UI's Chromecast service only works where the Cast Web Sender SDK exists (desktop Chrome). It does not work in Android WebView or WebView2, which matches `docs/roadmap/android.md`.

### Gaps
- How the official Stremio Android app casts (the native Cast SDK with receiver 1634F54B, or something else) was not confirmed; its source is not public.
- The receiver app's source (hosted by Stremio) was not found on GitHub.

## 6. Sender implementation on Android and Windows

### Takeaway
On Android, use `play-services-cast-framework` (proprietary, needs Google Play services; a Galaxy S25 has it) directly, or Media3's `CastPlayer` / `RemoteCastPlayer`. The WebView UI calls the native side through the existing bridge. On Windows there is no Cast sender in WebView2. Use an open-source CASTV2 implementation, such as Go's vishen/go-chromecast (Apache-2.0), which fits the Go engine, with mDNS discovery of `_googlecast._tcp`.

### Cited Findings
- Media3 Cast: `CastPlayer` controls playback both locally (wrapping an ExoPlayer) and on a Cast device. `RemoteCastPlayer` plays only on Cast receivers. The old `CastPlayer(castContext)` constructors are deprecated in favour of `CastPlayer.Builder`. Cast must be initialised before creating the player or the UI. On API 37+ the system output switcher is driven by a Cast params setting; on API ≤36 you add `MediaTransferReceiver` to the manifest. The docs are at Media3 1.11.x. — [Media3 Cast overview](https://developer.android.com/media/media3/cast); [Getting started with CastPlayer](https://developer.android.com/media/media3/cast/create-castplayer); [RemoteCastPlayer](https://developer.android.com/reference/androidx/media3/cast/RemoteCastPlayer)
- Cast SDK terms:
  - Non-exclusive licence to "develop interoperability".
  - "Your application may be de-registered by Google with or without notice".
  - You "may not circumvent [the] registration process".
  - You may not "circumvent, compromise ... any access protections of a Google Cast Receiver".
  - Apps "must not automatically cast content".
  - Apps must use the official Cast button and follow the Cast Design Checklist.
  - Apps must follow the Google Play Developer Program content policies.
  - Source: [Google Cast SDK Additional Developer Terms](https://developers.google.com/cast/docs/terms)
- go-chromecast (Go, Apache-2.0, about 984 stars):
  - Discovers devices with mDNS and caches them.
  - Plays local files through a built-in HTTP server, plus an `httpserver` control API.
  - Transcodes unknown formats to MP4 with ffmpeg by default (`--transcode=false` sends the file unchanged).
  - Handles subtitles (WebVTT, SRT, ASS, embedded), seek, seek-to and playback rate, and a terminal UI.
  - Lists MP3, AVI, MKV, MP4, WebM, FLAC and WAV as formats.
  - No dated release is visible on the repo page.
  - Source: [vishen/go-chromecast](https://github.com/vishen/go-chromecast)
- Node: `castv2-client` (thibauts) is the classic Node CASTV2 client. — [node-castv2-client](https://docsearch.algolia.com/mcp/docs/repo/thibauts/node-castv2-client)

### Inferences
- **Android:** use a native module (Kotlin) with the Cast framework and a `MediaRouteButton` or a custom device picker driven from the WebView through the bridge. Media3 CastPlayer helps if mpv is ever replaced by ExoPlayer; otherwise `RemoteMediaClient` directly is simpler.
- **Windows:** embed go-chromecast's library packages (or the CASTV2 protobuf over TLS on port 8009 directly) in the Go engine. Then the same code serves Windows and, optionally, Android, with no Play services dependency. The trade-off is that Google's terms forbid bypassing registration. Using the Default receiver needs no registration, and sender-side protocol libraries are widely used (VLC, go-chromecast) without issue.
- Cast "device auth" is the sender verifying that the device is genuine. It does not block third-party senders; go-chromecast and VLC talk to real devices.

### Gaps
- No primary source fetched for the licence text of `play-services-cast-framework` (it falls under the Android SDK / Google APIs terms; closed source).
- Rust CASTV2 crates (for example `rust_cast`) were not checked in this pass.

## 7. Pitfalls: registration, guest mode, Wi-Fi isolation

### Takeaway
A Custom receiver costs a one-time, non-refundable $5 developer fee. Until it is published it runs only on devices registered by serial number, which takes about 15 minutes and a reboot, so that is useless at an Airbnb. Publishing needs HTTPS hosting and full listing metadata. Hotel and rental networks with AP/client isolation or captive portals break casting completely.

### Cited Findings
- Fee: "$5 developer account registration fee is non-refundable". Unpublished receivers are reachable only from registered devices. Device registration uses the Cast serial number, then a ~15-minute wait and a device reboot. On Android TV, use the Cast software serial number, and a factory reset changes it. Publishing needs a name, description, 512x512 icon, category, countries and an HTTPS receiver URL. — [Cast registration](https://developers.google.com/cast/docs/registration)
- Custom Web Receivers must be registered to get an app ID, and all senders must pass that ID. — [Web Receiver basic](https://developers.google.com/cast/docs/web_receiver/basic)
- AP isolation (client isolation, guest mode on routers) stops devices from seeing each other and must be disabled. Setup fails on guest, hotel or public networks with isolation. — [Google support: AP Isolation](https://support.google.com/chromecast/answer/3213084?hl=en)
- Hotels use client isolation plus multicast dropping to stop guests casting to each other. — [Cambium community](https://community.cambiumnetworks.com/t/isolating-devices-casting-devices-chromecast-apple-tv-android-tv-box-on-the-wlan/63167)
- Captive-portal networks are unsupported on Google streaming devices, and Chromecast "guest mode" (casting without joining the Wi-Fi) is reportedly no longer supported. — [SmartTVs.org](https://smarttvs.org/chromecast-hotel-wifi-not-working/) (second-hand; not confirmed on a Google page)

### Inferences
- For the travel use case, the Default (or Styled) receiver avoids the device-registration problem. A Custom receiver must be published to be usable on an unknown TV.
- When mDNS is blocked but unicast works, a manual "enter TV IP" fallback can still connect over CASTV2 on port 8009. When isolation is on, nothing on the LAN works; the only fixes are a travel router or a phone hotspot that the TV joins.

### Gaps
- Official current status of Cast guest mode was not confirmed on a Google page.

## 8. Remux or transcode on the phone

### Takeaway
Because MKV, DTS, TrueHD and image subtitles fall outside Cast's documented support, Turbo should remux on the phone. Copy the HEVC video and the E-AC-3/AC-3 audio into fMP4, either progressive (fragmented MP4 over HTTP) or HLS with fMP4 segments (not TS, which cannot carry HEVC on Cast). Transcode only the audio when it is TrueHD or DTS, and extract text subtitles to WebVTT. Video stays copied, so CPU cost stays low and startup can stay at seconds.

### Cited Findings
- HEVC is not supported in TS on Cast; HLS and DASH are supported; adaptive streaming requires CORS. — [Google Cast supported media](https://developers.google.com/cast/docs/media)
- Jellyfin remuxes HEVC MKV for Chromecast rather than transcoding the video. — [Jellyfin forum](https://forum.jellyfin.org/t-why-remuxing)
- go-chromecast transcodes "unknown" files to MP4 with ffmpeg before streaming. — [vishen/go-chromecast](https://github.com/vishen/go-chromecast)
- Stremio's existing path goes through `/hlsv2` with full transcoding when casting. — [withStreamingServer.js](https://github.com/Stremio/stremio-video/blob/master/src/withStreamingServer/withStreamingServer.js); `ui/src/routes/Player/Player.js:611`
- A ServiiGo developer streamed unsupported video to Chromecast by transcoding to HLS for a custom receiver. — [ServiiGo issue](https://bitbucket.org/willlunniss/serviigo/issue/59/chromecast-support) (old)

### Inferences
- Remux latency: ffmpeg `-c:v copy` on HEVC is I/O bound. The first segment is ready as soon as the first GOP (about 2 to 10 s of video) has downloaded from the torrent. Audio transcoding of TrueHD 7.1 to E-AC-3 5.1 or AAC 2.0 is cheap on a Snapdragon 8 Elite. These are estimates, not measurements, and should be measured on the S25.
- For seeking in HLS, generate a full VOD playlist up front from the MKV cues (segment boundaries at keyframes), and remux segments on demand, which is what Jellyfin and Stremio's hlsv2 do. Progressive fMP4 is simpler, but seeking past the remuxed point needs restarting ffmpeg with `-ss` and a new URL (in effect a reload).
- Dolby Vision: remuxing profile 8.1 into MP4 with the `dvh1`/`hvc1` tags keeps the HDR10 base layer. Profile 7 (dual layer) is unsupported on these devices, so fall back to HDR10 and show a visible notice (per the inform-on-automatic-decisions rule).
- The Android build needs ffmpeg (or an ffmpeg-kit fork), or Go-native remuxing in the engine (no mature Go MKV to fMP4 muxer was found in this pass).

### Gaps
- No measured remux startup latencies for 4K HEVC MKV on Android phones were found.
- Whether the Default receiver accepts fragmented MP4 served progressively without a known Content-Length (live remux) was not confirmed. A VOD HLS playlist is the safer, documented route.
