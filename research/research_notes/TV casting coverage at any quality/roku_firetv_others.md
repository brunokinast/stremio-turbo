# Getting video from an Android/Windows app onto Roku, Fire TV, Vizio, Hisense VIDAA, Titan OS and budget Brazilian TVs with nothing installed on the TV

Scope note: this builds on `research/reports/TV casting options for Turbo.md`, which already covered DLNA push, Google Cast, AirPlay-from-Android (unusable), Samsung/LG vendor APIs, DIAL, Matter Casting, the Fling SDK's end, and the death of `/input/15985` around Roku OS 11.5. Those points are not repeated except where 2026 evidence updates them. Research date: 2026-12-06. About 18 searches and fetches. Roku's developer ECP page (developer.roku.com) returned HTTP 403 to the fetcher, so ECP facts come from community projects and are flagged as such.

## Roku: screen mirroring, Roku Media Player, ECP/Play on Roku, AirPlay, Guest Mode

### Takeaway
On Roku, **screen mirroring (Miracast) is the only push route that works with nothing installed**. Roku's own current support page still lists it for Android 10+ (Samsung "Smart View" by name) and Windows 10/11, and for almost all Roku TVs and players. Roku Media Player can **pull** from a DLNA server on the phone. It handles MKV/MP4 with H.264, HEVC on 4K models, and embedded or sidecar SRT subtitles. But someone has to pick the file with the Roku remote, and the player app is not guaranteed to be preinstalled. Every ECP "play this URL" route is dead as of Roku OS 16.0.4 (Dec 2026). Changing the TV's ECP setting or sideloading a dev channel both need developer mode, which counts as installing something.

