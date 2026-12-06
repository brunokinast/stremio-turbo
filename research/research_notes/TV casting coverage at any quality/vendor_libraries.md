# Vendor-specific TV control libraries: can any of them play a URL with nothing installed on the TV?

Scope: what each library actually sends, whether it plays a URL, opens the built-in browser with a URL, or starts a built-in media player, and how well that holds on current firmware. This builds on `research/reports/TV casting options for Turbo.md` (vendor section) and does not repeat it. Research date: 2026-12-06. About 17 tool calls. Many pages could not be fetched (Samsung forum threads rendered empty, ava.com returned 403), so some findings come from search snippets. Each one is marked.

## Samsung Tizen (samsungtvws / samsung-tv-ws-api, Home Assistant samsungtv, REST API)

### Takeaway
The only vendor-API route to a URL is `open_browser(url)`. It is a WebSocket `ed.apps.launch` of `org.tizen.browser` with the URL in `metaTag`, so it opens a web page in the browser and does not play a video. App launch over that WebSocket is itself reported broken on 2023 (CU) through 2025 models. The Tizen browser also reportedly refuses URLs that contain a port number, which Turbo's engine URL always has. For Samsung, DLNA (DMR) remains the only path with nothing installed.

### Cited Findings
- samsung-tv-ws-api (Python package `samsungtvws`, maintained by xchwarze). LGPL-3.0, 493 commits, 8 open issues and 7 open PRs when fetched. Supports post-2016 Tizen sets, plus Orsay H/J and pre-2014 sets through the legacy port 55000. The CLI has `open-browser https://...`, `app-run <id>` and `apps`. On first connection the TV shows an allow/deny prompt; the README advises setting Device Connection Manager to "First Time Only". WebSocket connections fail across subnets or VLANs. — [GitHub xchwarze/samsung-tv-ws-api](https://github.com/xchwarze/samsung-tv-ws-api)
- Exact code: `open_browser(url)` calls `run_app("org.tizen.browser", "NATIVE_LAUNCH", url)`. That sends `{"event":"ed.apps.launch","to":"host","data":{"action_type":<NATIVE_LAUNCH|DEEP_LINK>,"appId":...,"metaTag":url}}` on the remote channel. REST helpers also exist: `rest_app_status/run/close/install(app_id)`. — [remote.py](https://raw.githubusercontent.com/xchwarze/samsung-tv-ws-api/master/samsungtvws/remote.py)
- REST `POST http://TV:8001/api/v2/applications/org.tizen.browser` opens the browser, but a forum poster says a URL in the body (`-d 'http://google.com'`) "will not work". The thread lists two browser app IDs, `org.tizen.browser` and `3202010022079` (Samsung Internet for TV on newer models). (Search snippet; the page did not render.) — [Samsung dev forum](https://forum.developer.samsung.com/t/opening-the-browser-with-a-website-as-parameter/30930)
- Aug 2023: the Tizen browser "does not support to open a URL with port number like http://127.0.0.1:4004; it keeps on opening a google search results page" (search snippet). — [Samsung EU community](https://eu.community.samsung.com/t5/tv/tizen-browser-does-not-support-to-open-a-port-url-port-number/td-p/7446509)
- A developer says WebSocket app-launch commands "previously" worked from other devices on the network, which implies they stopped. No date or cause given (search snippet). — [Samsung dev forum 36812](https://forum.developer.samsung.com/t/remote-control-launch-tv-apps-via-websocket-interface/36812)
- A Home Assistant user with a CU7000 (2023) reports that volume works but `ed.apps.launch` for Netflix does nothing (search snippet). — [HA community](https://community.home-assistant.io/t/control-samsung-tv-application-netflix-youtube/798750)
- A third-party support article is titled "Samsung 2025 TVs do not support direct app launching" and says it "is not supported at this time" (search snippet only; the page returned 403). — [AVA support](https://support.ava.com/hc/en-us/articles/29680169441693)
- The prior report already cites a DU8300 (2024) failure: [Samsung forum](https://forum.developer.samsung.com/t/issue-with-websocket-remote-control-on-samsung-tv-model-ua55du8300ulxl/40467).

### Inferences
- Taken together, `open_browser` does nothing useful for Turbo on 2023+ Samsungs. Launch is broken there, and even where launch works, the browser would show a web page (an HTML5 `<video>` page served by the engine) on an `http://ip:port` URL, which the browser reportedly mishandles. Pre-2023 sets might still open it. The resulting quality would be whatever Tizen's browser `<video>` plays (MP4/H.264, perhaps HLS), not MKV.
- Home Assistant's samsungtv integration plays media through the TV's UPnP DMR (async_upnp_client), which is the DLNA path already chosen. Its WebSocket side only sends keys and launches apps.

### Gaps
- No 2024–2026 test found of `open_browser` with a host:port URL on any model year. Whether `3202010022079` (Samsung Internet) takes a URL in `metaTag` is untested in any source.
- MSF / Smart View SDK `application.start` with the built-in "MediaPlayer" (DMP) app: no current source found. SmartThings cloud API: not researched (it needs an account, so it was ruled out).
- No GitHub issue text from samsungtvws for 2024+ was retrieved; the search engine surfaced none.

## LG webOS (aiowebostv / aiopylgtv, pywebostv, lgtv2, Connect SDK)

### Takeaway
LG has two real routes. (1) `ssap://system.launcher/open {target:url}`, or `system.launcher/launch {id:"com.webos.app.browser", target:url}`, opens the built-in browser at a URL. This is confirmed working in Home Assistant docs and community posts and is easy to send from any SSAP library. (2) Connect SDK's media path, which on webOS versions other than 4.0.x does not use `media.viewer` but joins or launches a web app named `"MediaPlayer"` and then sends it play commands. Pairing is a one-time on-screen accept (the client key is stored). LG 2022+ also has Cast, per the prior report.

### Cited Findings
- Home Assistant `webostv.command` docs give `command: system.launcher/open`, `payload: {target: "https://www.google.com"}` as the example, and community users confirm it works. HA points to aiopylgtv's `endpoints.py` for the endpoint list. — [HA webostv.command](https://www.home-assistant.io/actions/webostv.command/); [HA community: open URL](https://community.home-assistant.io/t/lg-webostv-open-url/169494); [HA community: activate browser](https://community.home-assistant.io/t/webos-tv-lg-activate-web-browser-and-load-page/171983)
- The alternative form `lgtv.request('ssap://system.launcher/launch', {id:'com.webos.app.browser', target:...})` (lgtv2, Node) appears in a Node-RED thread, and LG's own webOSDev API shows `webOSDev.launch` with the browser id and a `target` parameter. — [Node-RED discourse](https://discourse.nodered.org/t/need-help-how-to-send-url-in-com-webos-app-browser/71419); [LG webOSDev API](https://webostv.developer.lge.com/develop/references/webostvjs-webosdev)
- The openHAB lgwebos binding exposes a `launchBrowser(url)` action and a mediaPlayer channel. — [openHAB lgwebos](https://www.openhab.org/addons/bindings/lgwebos/); [openHAB thread](https://community.openhab.org/t/how-to-send-an-url-to-a-lgtv-with-webos-binding/145772)
- HA `webostv` `play_media` supports only `media_content_type: channel`. Apps are launched through `select_source`. Setup requires the "LG Connect Apps" setting on the TV. — [HA webostv](https://www.home-assistant.io/integrations/webostv)
- Connect SDK `WebOSTVService.playMedia`: if the reported version equals "4.0.0", it calls `playMediaByNativeApp`, which uses DLNA if available and otherwise `ssap://media.viewer/open`. Every other version calls `playMediaByWebApp`, which runs `joinWebApp("MediaPlayer")` and falls back to `launchWebApp("MediaPlayer")`, then `webAppSession.playMedia(mediaInfo, ...)`. `launchBrowser(url)` sends `ssap://system.launcher/open` with `payload.target = url`. — [WebOSTVService.java](https://raw.githubusercontent.com/ConnectSDK/Connect-SDK-Android-Core/master/src/com/connectsdk/service/WebOSTVService.java)
- `media.viewer/open` hangs at `WAITING_FOR_APP` on current sets (prior report). — [webOS forum](https://forum.webostv.developer.lge.com/t/mediaplayer-api/18982)

### Inferences
- The `"MediaPlayer"` web app id is resolved by the TV's webappmanager. In Connect SDK history it is LG's preinstalled media-player web app for Connect SDK senders. Whether 2022–2026 webOS still ships it is unverified. If it does, it is the most direct "play a URL in a built-in player" path among the vendor APIs. It is worth one test on an LG set with lgtv2 or aiowebostv: `ssap://webapp/launchWebApp {webAppId:"MediaPlayer"}`, then a web-app-to-web-app message with the media URL.
- Browser fallback: open `http://<phone-ip>:<port>/cast.html`, a minimal page with `<video src=...>`. webOS's browser supports HTML5 video, so H.264/AAC MP4 or HLS at 1080p should play. This is untested, and LG Cast already covers 2022+ sets.

### Gaps
- No 2024–2026 source tests `system.launcher/open` with a host:port HTTP URL, or the `MediaPlayer` web app, on webOS 23/24/25.
- Maintenance status of aiowebostv, pywebostv and lgtv2 was not fetched.

## Roku (ECP: rokuecp, python-roku, roku-client; Home Assistant roku)

### Takeaway
Every Roku library plays a URL the same way: an ECP launch of the "Play on Roku" app 15985 (HA's default "Play Media Application ID"). Roku disabled that for third-party senders in OS 11.5 (Oct 2022), and no source reports it working again. The working alternative installs Media Assistant (channel 782875), which fails the "nothing installed" rule. Roku Media Player (2213) deep-link parameters do not take a URL (prior report).

### Cited Findings
- HA roku `play_media` takes `media_content_type: url` "for direct playback through Play on Roku" (needs `extra.format`). `app` deep-links by `content_id` and `media_type`, and `channel` tunes an OTA channel. The app id option defaults to `15985` and "must support the PlayOnRoku API". "Media Assistant" (782875) is listed as a tested third-party app. — [HA roku](https://www.home-assistant.io/integrations/roku)
- Oct 26 2022: Play on Roku broke on a Streaming Stick 4K going from OS 11.0 to 11.5 (splash screen for about 2 s, then back out). A Roku developer reportedly said Roku "disabled this functionality for third party apps". The thread's last post (Feb 29 2024) asks for an update and gets no answer. — [HA community](https://community.home-assistant.io/t/play-on-roku-functionality-now-broken-devastating/480436)
- Users report the Media Assistant + app id 782875 workaround restores `play_media` (search snippet). — same thread / [HA roku](https://www.home-assistant.io/integrations/roku)

### Inferences
- The "Play on Roku" path should be treated as dead on OS 12–15. That holds unless one test on a current Roku TV shows otherwise; it costs one curl: `POST http://roku:8060/launch/15985?t=v&u=<url-encoded>&videoName=x&videoFormat=mp4`.
- `/install/<channelId>` pops the channel store install dialog, so it is an install and not acceptable. Not verified in this session.

### Gaps
- No 2024–2026 evidence either way for OS 12+ beyond the absence of "fixed" reports. Licences and maintenance of rokuecp, python-roku and roku-client were not fetched.

## Android TV / Google TV (androidtvremote2) and Fire TV

### Takeaway
androidtvremote2 (the Google TV Remote v2 protocol, pairing with a code shown on the TV) can send any URI with `send_launch_app_command(link)`. The TV resolves it as a deep link, so an http URL only opens whatever app claims it, and no source shows a raw .mp4 link opening a player. These devices have Cast anyway, so the route adds nothing. Fire TV lacks the Remote Service entirely. Its options are DIAL, ADB (developer mode, not acceptable) or Matter Casting (needs an installed app, per the prior report).

### Cited Findings
- Code: `prefix = "" if urlparse(link).scheme else "market://launch?id="`. A bare package name becomes `market://launch?id=`, and anything with a scheme is sent as-is. Pairing is `async_start_pairing()` then `async_finish_pairing(code_shown_on_TV)`. — [androidtv_remote.py](https://raw.githubusercontent.com/tronikos/androidtvremote2/main/src/androidtvremote2/androidtv_remote.py)
- HA androidtv_remote: `play_media` supports `app`, `url` and `channel`. A `url` is "a deep link supported by the app" (examples: youtube.com, `netflix://`, `plex://`). App-id launch is unreliable because of "a change to the Google Play Store". Fire TV is unsupported because it "lacks the Android TV Remote Service". — [HA androidtv_remote](https://www.home-assistant.io/integrations/androidtv_remote)
- Community: a URL deep link "opens the app but does NOT play the media ID", and app launching via `play_media` was reported broken (ADB used as workaround). — [HA deep-link guide](https://community.home-assistant.io/t/android-tv-remote-app-links-deep-linking-guide/567921?page=17); [HA: no longer launching apps](https://community.home-assistant.io/t/android-tv-remote-no-longer-launching-apps/1021224)

### Inferences
- Sending `http://phone:port/video.mp4` would most likely open a browser or a "no app" chooser, or nothing. Stock Google TV has no default browser or video handler for http VIEW intents. Untested.

### Gaps
- No source tests an http media URL through androidtvremote2.

## Sony Bravia (REST API)

### Takeaway
This is the only vendor with an official, documented "open this URL" call: `appControl.setActiveApp` with `uri: "localapp://webappruntime?url=<encoded>"`. It opens the URL in Sony's WebAppRuntime, so a small HTML `<video>` page should play. It needs authentication (the PSK or PIN-pairing "generic" level). The docs are Pro BRAVIA, and consumer-model support is unconfirmed. Android and Google TV Bravias also have Cast.

### Cited Findings
- The setActiveApp v1.0 spec documents `localapp://webappruntime?url=target_url`, which opens target_url in the WebAppRuntime, plus `manifest=` and `auid=` forms. — [Sony setActiveApp](https://pro-bravia.sony.net/develop/integrate/rest-api/spec/service/appcontrol/v1_0/setActiveApp/); [bravia_api crate](https://docs.rs/crate/bravia_api/latest/source/src/app_control/mod.rs)
- setActiveApp requires authentication ("generic" level). Apps from `getApplicationList` can be launched by their `uri`. `getWebAppStatus` returns whether WebAppRuntime is active and its current URL. — [Sony FAQ 104](https://pro-bravia.sony.net/faq/104/); [FAQ 55](https://pro-bravia.sony.net/faq/55/); [getWebAppStatus](https://pro-bravia.sony.net/develop/integrate/rest-api/spec/service/appcontrol/v1_0/getWebAppStatus/index.html)

### Inferences
- With PIN pairing (the IP-control "Normal" authentication shows a PIN on screen), Turbo could show a 1080p H.264 page. Pre-shared-key mode needs the user to change TV settings, which is unlikely to be possible in an Airbnb.

### Gaps
- No consumer 2022–2026 Bravia test of webappruntime found. The PIN-pairing flow was not verified against current firmware.

## Vizio (pyvizio)

### Takeaway
pyvizio pairs with a PIN on screen and can `launch-app-config <APP_ID> <NAME_SPACE> <MESSAGE>`. Some apps take a URL as MESSAGE (namespace 4: Plex, Pluto), and one SmartCast app takes a Cast-style JSON LOAD payload. No source shows an arbitrary media URL played this way. Vizio has Cast built in, which is the real path.

### Cited Findings
- The `launch-app-config` command and `get-current-app-config`, which returns APP_ID, NAME_SPACE and MESSAGE of the running app. — [pyvizio](https://www.github.com/cmintey/pyvizio)
- Community configs: namespace 4 with plex.tv or smartcast.pluto.tv URLs as MESSAGE, and a Cast-namespace JSON with a LOAD media payload for an SCTV app (search snippet). — [HA community Vizio thread p.3](https://community.home-assistant.io/t/vizio-tv-integration/372376?page=3)

### Inferences
- Namespace 4 with an arbitrary URL might load that URL as a web app in Vizio's HTML app runtime, which would act like a browser route. Speculative. One test.

### Gaps
- No source confirms an arbitrary URL in namespace 4. Licence and maintenance not fetched.

## Hisense VIDAA (MQTT port 36669)

### Takeaway
The local MQTT/TLS broker accepts `.../actions/launchapp` with a JSON body (`name`, `type`, `urlType`, `url`). Newer firmware moved to an encrypted session and client certificates, and some report that commands no longer work. Hisense says there is no official third-party IP control. Sidee, the newest tool (MIT, 2026), pairs by 4-digit PIN but explicitly "does not currently accept arbitrary web-app URLs". Not a dependable path.

### Cited Findings
- Topic `/remoteapp/tv/ui_service/<MAC>$normal/actions/launchapp`, with the payload fields above. Credentials `hisenseservice`/`multimqttservice`. Newer firmware uses an encrypted session or certificates. A VIDAA U6 user could monitor but not send commands. Hisense support: no official IP control (search snippets). — [HA Hisense thread](https://community.home-assistant.io/t/hisense-tv-control/97638/1); [Home_Assistant_Hisense_TV](https://github.com/tiagofreire-pt/Home_Assistant_Hisense_TV); [ha_hisense_tv](https://github.com/sehaas/ha_hisense_tv); [MQTT IP control thread](https://community.home-assistant.io/t/hisense-tv-mqtt-ip-control/991347)
- Sidee: MIT licence, PIN pairing, tested on firmware U09.60. Other models are "experimental", and arbitrary URLs are not accepted. — [Sidee wiki](https://github.com/Empi9245/Sidee/wiki)

### Gaps
- No source shows `launchapp` with an http URL opening the browser on current VIDAA.

## Philips, Panasonic, Sharp, TCL, Xiaomi; aggregators

### Takeaway
Nothing found that adds a URL path beyond DLNA or Cast. Philips JointSpace exposes an "activities: intent" capability (Android Philips), but no source documents launching a VIEW intent with a URL. Connect SDK's own mechanisms reduce to the ones above.

### Cited Findings
- Philips JointSpace capability data lists `"activities": "intent"`. — [Homey Philips JointSpace thread](https://community.homey.app/t/app-pro-philips-tv-jointspace/14064.md)
- Connect SDK webOS media goes through the `MediaPlayer` web app or `media.viewer`, and `launchBrowser` through `system.launcher/open`. — [WebOSTVService.java](https://raw.githubusercontent.com/ConnectSDK/Connect-SDK-Android-Core/master/src/com/connectsdk/service/WebOSTVService.java)
- LocalCast and Web Video Caster install receivers on Roku and Fire TV (prior report).

### Inferences
- Philips Android TVs have Cast, and Titan OS Philips sets have DLNA. Panasonic, Sharp, TCL and Xiaomi sets are DLNA, Cast (Google TV TCL and Xiaomi) or Roku (TCL US). None were found to need a vendor API.

### Gaps
- Not researched in this session: pylips source, Titan OS, panasonic_viera app launch, TCL T-Cast, Xiaomi PatchWall, the full Connect SDK service list (Roku, Fire TV, Netcast, DIAL), and Connect-SDK-Android fork maintenance. Budget ran out.
