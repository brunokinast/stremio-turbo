# AirPlay from non-Apple senders, vendor TV protocols, DIAL, Matter Casting, mirroring and HDMI: options for Turbo

Scope: ways for the Turbo Android app (Galaxy S25) and the Windows app to play a local, torrent-streamed video (Go engine HTTP URL on the LAN, typically 4K HDR MKV/HEVC with E-AC3/TrueHD/DTS and embedded subs) on an unknown TV (Airbnb) with nothing installed on the TV. Research date 2026-12-06. Budget-limited pass (about 15 tool calls): several points come only from community reports and are marked as such. DLNA/UPnP and Google Cast are assumed to be covered by other researchers and are only touched where they overlap.

## 1. AirPlay 2 receivers in non-Apple TVs: can an Android/Windows sender push a URL?

### Takeaway
Effectively no. The open-source sender library (pyatv) documents URL playback (`play_url`, the AirPlay 1 `/play` endpoint) as working only against Apple TV. A reported test on an LG webOS TV returned 404 on `/play`, and app vendors say third-party AirPlay receivers behave differently. AirPlay is not a dependable cross-TV route for Turbo, and MKV/HEVC/DTS would not be accepted anyway.

### Cited Findings
- pyatv lists "Playing files with interface.Stream.play_url" (AirPlay play URL, including local files and HTTP(S) streaming), but its device table lists AirPlay (video) only for "Apple TV (any)". The only third-party AirPlay receivers it names are audio (RAOP) devices: 3rd-party speakers, Yamaha RX-V773, shairport-sync, airplay2-receiver. — [pyatv supported features](https://pyatv.dev/documentation/supported_features)
- pyatv: legacy pairing is for older devices (for example Apple TV 3); tvOS 10.2 made device authentication mandatory for AirPlay. HAP (HomeKit) pairing is used for AirPlay 2 features, which pyatv uses only for remote control, and HAP enforces encryption. pyatv calls its AirPlay support "Very limited". — [pyatv supported features](https://pyatv.dev/documentation/supported_features)
- A pyatv issue reports `play_url` returning HTTP 404 from `/play` on an LG UM7300 webOS TV. The maintainer answered that the TV does not support the `/play` command. — [pyatv issue via Lightrun](https://lightrun.com/answers/postlund-pyatv-airplay-play_url-play-404-response)
- Even Apple iOS senders hit problems: HLS (m3u8) over AirPlay to LG and Samsung TVs failed with error 2101 (-12927). Bitmovin said it does not officially support third-party AirPlay receivers because it has no visibility into those implementations. — [Bitmovin community](https://community.bitmovin.com/t/ios-airplay-lg-samsung-tv-playing-m3u8-videos-via-airplay-is-not-supported-and-returns-error-code-2101-12927/3123)
- Samsung (2018+) and LG (2018+/2019+) TVs ship AirPlay 2 for mirroring and casting from Apple devices. Apple says HomeKit is not supported on Samsung smart TVs. — [MacRumors 2019](https://www.macrumors.com/2019/05/16/airplay-2-tv-app-samsung-tv/), [Apple AirPlay requirements](https://support.apple.com/101611), [MacRumors CES 2019](https://www.macrumors.com/2019/01/06/airplay-2-smart-tvs-details/)
- Android casting apps such as Web Video Caster (InstantBits), AltaPlays and Cast to TV+ list Google Cast, DLNA and Roku as targets. None of them lists AirPlay to Samsung/LG TVs. The only "AirPlay to Samsung 2018+/LG 2019+" claim found was in the iOS app "Web Video Player & Caster" (MDC Media), where the sender is an Apple device. — [Web Video Player & Caster iOS](https://apps.apple.com/us/app/id1492211442), [Cast to TV+](https://play.google.com/store/apps/details?id=com.castify), [AltaPlays](https://play.google.com/store/apps/details?id=com.altaplay)

### Inferences
- Third-party TV AirPlay receivers appear to implement the AirPlay 2 path used by iOS/macOS senders (screen and media via the AirPlay 2 stack with device pairing), not the legacy unauthenticated `/play` URL endpoint that Apple TVs still accept. A non-Apple sender would have to implement AirPlay 2 sender authentication (FairPlay/MFi-style pairing). No open-source implementation of that for video to TVs was found.
- Even where AirPlay URL playback works (Apple TV), the receiver uses AVPlayer, which accepts HLS/MP4/MOV and not MKV. DTS and TrueHD audio and embedded MKV subtitle tracks would need server-side remuxing to HLS/fMP4 plus audio transcoding. That fights the "starts in seconds" goal.
- Legal/licensing: AirPlay is Apple's proprietary protocol under the MFi programme. Shipping a reverse-engineered sender in a commercial or Play Store app carries risk. No source was found on enforcement against third-party senders.

### Gaps
- No primary-source test (2024–2026) of Samsung, Vizio, Sony, Roku or Hisense AirPlay receivers accepting `/play` from a non-Apple sender. Only the LG 404 report was found.
- No source confirmed whether "AllCast" or "AirPin" (Android) can send to third-party TV AirPlay receivers, as opposed to Apple TV.
- HDR (Dolby Vision/HDR10) behaviour of AirPlay URL playback to third-party TVs is unknown.

## 2. Samsung Tizen: Smart View, DIAL, WebSocket remote API (8001/8002), Multiscreen

### Takeaway
Samsung's WebSocket remote API and DIAL can only send keys and launch apps by app ID. No path was found that hands a video URL to the TV's built-in player without an app. The closest options are launching the TV browser (`org.tizen.browser`), whose URL parameter is unconfirmed, and the TV's DLNA renderer, which is outside this note's scope. On newer models, even app launch over the WebSocket is reported broken.

### Cited Findings
- The remote WebSocket runs on port 8001 (ws) and 8002 (wss), at path `/api/v2/channels/samsung.remote.control?name=<base64>`. A token is issued after the user accepts a pop-up on the TV. — [Samsung dev forum](https://forum.developer.samsung.com/t/remote-control-launch-tv-apps-via-websocket-interface/36812), [platypush Samsung WS plugin](https://docs.platypush.tech/platypush/plugins/tv.samsung.ws.html)
- On newer models the connection succeeds but the TV answers with `ms.channel.timeout`. One thread reports that app launch no longer works on a QN85C with current firmware, while key commands still work. — [Samsung dev forum: UA55DU8300](https://forum.developer.samsung.com/t/issue-with-websocket-remote-control-on-samsung-tv-model-ua55du8300ulxl/40467), [Samsung dev forum: launch apps](https://forum.developer.samsung.com/t/remote-control-launch-tv-apps-via-websocket-interface/36812)
- App launch over the WebSocket uses an `ed.apps.launch` event with an appId. `org.tizen.browser` opens the built-in browser. — [samsungctl issue #114](https://github.com/Ape/samsungctl/issues/114)
- DIAL on Tizen needs the app ID: the Samsung Apps registration ID for published apps, or the Tizen app ID from config.xml for unpublished ones. Developers question whether Samsung "actually supports" DIAL. — [Samsung forum: DIAL on Tizen](https://forum.developer.samsung.com/t/how-to-use-dial-protocol-on-samsung-tizenos-tv/28278), [Does Samsung TV actually support DIAL?](https://forum.developer.samsung.com/t/does-samsung-tv-actually-support-dial/7478)
- Samsung's Smart View SDK (Multiscreen/MSF) is built around a companion TV app ("receiver") that the mobile side launches and talks to. — [Smart View SDK samples](https://developer.samsung.com/tv/develop/extension-libraries/smart-view-sdk/samples)
- Commercial "TV Cast for Samsung TV" apps tell users to install a receiver app from the Samsung Smart Hub first. — [TV Cast for Samsung TV](https://apps.apple.com/app/id973895042)

### Inferences
- The fact that commercial apps require a TV-side receiver app is strong indirect evidence that Samsung offers no "play this URL" entry point for third parties, apart from DLNA/UPnP (Samsung TVs are DMRs, and Web Video Caster lists Samsung TVs under DLNA).
- Opening the TV browser on a Turbo URL would leave playback to the browser's HTML5 `<video>`. That rules out MKV, DTS/TrueHD and embedded subtitles. Even if a URL parameter exists, it does not meet the requirements.

### Gaps
- No confirmed parameter for passing a URL to `org.tizen.browser` via `ed.apps.launch`.
- Samsung "Tap View" details (it is NFC/vibration-triggered Smart View mirroring) were not researched further. See section 9 for Smart View mirroring.

## 3. LG webOS: SSAP over WebSocket, media.viewer, browser, Connect SDK

### Takeaway
SSAP (WebSocket on port 3000/3001, with an on-TV pairing prompt) can launch apps, including the browser with a target URL. The `media.viewer/open` call that Connect SDK historically used for "play media" is reported to hang at `WAITING_FOR_APP`. Connect SDK (Apache 2.0, LG-originated) still exists on GitHub, but maintenance looks low. Its webOS media path is not a reliable route for MKV/HDR.

### Cited Findings
- A webOS developer forum user reports that `ssap://media.viewer/open` always returns "WAITING_FOR_APP". The thread has no answer. — [LG webOS forum: MediaPlayer API](https://forum.webostv.developer.lge.com/t/mediaplayer-api/18982)
- Community examples use `ssap://system.launcher/launch` with id `com.webos.app.browser` and a `target` URL to open the browser. Full-screen launch is an open question. — [webOS OSE forum](https://forum.webosose.org/t/com-webos-app-browser-launch-full-screen/495), [gist](https://gist.github.com/mattkanwisher/62ae049cd770fc5d86cb24c9077d4eff)
- A gist documents the internal media player app (for example `com.webos.app.mediadiscovery` on webOS 6+) with a `fullPath` parameter, but via `luna://` (on-TV/root) calls, not SSAP. — [gist aabytt](https://gist.github.com/aabytt/bddbb1bcf031a050d89a89aeee3a6737)
- Home Assistant users report that "play media" to LG webOS TVs fails for arbitrary URLs. — [HA: LG webOS not playing media](https://community.home-assistant.io/t/lg-webos-tv-not-playing-media/300389)
- Connect SDK Android Core supports Apple TV, DIAL, DLNA, LG Netcast, LG webOS, LG Cast and Roku. It was released under Apache License 2.0 (2014 launch). The latest README release is 1.6.0, and npm metadata flags the release cadence as "not healthy". LG still hosts a Connect SDK guide. — [Connect-SDK-Android-Core](https://github.com/ConnectSDK/Connect-SDK-Android-Core), [PR Newswire 2014](https://prnewswire.com/news-releases/lg-electronics-expands-second-screen-tv-ecosystem-with-open-source-multi-platform-connect-sdk-255650341.html), [socket.dev](https://socket.dev/npm/package/connect-sdk-android), [LG Connect SDK guide](https://webostv.developer.lge.com/develop/guides/connect-sdk-guide)
- Pluto TV maintains a fork on JitPack, which suggests commercial users keep their own forks. — [JitPack Pluto-tv fork](https://jitpack.io/p/Pluto-tv/Connect-SDK-Android-Core)

### Inferences
- For "play a URL on LG with nothing installed", the realistic paths are DLNA (LG TVs are DMRs, and Connect SDK falls back to DLNA) or the browser. The built-in LG player handles MKV/HEVC from USB and DLNA, so DLNA is the path most likely to preserve MKV and HDR. That belongs to the DLNA researcher's scope.
- Connect SDK is useful as reference code for discovery and pairing (SSAP handshake, Roku ECP, DIAL), but it is not a maintained dependency to build on.

### Gaps
- No current (2025–2026) confirmation of whether `media.viewer/open` works on recent webOS versions, or which formats it accepts.
- No repo archive status or last commit date was verified for Connect SDK.

## 4. Roku: ECP (port 8060), Play on Roku, DIAL, sideloading

### Takeaway
ECP can launch and install channels and send keys, but it has no official "play URL" call. The unofficial route is the built-in "Play on Roku" input (`/input/15985?t=v&u=<url>&videoFormat=...`), which community reports say was broken or disabled around Roku OS 11.5. Roku's media stack does not handle MKV with DTS/TrueHD well. Treat Roku as needing a channel (sideloaded or published) for a good experience.

### Cited Findings
- Apps send video with `http://<roku>:8060/input/15985?t=v&u=<VIDEO_URL>&videoName=...&videoFormat=...` (the "Play on Roku" built-in). — [Roku dev forum: PlayOnRoku API](https://forum.developer.roku.com/t/playonroku-api-custom-headers-further-documentation/9746), [Roku community: User-Agent for Play On Roku](https://community.roku.com/t5/Roku-Developer-Program/User-Agent-Support-for-Play-On-Roku/m-p/442418)
- Users report that Roku OS 11.5 broke or disabled Play on Roku video playback. Some say it opens and crashes. The status is unclear and comes from community reports, not a Roku announcement. — [Roku community: OS 11.5 broke Play on Roku](https://community.roku.com/t5/Solving-playback-issues/OS-11-5-Roku-11-5-broke-Play-on-Roku-video-playback/td-p/827302/page/6)
- Roku staff say there are no released ECP launch parameters for the Roku Media Player channel. The supported way to pass content is deep linking (`contentId`/`mediaType`) into a channel that implements it. — [Roku forum: Media Player launch parameters](https://forum.developer.roku.com/t/roku-media-player-launch-parameters/8619), [Roku deep linking docs (archive)](https://sdkdocs-archive.roku.com/Deep-Linking_4264420.html)
- Roku's official ECP documentation page returned 403 to automated fetch. The archive copy: [External Control API (archive)](https://sdkdocs-archive.roku.com/External-Control-API_1611563.html), [current ECP docs](https://developer.roku.com/dev/docs/external-control-api)

### Inferences
- A Turbo Roku channel would need either publishing on the Roku Channel Store (deep-link into it via ECP `/launch/<id>?contentId=<url>`, or `/install/<id>` from the phone) or developer-mode sideloading (enable dev mode with the remote key sequence, then upload a zip to the device's web installer). Sideloading is impractical on an Airbnb TV. These steps are from general knowledge and were not verified in this pass.
- Recent Roku OS releases add a "Control by mobile apps" network-access setting that can restrict ECP. Not verified here.

### Gaps
- Whether `/input/15985` works on Roku OS 13–15 (2024–2026).
- Exact Roku container/codec support for MKV, HEVC Dolby Vision and E-AC3 passthrough was not fetched (Roku docs blocked).

## 5. Amazon Fire TV: DIAL, Fling SDK, Matter Casting

### Takeaway
The Fling SDK is dead (end of support). Matter Casting is Amazon's replacement, available on most Fire OS 7+ devices and Echo Show. It sends commands to a content app on the TV, and it "can assist with installation" of that app. Nothing on Amazon's page indicates arbitrary URL playback without a Fire TV app.

### Cited Findings
- "Amazon Fling SDK has reached its end of standard support and is no longer supported by Amazon." — [Amazon: Overview of Matter Casting](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html) (page last modified 2026-09-02, references Matter 1.5)
- Matter Casting players are Fire TV devices ("most devices that run Fire OS 7 or higher") and Echo Show. The client is an Android or iOS app using the Matter client SDK built from connectedhomeip (tv-casting-app). The content app is "your Fire TV app" that "runs on the player and receives commands from the client". If it is not installed, Matter Casting "can assist with the installation of your app". — [Amazon: Overview of Matter Casting](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html)
- Clusters: Content Launcher ("Launches specific content within a content app") and Media Playback (play, pause, seek and so on). — [Amazon: Overview of Matter Casting](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html)
- Amazon's Vega OS (Fire TV's new OS) content-launcher guide describes a `launch_url` deep-link string supplied by Matter Casting to start playback in the app. — [Amazon Vega content launcher guide](https://developer.amazon.com/docs/vega/0.24/content-launcher-integration-guide.html)
- Amazon also documents DIAL for Vega apps. — [Amazon Vega DIAL](https://developer.amazon.com/docs/vega/2.0/dial-vega)
- App adoption: Prime Video was first, followed by Tubi (Dec 2025). Plex, Pluto TV, Sling, Starz and ZDF were announced for 2025. Fire OS 5/6 devices were not covered as of 2025. — [Tubi announcement via AOL](https://www.aol.com/articles/tubi-roll-matter-casting-streaming-205600284.html), [TechRadar](https://techradar.com/home/smart-home/amazon-announces-an-airplay-alternative-thatll-be-open-to-everyone-with-a-fire-tv), [AFTVnews](https://www.aftvnews.com/?p=45832)

### Inferences
- For Turbo, Fire TV would mean publishing a Fire TV receiver app (Android-based on Fire OS, so it could reuse Turbo's Android/mpv player). The phone would discover it via Matter Casting or DIAL and hand over the engine URL. "Nothing installed on the TV" is not achievable, although Matter's install-assist could get close.

### Gaps
- Whether the Fire TV native media handler accepts a generic URL with no content app (no evidence found).

## 6. Vizio, Hisense VIDAA, Xiaomi, Philips

### Takeaway
Not researched in depth in this pass. TCL documents Matter Casting as mostly Fire TV-only.

### Cited Findings
- TCL's support page (April 2025) says Matter Casting is primarily supported on Amazon Fire TV devices running Fire OS 7+. — [TCL: What is Matter Casting](https://support.tcl.com/en_US/what-is-matter-casting)

### Inferences
- Vizio SmartCast (built-in Chromecast), Xiaomi and Philips Android/Google TV models, and TCL/Hisense Google TV models are Google Cast receivers. Those belong to the Cast/DLNA researcher's scope. VIDAA and Titan OS were not covered here.

### Gaps
- No sources fetched for Hisense VIDAA (AirPlay/DLNA/Anyview Cast), Philips Titan OS, or Vizio AirPlay `/play` behaviour.

## 7. DIAL protocol

### Takeaway
DIAL only discovers devices and launches or stops an app that is already registered on the TV, by name, with an optional payload. It cannot play a URL by itself, and it needs a TV-side app that knows how to interpret that payload.

### Cited Findings
- On Samsung Tizen, a DIAL launch needs the app's registered ID, and the client must know it in advance. — [Samsung forum: DIAL on Tizen](https://forum.developer.samsung.com/t/how-to-use-dial-protocol-on-samsung-tizenos-tv/28278)
- Amazon documents DIAL as a launch mechanism for Vega apps. — [Amazon Vega DIAL](https://developer.amazon.com/docs/vega/2.0/dial-vega)
- Connect SDK uses DIAL as one of its "services" next to DLNA and the vendor protocols. — [Connect-SDK-Android-Core](https://github.com/ConnectSDK/Connect-SDK-Android-Core)

### Inferences
- DIAL is useful only once a Turbo receiver app exists on a platform (for example YouTube-style "launch app plus pass URL"). It does not help in the "nothing installed" case.

### Gaps
- The DIAL spec itself (dial-multiscreen.org) was not fetched.

## 8. Matter Casting (CSA)

### Takeaway
Matter Casting is a command protocol between a phone "casting client" and a content app on a "casting player" (TV). The reference sender SDK is connectedhomeip `examples/tv-casting-app` (Android/iOS). In practice the only shipping player is Amazon Fire TV (plus Echo Show). Content Launcher's LaunchURL is dispatched to a content app, so it does not give Turbo "play my URL with nothing installed".

### Cited Findings
- The Android tv-casting-app discovers TVs acting as Matter commissioners, sends a User Directed Commissioning request, gets commissioned, then sends ContentLauncher commands. The phone app is a Commissionable Node, and the TV is the Commissioner. — [Matter TV Casting Android example](https://project-chip.github.io/connectedhomeip-doc/examples/tv-casting-app/android/README.html), [Matter Casting APIs](https://project-chip.github.io/connectedhomeip-doc/examples/tv-casting-app/APIs.html)
- The Android client must provide a commissioning DataProvider (passcode, discriminator) and a DACProvider (Device Attestation Credentials). The build target `android-arm64-tv-casting-app` produces AndroidPlatform.jar, CHIPAppServer.jar, CHIPInteractionModel.jar and TVCastingApp.jar. — [Matter Casting APIs](https://project-chip.github.io/connectedhomeip-doc/examples/tv-casting-app/APIs.html)
- connectedhomeip is still adding Content Launcher features to the tv-app (commit "Implement new Content Launcher features #73015"). — [pigweed mirror commit](https://pigweed.googlesource.com/third_party/github/project-chip/connectedhomeip/+/e9067774b0231da9c3d10f2dfd1c1c49d63bfbea)
- Players: Fire TV (Fire OS 7+) and Echo Show. TCL says Matter Casting is "primarily" Fire TV as of April 2025. — [Amazon](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html), [TCL](https://support.tcl.com/en_US/what-is-matter-casting)

### Inferences
- Production DACs require Matter certification, or at least attestation credentials accepted by the TV. A hobby sender may only work with test credentials. That is a real barrier, but it was not verified for Fire TV.
- For an Airbnb TV (mostly Samsung, LG, Roku, Google TV), Matter Casting coverage is close to zero as of 2026.

### Gaps
- No evidence found of Samsung, LG, Google or Roku shipping a Matter Casting player as of late 2026.
- Whether Fire TV accepts commissioning from a non-certified casting client.

## 9. Screen mirroring fallback (Smart View / Miracast / Cast mirror)

### Takeaway
Mirroring from the S25 is a lossy re-encode of the phone screen. Users report a 1080p maximum and no HDR with Smart View since Android 14, with no official Samsung spec found. It works on almost any TV with nothing installed, but it cannot deliver 4K HDR and lip-sync/latency varies. It is acceptable only as a last resort.

### Cited Findings
- Italian Samsung community (Galaxy S23, Android 14): Smart View is now a pure screen mirror capped at 1080p, with HDR unavailable. An Android 13 phone previously sent the video player's content in HDR. — [Samsung EU community](https://eu.community.samsung.com/t5/galaxy-s23-series/problema-smartview-e-bassa-qualit%C3%A0/m-p/12359662)
- Galaxy S22 Ultra owner: after an update, can no longer cast HDR video to a Samsung S90C (dull picture). — [Samsung community: Smart View doesn't support HDR video cast](https://r2.community.samsung.com/t5/Galaxy-S/Smart-view-doesn-t-support-HDR-video-cast/m-p/17259304)
- Samsung says only that aspect ratio and resolution "may not be optimized" for mirroring. No resolution or HDR spec is given. — [Samsung: Smart View troubleshooting](https://www.samsung.com/us/support/troubleshoot/TSG10001542/), [Samsung: screen mirroring to TV](https://www.samsung.com/us/support/answer/ANS00062585/)

### Inferences
- Turbo would also lose bitstreamed audio. Mirroring carries the phone's mixed stereo or AAC output, so TrueHD/DTS/Atmos would be decoded or downmixed.

### Gaps
- No measured latency, bitrate or resolution figures for S25 Smart View to recent Samsung/LG TVs. No data on Google Cast screen mirroring from the S25.

## 10. Physical fallback: S25 USB-C to HDMI (DisplayPort Alt Mode)

### Takeaway
The S25 supports wired video out (DeX or mirroring) through USB-C to HDMI. Samsung's own adapter (EE-HG950) supports up to 4K60. By default DeX/mirroring renders at 1080p–1440p, and 4K requires Good Lock MultiStar or newer One UI settings. The refresh rate is reported capped at 60 Hz. No source confirms or denies HDR10 output over HDMI from the S25. This is the most promising "nothing on the TV" path for quality and needs a hands-on test.

### Cited Findings
- The S25 series is listed as DeX-compatible via the DeX cable, an HDMI cable or a standard USB-C to HDMI adapter. — [Samsung: Use DeX](https://www.samsung.com/us/support/answer/ANS10001955/), [Samsung Insights: S25 as a PC with DeX](https://insights.samsung.com/2025/01/23/how-to-use-your-galaxy-s25-as-a-pc-with-samsung-dex)
- The Samsung USB-C to HDMI adapter "mirrors your device screen supporting signals up to 4K at a 60Hz refresh rate". — [Samsung EE-HG950 product page](https://www.samsung.com/us/mobile/mobile-accessories/phones/usb-c-to-hdmi-adapter--black-ee-hg950dbegww), [Samsung IE](https://www.samsung.com/ie/mobile-accessories/hdmi-adapter-usb-c-ee-hg950/)
- SamMobile (Sep 2025): the default maximum over USB-C to HDMI is WQHD (2560×1440). 4K is enabled through Good Lock MultiStar's "High resolutions for external display". One UI 8 DeX adds a resolution picker under Connected display. — [SamMobile: enable 4K in DeX](https://www.sammobile.com/news/samsung-dex-enable-4k-resolution-guide/)
- Android Authority (One UI 8 beta on S25): DeX would not go above 1080p by default, and the MultiStar toggle did not work for the reviewer. — [Android Authority](https://www.androidauthority.com/new-samsung-dex-not-good-enough-yet-3581067)
- Users report the external display is limited to 60 Hz in both DeX and mirroring. — [Samsung community via search result](https://r1.community.samsung.com/t5/galaxy-s/s25-ultra-monitor-keeps-blacking-out-in-dex/td-p/31687177)
- If an external display mirrors instead of starting DeX, Samsung documents a setting for that. Blank screens are commonly fixed by powering the adapter or using a different port. — [Samsung: External display mirrors instead of DeX](https://www.samsung.com/us/support/troubleshoot/TSG10007466/), [Samsung: External display troubleshooting](https://www.samsung.com/us/support/troubleshoot/TSG10001535/)
- HDCP: on a Note 10 in DeX over HDMI, Netflix/Prime showed a black screen (audio and controls only) while YouTube/Hulu worked, even with an HDCP 2.2 adapter. This does not affect Turbo's unprotected content. — [Android Central forum](https://forums.androidcentral.com/threads/note-10-dex-hdmi-out-to-monitor-black-screen-w-audio-on-netflix-and-prime-video.997040/post-6763136)

### Inferences
- On Android, an app can render video directly on the external display using the Presentation API / secondary display. A SurfaceView on that display could output at the display's native mode, sidestepping the mirroring compositor's 1080p/1440p limit. Whether the S25 signals HDR (HDR10 InfoFrames) on the DP Alt Mode output is the open question to test, for example with the TV's info overlay while playing HDR in mpv/ExoPlayer on the external display.
- Audio over HDMI from Android is usually PCM. E-AC3 passthrough may be possible via the HDMI audio device, but TrueHD/DTS passthrough over phone DP Alt Mode is unlikely. Untested.
- Adapter choice: use an HDMI 2.0 (18 Gbps), 4K60 adapter that advertises HDR. Samsung EE-HG950 is the safe default for 4K60, but its HDR capability is not stated.

### Gaps
- No source on HDR10 or Dolby Vision output from the Galaxy S25 (Snapdragon 8 Elite) over USB-C DP Alt Mode, in DeX, mirroring or app-driven Presentation mode.
- No source on HDMI audio passthrough (E-AC3/TrueHD/DTS) from the S25.
- Windows app: HDMI from a laptop is a normal desktop output, so HDR depends on Windows HDR settings and the GPU. Not researched here.