### Cited Findings
**Screen mirroring (Miracast)**
- Roku's current support article says most current Roku players and Roku TVs support screen mirroring. The exceptions are Roku Express 3700 and Express+ 3710. On Express+ 3910, mirroring works over HDMI only. Android 10+ "likely" supports it, but Google-branded phones (Pixel/Nexus) are excluded. The article names Samsung's "Smart View" and gives the Samsung steps: pull down quick settings, tap Smart View, pick the Roku. Windows 10 uses Action Center > Connect; Windows 11 uses Win+K "Connect to a wireless display". — [Roku support 208754928](https://support.roku.com/article/208754928)
- The same Roku page describes an on-TV permission prompt with four choices: Allow (this session only), Always allow (adds the device to an allowed list), Block, and Always block. The page **does not name the protocol and gives no resolution, audio or OS-version detail**. — [Roku support 208754928](https://support.roku.com/article/208754928)
- Roku's mirroring supports only Miracast (Android/Windows) and AirPlay 2 (Apple). Pixels use Google Cast/DIAL and have no Miracast. — [Engadget](https://engadget.com/2222918/how-to-screen-mirror-roku-android-phone); [Roku support (en-au)](https://support.roku.com/en-au/article/208754928)
- A Samsung community answer says Samsung removed the Google Cast protocol from Smart View in Android 11/One UI 3.x, leaving Miracast as Smart View's path to non-Samsung TVs. — [Samsung US community](https://us.community.samsung.com/t5/Samsung-Apps-and-Services/Mirroring-Your-Android-To-Your-Roku-Connected-TV/m-p/1817765)
- Roku community threads report "Screen mirroring from Android phone not working" and "stopped working after an update". These are intermittent, per-device failure reports, not a removal of the feature. — [Roku community 1020026](https://community.roku.com/t5/Features-settings-updates/Screen-mirroring-from-Android-phone-not-working/m-p/1020026); [Roku community 1034636](https://community.roku.com:443/t5/Features-settings-updates/Screen-Mirroring-stopped-working-after-an-update/td-p/1034636)
- On lag: Miracast streams live video over Wi-Fi, so expect a "slight delay". It is fine for video but too slow for fast games, and 5 GHz is recommended. No source gives the maximum resolution Smart View delivers to a Roku. — [hiremote.app guide](https://hiremote.app/blog/how-to-mirror-android-to-roku); [AirBeamTV lag article](https://www.airbeam.tv/how-to-fix-screen-mirroring-lag-on-roku-tv/)
- Earlier report (still the best evidence on quality): since Android 14, Galaxy Smart View is a pure mirror capped at 1080p with no HDR. — [Samsung EU community](https://eu.community.samsung.com/t5/galaxy-s23-series/problema-smartview-e-bassa-qualit%C3%A0/m-p/12359662) (cited in the prior Turbo report)
- In Brazil, Buscapé says AOC Roku TVs mirror from Android 4.2+ on the same Wi-Fi, and that "since 2020 the Roku TV OS handles mirroring". — [Buscapé AOC](https://www.buscape.com.br/tv/conteudo/como-conectar-o-celular-na-tv-aoc)

**Can an app trigger Miracast?**
- `CONFIGURE_WIFI_DISPLAY` ("configure and connect to Wifi displays") is a signature-level permission, so a third-party app cannot connect to a Miracast sink programmatically. Framework comments say already-known displays need no permission to connect, but the connecting API itself is hidden. — [Android Manifest.permission](https://developer.android.com/reference/android/Manifest.permission); [AOSP/e OS frameworks commit](https://gitlab.e.foundation/e/os/android_frameworks_base/-/commit/4244ce6a17063fd67fa174f7e551830c4df7d5bf)
- `Settings.ACTION_CAST_SETTINGS` is a public intent that opens the cast-endpoint settings screen. It replaced `WIFI_DISPLAY_SETTINGS`. — [Android Settings reference](https://developer.android.com/reference/android/provider/Settings)

**Roku Media Player (channel 2213) as a DLNA client**
- It is a free app in the Roku Store. "Some Roku streaming devices come with it preinstalled", and inserting a USB drive prompts the user to add it. — [Roku support 208754908](https://support.roku.com/article/208754908)
- It browses DLNA servers on the same LAN (Plex, Serviio, Twonky, MiniDLNA, Windows Media Player, etc.), and a favourite server can be set to open by default. — [Roku support 208754908](https://support.roku.com/article/208754908)
- Formats: H.264 in MKV/MP4/MOV on all devices. 4K devices add HEVC in MKV/MP4/MOV, and some add VP9/AV1. 8K devices add AV1/HEVC. No DRM. — [Roku support 208754908](https://support.roku.com/article/208754908)
- Subtitles: embedded MKV subtitles are picked with the * button (on Roku TVs, via Accessibility). Sidecar .SRT/.VTT files work with the same base name in the same folder, with language codes such as `movie.eng.srt`. Seeking uses the left/right buttons. — [Roku support 208754908](https://support.roku.com/article/208754908)
- Roku is only a DLNA client and cannot be pushed to. Users have asked Roku to make it "advertise itself as a renderer". — [Roku community feature request](https://community.roku.com/t5/Suggest-a-Feature/Feature-Request-DLNA-casting/m-p/467983) (cited in the prior report)

**ECP / Play on Roku / launching 2213 with a URL (2026 status)**
- **Dec 2026 test, TCL 50S425 on Roku OS 16.0.4:** `/input/15985` (Play on Roku) returns **HTTP 404**, because "the Play on Roku app is gone". Roku Media Player (2213) **launches but ignores web URLs**. The author's verdict: "Option 1 is dead on this firmware." — [kinetube issue #3](https://github.com/JeffreyHartman/kinetube/issues/3)
- What did work in that test was a **sideloaded** SceneGraph dev channel. `POST :8060/launch/dev?url=<url>` starts it and `POST :8060/input?url=` sends URLs while it runs. It played H.264/AAC MP4 (about 63 Mbps) and 720p HLS. Requirements: ECP set to **Enabled** (not Limited) and developer mode on the TV. Rokus answer SSDP `ST: roku:ecp`. — [kinetube issue #3](https://github.com/JeffreyHartman/kinetube/issues/3)
- An old Roku forum answer says no ECP launch parameters were ever released for Roku Media Player. Another user suggests an `autostart.m3u` playlist on a USB drive. — [Roku forum t=153642](https://forums.roku.com/viewtopic.php?t=153642)
- "Control by mobile apps" (Settings > System > Advanced system settings > Control by mobile apps > Network access) has the values Limited, Enabled, Permissive and Disabled. Under **Limited, keypress/launch/icon calls get HTTP 403**, while device-info, power state and active-app queries still work. Reports tie the restriction to **Roku OS 14.1**. The Roku Cloud Emulator ships set to Limited. — [couch-tv ROKU.md](https://github.com/Seagey/couch-tv/blob/main/docs/ROKU.md); [Evolved Home: Roku 14.1](https://www.evolved-home.com/roku-14-1-update-and-loss-of-device-control/); [Home Assistant issue #36240](https://github.com/home-assistant/home-assistant.io/issues/36240); [openHAB Roku binding](https://www.openhab.org/addons/bindings/roku/)
- One project says commands over the WebSocket `ws://host:8060/ecp-session` are honoured even in Limited mode (single community claim, unverified). — [search summary of a GitHub project; see Home Assistant #36240 / couch-tv](https://github.com/home-assistant/home-assistant.io/issues/36240)
- Roku OS 16.0.4 on Element and TCL TVs blocks a channel's own ECP calls to 127.0.0.1:8060 (403), even on Permissive. — [couch-tv ROKU.md](https://github.com/Seagey/couch-tv/blob/main/docs/ROKU.md)
- `launch/<id>?contentId=&mediaType=` is the documented deep-link form, and each channel decides what the values mean. — [couch-tv ROKU.md](https://github.com/Seagey/couch-tv/blob/main/docs/ROKU.md); [Roku deep linking docs](https://developer.roku.com/docs/developer-program/discovery/implementing-deep-linking.md)
- No source found documents an ECP `/install/<appID>` endpoint (Roku's ECP page returned 403). Whether a store install from a phone triggers an on-TV confirmation or PIN prompt could not be confirmed.

**What commercial casters do for Roku**
- LocalCast and Web Video Caster install a receiver channel on Roku and Fire TV. — [LocalCast FAQ](https://localcast.app/faq); [Web Video Caster receivers](https://www.webvideocaster.com/receivers) (from the prior report; the receivers page did not render on re-fetch)

**AirPlay on Roku from Android**
- No new evidence. The prior report's finding stands: no Android sender drives AirPlay URL playback on third-party TVs.

**Guest Mode**
- Hosts recommend Roku TVs because Guest Mode signs guests out at checkout. — [Hello Guest Screen](https://helloguestscreen.com/blogs/best-smart-tv-vacation-rental/) (from the prior report)
- No source found on whether Guest Mode changes screen mirroring, the ECP mode, or store installs.

### Inferences
- **Miracast is the only universal Roku route with nothing installed, and Turbo cannot start it.** The best Turbo can do is open `ACTION_CAST_SETTINGS` (or tell the user to tap Smart View), then play fullscreen on the phone. Before that ships, confirm `ACTION_CAST_SETTINGS` opens Samsung's Smart View picker on One UI.
- **A possibly better mirror: Android's `Presentation` API.** Once a Miracast session exists, Android normally exposes the sink as a secondary display. An app can then draw only the video there through `Presentation`/`DisplayManager`, rather than mirroring the whole UI, so the phone screen stays a remote. This is untested. Samsung Smart View may expose the sink as a plain mirror rather than a presentation display. Quality would still be limited by the Miracast encode (about 1080p, SDR, stereo or AC-3 at best).
- **Roku Media Player is a workable "pull" route only when the engine exposes a DLNA Media Server (DMS) on the LAN and the user navigates on the TV**, assuming the player is preinstalled. Codec coverage is good: HEVC MKV on 4K Rokus plus SRT. Because Roku requires the sidecar SRT in the same folder with the same base name, the DMS should list subtitles that way.
- Every ECP shortcut (Play on Roku, 2213 with a URL, a sideloaded dev channel) is closed or needs TV-side setup. The default Limited ECP mode on OS 14.1+ also blocks key injection from a phone without first changing a TV setting. In a guest's Airbnb that setting may also be locked.

### Gaps
- Real Smart View-to-Roku resolution, audio format (stereo vs AC-3/E-AC-3 passthrough) and latency on Roku OS 14–16. No measured source was found.
- Whether Roku OS 15/16 changed Miracast in any way. No release-note evidence found either way.
- Whether Roku Media Player is preinstalled on current Roku TVs (TCL, Hisense, onn) specifically. Roku says only "some streaming devices".
- The ECP `/install/<id>` behaviour (confirmation, PIN, Guest Mode). Roku's dev docs were unreachable.
- Roku Media Player seek behaviour over DLNA with large MKVs (byte ranges, cues) has no source.

## Fire TV: display mirroring, Silk, DIAL, DLNA, Matter, Vega OS

### Takeaway
Fire TV (Fire OS and the new Vega OS sticks) supports **Miracast "Display Mirroring"** that the user enables on the TV (Settings > Display & Sounds > Enable Display Mirroring). Mirroring works from Samsung Galaxy phones, though S25-specific reports are mixed. There is still no native DLNA renderer and no Google Cast. Vega OS devices (Fire TV Stick 4K Select, 2025, and reportedly the 2026 HD/4K sticks) **cannot sideload and do not support AirPlay/Chromecast**, which makes "install a receiver" harder too.

### Cited Findings
- To mirror, open Settings > Display & Sounds > Enable Display Mirroring. The Fire TV then waits for a Miracast sender, and the Android phone must support Miracast. — [Amazon help: Can't Screen Mirror on Fire TV](https://digprjsurvey.amazon.com/csad/help/node/GA7K5AML6222YDEW); [TCL Fire TV FAQ](https://www.tcl.com/mk/mk/support-tv/faq/37080); [Tom's Guide](https://tomsguide.com/how-to/how-to-set-up-screen-mirroring-on-fire-tv)
- Miracast is in Amazon's Fire OS 8 device spec. — [Amazon device specs](https://developer.amazon.com/docs/device-specs/device-specifications-fire-tv-streaming-media-player.html) (from the prior report)
- Samsung lists the Galaxy S24 and S25 as Smart View-compatible and warns that DRM content cannot be mirrored. — [Samsung UAE Smart View troubleshooting](https://www.samsung.com/ae/support/mobile-devices/troubleshooting-a-problem-when-using-smart-view/)
- Mixed field reports: one S25 Ultra owner had Smart View problems with a Fire TV Stick 4K Max, while an S24 Ultra owner in the same thread said theirs worked. Another thread covers S22 Ultra trouble with a Fire Stick. — [Samsung community S22U/Fire Stick](https://r2.community.samsung.com/t5/Galaxy-S/S22-ultra-screen-mirroring-smart-view-issues-with-fire-tv-stick/td-p/11077867); [Samsung community](https://r2.community.samsung.com/t5/Tech-Talk/Smart-view-not-connected-with-Amazon-fire-Stick-Mobile-screen/td-p/13610937)
- On a Fairphone, an Android update left the Fire Stick stuck at "Preparing", so phone-side updates can break Miracast to Fire TV. — [Fairphone forum](https://forum.fairphone.com/t/fp3-screen-mirroring-falls-with-fire-tv-stick/111616)
- **Vega OS:** the Fire TV Stick 4K Select runs Vega OS and cannot install APKs, with no workaround. Several sources also list the 2026 Fire TV Stick HD and 4K (3rd gen) as Vega OS, but AFTVnews says the 4K Select is the only 4K Vega model (conflict). The 4K Plus and 4K Max still run Fire OS. — [AFTVnews](https://www.aftvnews.com/these-are-the-fire-tvs-that-dont-support-sideloading-or-downloader-due-to-vega-os-replacing-fire-os/); [kodtips](https://koditips.com/vega-os-fire-tv-stick-sideload/)
- On Vega OS, Chromecast and AirPlay are not supported, and Android users can mirror through Miracast. — [Uscreen help](https://help.uscreen.tv/en/articles/15594566-watching-on-a-new-fire-tv-stick-vega-os); [Amazon forum: AirPlay not compatible with 4K Select](https://www.amazonforum.com/s/question/0D5at00000cIEl1CAG/airplay-not-compatible-with-fire-tv-stick-4k-select)
- The original Fire TV Stick 4K (2018) gained Miracast through an update, so Miracast is a software feature Amazon has added to devices after release. — [AFTVnews](https://www.aftvnews.com/amazon-fire-tv-stick-4k-gains-miracast-screen-mirroring-with-latest-software-update/); [XDA](https://www.xda-developers.com/amazon-fire-tv-stick-4k-miracast-screen-mirroring-support-update/)
- There is no native DLNA renderer. Matter Casting needs a Fire TV app, and Fling is retired. — prior report ([Amazon Matter Casting](https://developer.amazon.com/docs/fire-tv/overview-of-matter-casting.html))

### Inferences
- On Fire TV the practical route is the same as on Roku: Miracast mirror (about 1080p SDR), started by the user. Unlike Roku, Fire TV needs the user to go into Settings on the TV first, and mirroring is not discoverable until they do.
- Silk browser: no evidence was gathered on whether Silk is preinstalled on Vega OS or current Fire OS. If it is, a "type this URL into Silk" route (the engine serving an HTML5 player page over the LAN) would need nothing installed. That is worth checking on a real device.

### Gaps
- Whether Silk is preinstalled on Fire OS 8 sticks, Fire TV Edition TVs and Vega OS, and whether it plays HTML5 MP4/HLS from a LAN URL.
- Whether Fire TV Edition TVs (Toshiba, Insignia, Hisense, Pioneer) expose the same Display Mirroring as the sticks. No TV-specific source was found.
- Whether DIAL on Fire TV can launch Silk with a URL. Not found.
- Fire TV Miracast resolution and audio.

## Vizio (SmartCast / Vizio OS)

### Takeaway
Vizio TVs still ship **Chromecast built-in and AirPlay 2** in 2026, so Google Cast (Default Media Receiver) reaches them. From March 2026, new Vizio OS and onn sets need a **Walmart account to unlock smart features**. Whether that also gates Cast is unknown.

### Cited Findings
- AirPlay 2 and Chromecast built-in "still work" on Vizio after the Walmart takeover. An August 2026 Walmart listing for the 65" V-Series lists Chromecast built-in. — [smarttvs.org](https://smarttvs.org/vizio-tv-walmart-account-required/); [The Inventory/Walmart V-Series](https://theinventory.com/vizio-65-inch-v-series-4k-tv-walmart-deal); [TheDroidGuy 2026](https://thedroidguy.com/vizio-vs-onn-tvs-1296573)
- Since mid-March 2026, select new Vizio OS and onn TVs require a Walmart account for setup and smart features (app store, streaming apps, WatchFree+, voice). Walmart has not published the model list. smarttvs.org infers 2026 V-Series, V-OLED2, MQX2 and onn 4K, but that is its own guess. — [Nexfinity News](https://nexfinitynews.com/walmarts-vizio-account-requirement-at-five-months-and-who-gets-acquired-next/); [smarttvs.org](https://smarttvs.org/vizio-tv-walmart-account-required/)
- Vizio has a DLNA renderer per the prior report's UMS coverage (Vizio listed among DLNA-push targets). — prior report

### Inferences
- A host's Vizio will already be set up, so the Walmart-account gate mostly affects the host, not the guest. Cast is the safest Vizio path.

### Gaps
- Whether Chromecast built-in works on a 2026 Vizio that never completed Walmart account setup.
- Whether "onn" TVs are Roku TV or Vizio OS models (both exist). No source was gathered.
- Current Vizio DLNA renderer behaviour on Vizio OS.

## Hisense VIDAA

### Takeaway
VIDAA has **Anyview Cast, which is Miracast mirroring**, and a **"Content Sharing" DLNA receiver**, which casting-app vendors use for DLNA push. Google Cast is generally absent on VIDAA. Sources that say Hisense has Cast mean the Hisense Google TV/Android TV models. All the evidence comes from caster-vendor pages, so it is low to medium quality.

### Cited Findings
- Anyview Cast is Miracast-based, has been on VIDAA since about 2014, and covers Android and Windows mirroring. — [Tech Junctions](https://techjunctions.com/hisense-tv-screen-mirroring/); [AirDroid](https://www.airdroid.com/screen-mirror/anyview-cast-hisense/)
- VIDAA lacks Google Cast and relies on Miracast, according to PigeonCast. Tech Junctions and AirDroid claim Cast, apparently meaning Hisense's Android/Google TV models (conflict). — [PigeonCast](https://pigeoncast.com/blogs/how-to-cast-to-hisense-tv-from-android-phone); [AirDroid](https://www.airdroid.com/screen-mirror/hisense-tv-screen-mirroring/)
- VIDAA's **"Content Sharing"** setting turns on DLNA receiving. It can be **off by default** on some models, and its menu path varies (System > Sharing, or Settings > System > Application Manager). MKV is in the supported list, but playback depends on the codecs. — [CastBrowser Hisense](https://castbrowser.tv/guides/cast-to-hisense-tv); [Zee Cast VIDAA](https://zeecast.eslamx.com/guides/hisense-tv); [LocalCast VIDAA](https://localcast.app/cast-to-vidaa-tv)

### Inferences
- The prior report's DLNA push likely covers VIDAA if Content Sharing is on, with Anyview Cast mirroring as the fallback. A short in-app hint ("turn on Content Sharing") would raise the hit rate.

### Gaps
- No Hisense-official page on the VIDAA DMR, its formats (HEVC/HDR via DLNA) or its seek support.
- VIDAA browser: no data gathered.

## Titan OS (Philips/JVC, Europe)

### Takeaway
Titan OS has **no Google Cast** but does have **AirPlay** (mirroring included) and SSDP/UPnP. Users report DLNA as their way to play media, so DLNA push is the likely route. Titan OS is a Europe-only concern, not the US or Brazil.

### Cited Findings
- Philips TVs lost Google Cast when they moved off Google TV in 2026, and AirPlay remains. Philips OLEDs keep Google TV. — [9to5Google Mar 2026](https://9to5google.com/2026/03/23/google-tv-just-lost-a-big-tv-brand-to-web-app-based-titan-os/?extended-comments=1); [What Hi-Fi](https://www.whathifi.com/news/philips-is-ditching-goolge-tv-but-not-on-its-oleds)
- Philips' buying guide says Titan supports AirPlay and "casting from your phone or tablet" (unspecified). — [Philips UK](https://www.philips.co.uk/c-e/tv-buying-guide/tv-101/what-is-titan-os)
- Titan's developer docs mention AirPlay screen mirroring and SSDP/UPnP/mDNS discovery. The app-launch SDK feature is not available on JVC. — [Titan OS docs](https://docs.titanos.tv/platform-versions)
- An Emby user on a Philips Titan TV uses DLNA because no Emby app exists. — [Emby forum](https://emby.media/community/topic/133939-philips-smart-tv-titanos-emby-app)

### Gaps
- Whether Titan TVs expose a DLNA renderer (DMR, which push needs) or only a client (DMP). The Emby report does not say which.
- Whether Titan supports Miracast from Android.

## Budget Brazilian TVs (Philco, AOC, Semp/TCL, Multilaser, Britânia)

### Takeaway
Brazilian budget sets split into Roku TVs (AOC, Philco, Semp/TCL), which mirror through Roku's Miracast, and Linux/Android sets. Philco's Linux sets ship a preinstalled **MidiaCast** app for Android mirroring. Android TV/Google TV sets get Google Cast. Brand-by-brand protocol data is thin.

### Cited Findings
- Philco TVs have **MidiaCast** preinstalled for mirroring from Android 4.3+. Philco Roku or Linux models may need a different method or an app. — [Buscapé Philco](https://www.buscape.com.br/tv/conteudo/como-conectar-o-celular-na-tv-philco)
- AOC Roku TVs mirror from Android 4.2+ on the same Wi-Fi. — [Buscapé AOC](https://www.buscape.com.br/tv/conteudo/como-conectar-o-celular-na-tv-aoc)
- A Tecnoblog user with an older Android-based Philco could not get anything to work, and the thread has no solution. — [Tecnoblog](https://tecnoblog.net/comunidade/t/como-espelhar-a-tela-do-celular-na-tv-philco/85258.md)
- Roku appears in Brazil mainly on cheap Philco, AOC, Semp and TCL sets. — [Promobit](https://www.promobit.com.br/blog/melhores-marcas-de-tv/) (from the prior report)

### Inferences
- In Brazil, the Roku-TV share falls under the Roku analysis above: Miracast mirror, or a Roku Media Player pull from a phone DMS.

### Gaps
- No sources for Semp, Multilaser or Britânia protocol support. Whether MidiaCast is Miracast, DLNA or proprietary is not stated.

## Any universal approach for Roku with nothing installed

### Takeaway
There are only two routes. **(1) Miracast screen mirroring**, started by the user (Smart View on the S25, Win+K on Windows), at about 1080p SDR, possibly improved by drawing only the video to the wireless display through `Presentation`. **(2) Roku Media Player pulling from a DLNA server run by the engine**, which keeps native quality (HEVC MKV, SRT) but needs navigation with the TV remote and the player app being present. Every programmatic push route (ECP `/input/15985`, `launch/2213?url=`, sideloaded dev channel, AirPlay from Android) is dead or needs changes on the TV.

### Cited Findings
- `/input/15985` returns 404 and 2213 ignores URLs on Roku OS 16.0.4 (Dec 2026). — [kinetube #3](https://github.com/JeffreyHartman/kinetube/issues/3)
- Miracast mirroring is supported on almost all current Roku devices from Android 10+ and Windows. — [Roku support](https://support.roku.com/article/208754928)
- Roku Media Player plays DLNA-served MKV/MP4 (H.264, plus HEVC on 4K models) with SRT. — [Roku support](https://support.roku.com/article/208754908)
- Windows: Win+K "Connect to a wireless display" reaches Roku. — [Roku support](https://support.roku.com/article/208754928)

### Inferences
- The same two routes cover Fire TV (Miracast; no DLNA client found for Fire TV without an app) and VIDAA (Miracast, plus DLNA push via Content Sharing). Miracast is therefore the one protocol present on Roku, Fire TV (Fire OS and Vega), VIDAA, Roku-based Brazilian sets and Windows. It is the maximum-coverage fallback once DLNA and Cast fail.
- On Windows, the app could open the Win+K flyout or `ms-settings-connectabledevices:devicediscovery` for the user, then put mpv fullscreen on the projected display (extend mode) rather than mirroring.

### Gaps
- Measured quality and latency of Miracast from an S25 to Roku and Fire TV in 2026.
- Whether a Smart View/Miracast session on One UI 7/8 exposes a `Presentation` display to apps.
