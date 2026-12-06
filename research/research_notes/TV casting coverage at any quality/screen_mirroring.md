# Screen mirroring as a universal fallback (S25 + Windows 11)

Research date: 2026-12-06. About 20 searches and fetches. Most primary sources are vendor support pages. Many quality and latency figures come only from third-party or forum sources, and these are flagged where used. No hands-on tests were run.

## 1. Miracast: which TVs are sinks, and what Smart View on the S25 actually uses

### Takeaway
On the S25, Smart View is Samsung's Miracast sender with Samsung extensions. It reaches Samsung Tizen TVs, LG webOS (Screen Share), Roku and Roku TVs (TCL/Hisense Roku), Fire TV (including the new Vega OS sticks) and Hisense VIDAA (Anyview Cast). It does NOT reach Vizio or post-2020 Sony/Google TV sets. Those need Google Cast mirroring. Samsung's 2025 page says Smart View also targets Chromecast devices. Older sources say Google Cast inside Smart View was a hidden Labs toggle, so Chromecast reach from Smart View alone is uncertain.

### Cited findings
**Sender side (S25 / Smart View)**
- Samsung (page updated Oct 29, 2025): Smart View connects "a compatible Samsung phone to a Samsung Smart TV or a Chromecast device". It is opened from Quick Settings (swipe down with two fingers, then Smart View), or from SmartThings via "Mirror screen (Smart View)". The TV may ask for a PIN or "Allow". The page does not mention Miracast — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view)
- Samsung support pages say Smart View works with Miracast-capable devices and that "DRM-protected contents cannot be mirrored". From the search snippet; this wording was not verified on the page itself — [Samsung SA troubleshooting](https://www.samsung.com/sa_en/support/mobile-devices/troubleshooting-a-problem-when-using-smart-view/)
- Samsung phones support both Miracast (Smart View) and Google Cast. On One UI 5.1, Google Cast inside Smart View sat behind a hidden Labs menu: tap "Smart View" 10 times in About Smart View, enter a password, then toggle Google Cast. The normal Cast route is Google Home > device > Mirror screen. Dated July 2023 — [SamMobile](https://www.sammobile.com/?p=15041438)
- The hidden Smart View menu passwords are reported as `#00sv00` and `#00rtsp00`. With Google Cast enabled, Smart View finds Chromecast and cast-enabled TVs — [Airsquirrels Reflector help](https://help.airsquirrels.com/reflector/242-why-cant-i-mirror-with-smart-view-on-android-11-or-later)
- Wikipedia: some OEMs ship Miracast inside their own skins, for example Samsung Smart View. Several secondary sources say Google dropped Miracast from AOSP/stock Android around Android 6.0, and that Pixels have no Miracast — [Wikipedia Miracast](https://en.wikipedia.org/wiki/Miracast); [Magisk miracast-enabler](https://github.com/Magisk-Modules-Repo/miracast-enabler); [GrapheneOS forum](https://discuss.grapheneos.org/d/15739-do-i-understand-correctly-miracast-is-not-supported-by-gos/15)
- Roku: "if your device is running Android 10.0 or later (and is not a Google branded device …) it likely supports screen mirroring" — [Roku support](https://support.roku.com/en-ca/article/208754928-roku-screen-mirroring-over%20iew)

**Receiver side (TV sinks, 2024–2026)**
- **Samsung Tizen:** a native Smart View / screen mirroring sink. A TV-side setting removes the Allow prompt: Settings > General > External Device Manager > Device Connect Manager > Access Notification = Off — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view)
- **LG webOS:** the "Screen Share" sink works with the Android phone's Screen Share / wireless display function — [LG CA support](https://www.lg.com/ca_en/support/product-help/CT20098005-20150152416569-wifi-direct-miracast-or-wireless-display-widi-screen-share); [LG US help](https://www.lg.com/us/support/help-library/lg-tv-smartphone-connection-i-want-to-mirror-my-smartphone-screens-on-my-tv-webos--20154861548663). A third-party guide says it tested a 2025 C5 on webOS 25 and lists Miracast as supported on webOS 24–25. Not an official LG source — [TechJunctions](https://techjunctions.com/how-to-screen-share-on-lg-tv/)
- **Roku (players and Roku TVs, including TCL/Hisense Roku TVs):** "This feature only supports two protocols: Miracast (for Android and Windows) and AirPlay 2" — [Roku support](https://support.roku.com/en-au/article/208754928); [TCL Roku](https://support.tcl.com/en_US/what-is-screen-mirroring). Roku community threads report Miracast connection failures and lag after OS 15.0.4 — [Roku community](https://community.roku.com/discussions/tv-and-players/miracast-lag-after-update-to-os-15-0-4/1100866)
- **Fire TV:** Fire OS 6 on the Fire TV 3 dropped Miracast, and a later update restored it on the Fire TV Stick 4K — [AFTVnews](https://www.aftvnews.com/?p=25642). On Vega OS sticks (Fire TV Stick 4K Select 2025, Stick HD 2026), Chromecast and AirPlay are not supported, but "Android users can still mirror their screen using Miracast" — [Uscreen help](https://help.uscreen.tv/en/articles/15594566-watching-on-a-new-fire-tv-stick-vega-os). In a user report, Android mirroring to a Fire TV Stick 4K worked while Windows failed — [MS Q&A](https://learn.microsoft.com/en-us/answers/questions/5557258/miracast-mirroring-to-tv-stick-doesnt-work)
- **Hisense VIDAA:** "Anyview Cast" is a Miracast-based sink. Hisense says the function may be labelled "Anyview", "Miracast" or "Screen-Mirroring". VIDAA reportedly lacks Google Cast. These are mostly third-party sources and they conflict on details — [AirDroid](https://www.airdroid.com/screen-mirror/anyview-cast-hisense/); [PigeonCast](https://pigeoncast.com/blogs/how-to-cast-to-hisense-tv-from-android-phone); [Hisense AU](https://hisense.com.au/?p=183379)
- **Sony Android TV / Google TV:** Sony says Android TV and Google TV models released after 2020 do not support Screen mirroring (Miracast), and points users to Chromecast built-in instead — [Sony support 00090420](https://www.sony.ie/electronics/support/articles/00090420) (modified 16/01/2026)
- **TCL Google TV:** phone mirroring goes through Google Home / Cast — [TCL](https://support.tcl.com/en_US/us-googletv-common-questions/how-to-mirror-an-android-phone-to-a-tcl-google-tv)
- **Vizio:** generally not a Miracast sink. Vizio promotes AirPlay and Chromecast built-in, and Android mirroring goes through Google Cast. Old VIA/VIA+ sets have neither. Only third-party and forum sources were found — [PigeonCast](https://pigeoncast.com/blogs/vizio-miracast); [Android Central forum](https://forums.androidcentral.com/ask-question/891164-my-vizio-smart-tv-doesnt-support-mirrorcasting-what-other-ways-cast-print.html); [AirDroid](https://www.airdroid.com/screen-mirror/how-to-chromecast-to-a-vizio-tv)

**Protocol quality (Miracast spec)**
- Mandatory Wi-Fi Direct: "All Miracast devices are required to support Wi-Fi Direct". Miracast negotiates capabilities, sets up content protection and streams over that link — [Wi-Fi Alliance FAQ](https://www.wi-fi.org/node/6883); [WFA tech overview 2017 (PDF)](https://tools.barco.com/kb-downloads/4814/Wi-Fi_CERTIFIED_Miracast_Technical_Overview_20170725.pdf)
- Formats: 27 CEA resolutions from 640x480 to 4096x2160 at 24–60 fps. Audio includes LPCM 2ch, AAC, AC3, E-AC-3, TrueHD/MAT and AC-4 — [WFA tech overview](https://tools.barco.com/kb-downloads/4814/Wi-Fi_CERTIFIED_Miracast_Technical_Overview_20170725.pdf). Wikipedia: mandatory LPCM 16-bit, 48 kHz, 2ch; AAC/AC3 optional; "up to 1080p … and 5.1 surround" — [Wikipedia](https://en.wikipedia.org/wiki/Miracast). The two disagree on whether mandatory LPCM is 44.1 or 48 kHz.
- In R2, 720p is the minimum mandatory resolution and 4K is optional — [DisplayDaily](https://displaydaily.com/miracast-plans-to-build-on-wide-acceptance/)
- Latency: "multiple 10s of ms to 100 ms or more", with a claimed spec maximum of 250 ms — [DisplayDaily](https://displaydaily.com/?p=53937). Contradicted by Wikipedia: "certification does not mandate a maximum latency" — [Wikipedia](https://en.wikipedia.org/wiki/Miracast)

### Inferences
- Miracast runs over a Wi-Fi Direct (P2P) link between phone and TV, so it does not depend on the Airbnb router. Router client isolation and captive portals should not block it, and the TV does not even need to be on the same network. It is the only wireless path in this list with that property. Samsung's "same Wi-Fi network" advice is most likely about discovery convenience or Samsung's non-Miracast extensions, not a Miracast requirement. Not verified on the S25.
- Wi-Fi Direct usually runs on the same channel the phone already uses, or forces concurrency. If the phone is also streaming the source video over Wi-Fi (a debrid/HTTP stream), throughput is shared on one radio. This is the most likely cause of stutter. Preloading or buffering ahead in mpv would help.
- Expected quality: 1080p (or 720p on cheap sinks), 30–60 fps, H.264, stereo audio as the safe baseline. 5.1 is unlikely in practice.
- Coverage on Miracast alone: Samsung, LG, Roku/Roku TV, Fire TV, Hisense VIDAA. Probably Philips and Panasonic too (not researched). Plus Smart View's Chromecast route if Google Cast is enabled. Holes: Vizio and Sony/Google TV, which need Google Cast.

### Gaps
- No primary source for the S25 Smart View output resolution, frame rate or bitrate. The 1080p no-HDR claim comes from the earlier report.
- It is unknown whether the Google Cast option in Smart View is still hidden in One UI 7/8. Samsung's 2025 page lists Chromecast as a target without mentioning a toggle.
- No source confirms whether Smart View works when phone and TV are on different networks, or under client isolation.
- Philips (Saphi/Titan OS), Panasonic and current TCL non-Roku models were not researched.
- Samsung's "Video only" / "Media output" options were not found on current Samsung pages (see section 5).

## 2. Google Cast screen mirroring (Google Home "Cast my screen")

### Takeaway
Google Home can mirror any Android 8+ phone, including Samsung, to Chromecast, Google TV and Cast-built-in TVs (Vizio, Sony, TCL Google TV, LG 2022+ sets with Cast). This fills the Miracast holes, but it needs the phone and TV on the same LAN and fails under client isolation.

### Cited findings
- Steps: Google Home app > tap and hold the device tile > Cast > "Cast my screen" / "Cast screen" / "Cast one app". Requires Android 8.0+ and the microphone permission for Play Services. The phone and the "Google streaming device" must be on the same Wi-Fi — [Google support](https://support.google.com/chromecast/answer/6059461)
- Samsung phones support Google Cast mirroring through Google Home — [SamMobile](https://www.sammobile.com/?p=15041438)
- Sony recommends Chromecast built-in in place of mirroring on post-2020 models — [Sony](https://www.sony.ie/electronics/support/articles/00090420)

### Inferences
- The "Cast one app" option, which Google's page lists for some devices, would send only Turbo's window. That is better for privacy and for notifications.
- Cast mirroring uses a WebRTC-style stream at adaptive quality. Mirrored quality is usually 720p–1080p with noticeable compression. No primary figure was found.

### Gaps
- No source found for Cast mirroring resolution, frame rate, audio channels or latency.
- No source confirms whether "Cast one app" is available on Samsung, or how it behaves with a SurfaceView video.

## 3. AirPlay from Android, and third-party "mirror" apps

### Takeaway
Third-party mirroring apps such as AirBeamTV need nothing installed on the TV. They push the screen as a stream to the TV's built-in network player or receiver, with 1–3 s latency. That is fine for movies, since audio is in the same stream, but the experience is clunky. No reliable Android-to-AirPlay-2 mirroring sender was confirmed.

### Cited findings
- AirBeamTV Samsung mirroring: the app on the phone or PC sends to the TV over the LAN with nothing on the TV. It works with Samsung Smart TVs from 2012 on. The TV may ask to "allow". The same network is required, with no VLANs or subnets. Latency is reported at 1–3 s. Audio was a Pro feature on iOS. "Some apps block Screen Mirroring" — [App Store listing](https://apps.apple.com/app/id1249385711); [9to5Mac 2017](https://9to5mac.com/2017/10/10/latest-airbeamtv-app-lets-you-mirror-your-iphone-directly-to-a-samsung-television/); [AirBeamTV](https://www.airbeam.tv/easy-screen-mirroring-to-samsung-tv/)
- AirBeamTV also had an LG app offering AirPlay-like mirroring without an Apple TV — [9to5Mac](https://9to5mac.com/2017/10/18/airbeam-tv-lg-tv-airplay-without-apple-tv/)

### Inferences
- The 1–3 s latency and the "no app on TV, same LAN, TV asks to allow" pattern match a design that encodes the screen into an HLS/MPEG-TS stream and plays it through the TV's DLNA/UPnP renderer or a vendor media API. If so, the approach adds nothing over Turbo's own DLNA push of the actual file, which is better quality. Turbo should not adopt it.
- These apps share the same-LAN requirement, so they do not help under client isolation.

### Gaps
- No working Android sender to AirPlay 2 receivers (Samsung, LG, Roku, Vizio) was confirmed. AirPlay 2 mirroring needs FairPlay-style authentication, and no source confirms a third-party Android sender implements it. Treat it as unavailable.
- The AirBeamTV FAQ on the exact transport (DLNA vs vendor API) was not fetched.

## 4. What an Android app can do: deep links, its own Miracast, Presentation on a remote display, secure surfaces

### Takeaway
An app cannot run Miracast itself; it can open the cast settings screen. Once Smart View or Cast mirroring is active, Android exposes the remote screen as a display. A Presentation can then put only the player on the TV while the phone shows controls, but this is unverified on One UI. Normal (non-secure) mpv and MediaCodec surfaces mirror fine. Only FLAG_SECURE windows or protected (DRM) buffers go black.

### Cited findings
- `android.settings.CAST_SETTINGS` is a documented Settings intent (handheld, TV, tablet) — [Android common intents](https://developer.android.com/about/versions/12/reference/common-intents-31); [Expo IntentLauncher](https://docs.expo.dev/versions/v53.0.0/sdk/intent-launcher/). No source confirms it opens Samsung's Smart View picker.
- Google's CastRemoteDisplay / CastPresentation (Cast SDK "remote display") is deprecated and will be removed — [CastRemoteDisplay](https://developers.google.com/android/reference/com/google/android/gms/cast/CastRemoteDisplay); [CastPresentation](https://developers.google.com/android/reference/com/google/android/gms/cast/CastPresentation)
- The platform Presentation API (Android 4.2+) shows app content on any additional display, including Miracast wireless displays. Intel's guide targets Miracast/WiDi specifically and is dated — [Intel slides](https://www.slideshare.net/slideshow/develop-for-miracast-on-android/30701168)
- The Pixel's lack of secondary wireless displays is attributed to its missing Miracast — [Android Authority](https://www.androidauthority.com/p-3650053/)
- FLAG_SECURE: "prevents the window from being displayed on a non-secure display" such as a TV or projector — [Android dev: secure sensitive activities](https://developer.android.com/security/fraud-prevention/activities). The CDD requires HDCP 2.x for Miracast when the device declares secure output, and a user "may see a blank region … instead of the contents of secure surfaces or protected buffers" — [CDD 5.8](https://android.googlesource.com/platform/compatibility/cdd/+/refs/heads/android10-dev/5_multimedia/5_8_secure-media.md). Non-system apps cannot create secure virtual displays — [Bugtraq 2016](https://seclists.org/bugtraq/2016/Apr/82)
- Smart View has a phone-side control menu ("only displayed on your connected device") — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view)

### Inferences
- Implementing Miracast inside Turbo is not feasible. Wi-Fi Display APIs (`DisplayManager.connectWifiDisplay` and related) are hidden, need system permissions, and Samsung's stack is proprietary. The practical integration is: (1) a "Mirror to TV" button that fires `CAST_SETTINGS`, with a fallback hint "swipe down > Smart View"; (2) listen through `DisplayManager.DisplayListener` / `MediaRouter` for a new presentation display; (3) when one appears, move the mpv surface into a `Presentation` on that display. The TV then gets full-screen video without the phone UI or notifications, and the phone becomes the remote. This is a standard platform pattern. Whether Samsung's Smart View and Google Cast mirroring expose a `DISPLAY_CATEGORY_PRESENTATION` display on One UI 7/8 must be tested on the S25.
- Turbo's mpv output does not use FLAG_SECURE, and non-DRM MediaCodec output is not a protected buffer, so mirroring should show the video. Avoid `SurfaceView.setSecure(true)`.
- Quick-panel automation (opening Smart View directly) has no public intent. Samsung's Smart View SDK is a different thing: a TV-app messaging SDK.

### Gaps
- No source tests Presentation over Smart View or Google Cast mirroring on One UI 7/8. This is the top on-device experiment.
- Does CAST_SETTINGS land in Samsung's Smart View picker or in AOSP-style cast settings? Needs an on-device test (`adb shell am start -a android.settings.CAST_SETTINGS`).

## 5. Landscape fullscreen video: aspect ratio and "video only" modes

### Takeaway
Smart View has a "Phone aspect ratio" setting that controls letterboxing and full screen. A landscape full-screen video fills a 16:9 TV. Samsung's older "video only while casting" options were not found in current documentation.

### Cited findings
- Smart View > ⋮ > Settings > "Phone aspect ratio" chooses the ratio when the image looks small. Some TVs prompt to change the aspect ratio, and you tap "Change" on the phone — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view); [Samsung US](https://www.samsung.com/us/support/answer/ANS10001896)
- Samsung lists a wrong aspect ratio or resolution as a cause of mirroring issues — [Samsung troubleshooting](https://www.samsung.com/ae/support/mobile-devices/troubleshooting-a-problem-when-using-smart-view/)
- Samsung distinguishes mirroring (full screen) from casting (video only, phone free), with casting happening in apps — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view)

### Inferences
- The S25's screen is about 19.5:9. With "full screen on connected device", a 16:9 video in landscape fills the TV. In the default "phone" ratio, expect pillarboxing or letterboxing. The Presentation approach in section 4 avoids this entirely, because the TV display gets its own 16:9 surface at the sink's resolution.

### Gaps
- No current Samsung source for "Video only when casting" or "Media output: phone vs TV" on One UI 7/8.

## 6. Windows 11: Miracast "Cast", and Windows.Media.Casting

### Takeaway
Win+K Miracast reaches the same sinks as the phone (Samsung, LG, Roku, Fire TV, Hisense), but reliability depends on the drivers. The more interesting API is Windows.Media.Casting. It casts a MediaPlayer's content (not the screen) to DLNA, Miracast and Bluetooth devices through a system picker, so a Windows app can offer one "Cast" button covering DLNA and Miracast TVs. That button only works with a MediaPlayer source, not with mpv.

### Cited findings
- Windows.Media.Casting "works with Miracast, DLNA, and Bluetooth" and succeeds the PlayTo APIs — [MS Learn namespace](https://learn.microsoft.com/en-us/uwp/api/windows.media.casting)
- The current guide (updated 2026-08-27, WinUI/Windows App SDK): MediaPlayerElement has a built-in cast button. Alternatively, call `CastingDevicePicker` (Filter.SupportsVideo) and `RequestStartCastingAsync(mediaPlayer.GetAsCastingSource())`, or enumerate with `CastingDevice.GetDeviceSelector(CastingPlaybackTypes.Video)` and DeviceWatcher. The connection must start on the UI thread — [MS Learn media casting](https://learn.microsoft.com/en-us/windows/apps/develop/media-playback/media-casting)
- DIAL is a separate namespace (Windows.Media.DialProtocol), used for launching TV apps — [MS Learn DialProtocol](https://learn.microsoft.com/pt-br/uwp/api/windows.media.dialprotocol); [AdvancedCasting sample](https://learn.microsoft.com/en-us/samples/microsoft/windows-universal-samples/advancedcasting)
- Win+K opens the Cast flyout, and a TV needs only Miracast support or an adapter — [MS Q&A](https://learn.microsoft.com/answers/a/12815386); [MS support](https://support.microsoft.com/windows/5af9f371-c704-1c7f-8f0d-fa607551d09c). There are many user reports of unreliable Windows 11 casting to LG and Fire TV — [MS Q&A LG](https://learn.microsoft.com/answers/a/12815386); [MS Q&A Fire TV](https://learn.microsoft.com/en-us/answers/questions/5557258/miracast-mirroring-to-tv-stick-doesnt-work). An HP forum tip: set the cast display to 1080p or 720p, not 4K — [HP forum](https://h30434.www3.hp.com/t5/Notebook-Video-Display-and-Touch/1-Delay-of-cursor-after-casting-completely-on-TV-2-adding/m-p/9390249)

### Inferences
- Turbo on Windows uses mpv, not MediaPlayer. To use CastingDevicePicker, Turbo would hand the stream URL or file to a hidden Windows.Media.Playback.MediaPlayer, which supports MKV/HEVC only through the installed Media Foundation codecs. Windows then does DLNA push, which duplicates Turbo's existing DLNA work, or Miracast. For Miracast, Windows may mirror or extend the display rather than stream the file. Simpler path: open the Cast flyout and put mpv full screen on the extended Miracast display. The Win+K flyout is normally reached with `ms-settings-connectabledevices:devicediscovery`. That URI was not confirmed in this research.
- Wi-Fi Direct also bypasses client isolation on Windows, if the Wi-Fi adapter and driver support Miracast (`netsh wlan show drivers` > "Wireless Display Supported").

### Gaps
- No primary figure for Windows Miracast resolution, frame rate or latency.
- The ms-settings URI for the Cast flyout and the `ProjectionManager` alternatives were not verified.
- Whether CastingDevicePicker to a Miracast sink streams the media element or mirrors is not stated in the docs.

## 7. Wired: USB-C to HDMI on the S25

### Takeaway
The S25 drives HDMI through a USB-C (DP Alt Mode) adapter, either as DeX or as plain mirroring. That works on any HDMI TV, including old non-smart ones, with no network at all. Samsung's own EE-HG950 or a DeX-compatible adapter avoids the compatibility problems users report.

### Cited findings
- Samsung: a DeX cable or a standard USB-C to HDMI adapter. Some models start mirroring automatically; otherwise tap the DeX notification — [Samsung CA](https://www.samsung.com/ca/support/mobile-devices/galaxy-phone-smart-view); [Samsung AU HDMI](https://www.samsung.com/au/support/mobile-devices/connect-samsung-device-to-tv-via-hdmi)
- Samsung has a troubleshooting page for the case where the "External display mirrors Galaxy screen instead of launching DeX" — [Samsung US](https://www.samsung.com/us/support/troubleshoot/TSG10007466/)
- An S25 Ultra user reported an adapter that worked on older phones blacking out in DeX — [Samsung community](https://r1.community.samsung.com/t5/galaxy-s/s25-ultra-monitor-keeps-blacking-out-in-dex/td-p/31687177)
- Samsung EE-HG950 USB-C to HDMI adapter — [Samsung IE](https://www.samsung.com/ie/mobile-accessories/hdmi-adapter-usb-c-ee-hg950/). Third-party adapters vary between 4K30 and 4K60 — [Plugable DeX list](https://plugable.com/pages/samsung)

### Inferences
- In mirroring mode, an external HDMI display is a real `Display` with the presentation category. Turbo's mpv in a Presentation should render natively at the TV's mode. The earlier report's test 1 (4K HDR over HDMI) still applies.
- For hotel and Airbnb use, pack a short USB-C to HDMI adapter plus a USB-C PD pass-through. It is the only option that ignores every TV's software.

### Gaps
- No primary source on S25 HDMI maximum mode or HDR passthrough in mirror vs DeX mode.

## Coverage summary (for the report writer; derived from the findings above)
| TV platform | Smart View / Miracast (Wi-Fi Direct, works without the venue LAN) | Google Cast mirroring (same LAN) | HDMI |
|---|---|---|---|
| Samsung Tizen | Yes (native) | 2026 and some 2023–25 models (from the earlier report) | Yes |
| LG webOS | Yes (Screen Share) | 2022+ models with Cast | Yes |
| Roku / Roku TV (TCL, Hisense) | Yes | No | Yes |
| Fire TV (Fire OS and Vega) | Yes (Fire TV 3 dropped it; Stick 4K restored it) | No | Yes |
| Hisense VIDAA | Yes (Anyview Cast) | No (reported) | Yes |
| Sony / TCL / other Google TV, Android TV (post-2020) | No | Yes | Yes |
| Vizio SmartCast | No | Yes | Yes |
| Non-smart TV | No | Only with a dongle | Yes |
