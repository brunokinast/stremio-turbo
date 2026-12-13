# Casting: the methods, in the order we add them

Goal (owner, 2026-12-06): play on **whatever TV the Airbnb has**, with nothing installed on the TV. Coverage first; any quality is acceptable (1080p, SDR, stereo, mirroring). Research: `research/reports/TV casting options for Turbo.md` and `research/reports/TV casting coverage at any quality.md` (notes in `research/research_notes/`).

## How it fits together (since the cleanup, 2026-12-13: `casting-cleanup/`)
- **The engine owns the cast** (`engine/internal/api/casting_session.go`):
  - it merges every TV found into one entry per address, with its methods best first;
  - it follows the session from the TV itself: position and status every 2 s, taken by someone else, no start within 45 s (5 min for the TV's browser), unreachable for 10 s;
  - it publishes both in the state document as `cast`;
  - commands are `POST /casting/{id}/player/{load|play|pause|seek|subtitles|stop}` with typed error codes, and `POST /cast/search` starts a search.
  - A load that can't reach a TV that changed port searches again and retries there once.
- **The UI presents it** (`ui/src/cast/`); core isn't used for casting:
  - **The sheet:** "Play on", with "This phone" first and every TV below. Tapping a TV opens it: the best way with a round play button, then "Or play it another way" (its other methods, the TV's browser, its media app, mirroring). "Can't find your TV?" opens by itself after 8 s with no TV. This replaced the three fixed buttons on purpose (the owner's pick, `casting-cleanup/part-2.md`).
  - **The controller:** the player while a TV plays it. Shows the TV's position, play/pause, ±10 s, seek, subtitles, Stop and "Not right? Try another way". The same screen covers Connecting (with the address to type for the TV's browser), a failure with its reason, and Smart View ("Mirroring to …", the SDR notice, "Play on this phone").
  - **Leaving the player:** the TV keeps playing. `CastKeeper` keeps core's player model loaded so watch progress follows the TV, and `CastMiniBar` shows the cast on every screen. Next episode goes to the same TV.
- **The apps own the second screen** (HDMI, Smart View): the video moves there while one is loaded, with a 4 s grace between episodes. `release-external-display` gives it back to the phone. Add-on subtitles go to the TV through `screen-subtitles`. The Android notification has Pause and Stop for both kinds of cast.

## Methods, by priority
Priority = TVs reached per unit of work, with the trip (Fri 2026-12-11) in mind.

1. **mpv on the external display (HDMI cable and mirroring).** When Android or Windows reports a second display, mpv plays full screen on it (Android `Presentation`) and the phone becomes the remote. mpv keeps doing the hard parts (HDR tone mapping, TrueHD/DTS, every subtitle format), so the TV only receives the system's 1080p mirror stream. Reaches every TV with HDMI, and with mirroring every Miracast or Cast-mirroring TV. Lives in the apps (an OS chore).
2. **"Mirror screen" button.** Opens the system picker: Smart View's own picker on Samsung (`smartmirroring/.CastingDialog`; One UI's `Settings.ACTION_CAST_SETTINGS` is a Google Cast page that finds no Miracast TV), else `ACTION_CAST_SETTINGS`, the Win+K panel on Windows. Apps can't choose the TV or connect themselves (AOSP: only the system holds `CONFIGURE_WIFI_DISPLAY`). Reaches Samsung, LG, Roku, Fire TV (after its "Enable Display Mirroring"), Hisense VIDAA; Google TV, Sony and Vizio through Google Home's "Cast my screen".
3. **DLNA push of the original file.** The engine's `casting.go` (goupnp, off by default today): SetAVTransportURI with DIDL-Lite, play, pause, seek, position polled every second, resume by seeking once playing. Subtitles as an SRT sidecar plus Samsung's `CaptionInfo.sec`. Reaches Samsung, LG, Sony, Philips, Panasonic, Sharp, Vizio, Hisense. Needs the engine reachable on the LAN (decision below).
4. **Google Cast, Default Media Receiver.** Engine sender (go-chromecast, Apache-2.0; Android's `NsdManager` for discovery if Go's mDNS fails). The engine repackages: video copied into fMP4 HLS, TrueHD/DTS to E-AC-3 or AAC, text subtitles to WebVTT with CORS. Reaches Google TV, Chromecast, LG 2022+, Samsung 2026, Vizio, Sony, TCL, Hisense and Philips Google TV sets.
5. **Mirroring-only TVs in the list.** The Android app lists Wi-Fi Direct peers that are Miracast sinks (`WifiP2pManager`, `WifiP2pDevice.getWfdInfo()`, Android 11+, "nearby devices" permission). Tapping one opens the system picker (method 2) with "Pick <TV name>". Brings Roku, Fire TV and Hisense into the same list.
6. **"Open in the TV's browser" button.** The engine serves a small player page (`<video>`, MP4 H.264 + AAC, hls.js as fallback) controlled from the phone; the button shows a big `http://192.168.x.x:port` to type on the TV. TV browsers play H.264 only, so this route plays an H.264 release (the race prefers one, with a notice) until on-phone video transcoding is measured. Reaches Samsung, LG, Hisense, Fire TV (if Silk is installed), Sony.
7. **LG: open the browser for you.** On LG TVs found in the list, the engine opens method 6's page on the TV through SSAP (`system.launcher/open` with the URL; the TV asks "Allow" once). Used when DLNA and Cast fail on that TV. Probe at the same time: LG's built-in `MediaPlayer` web app (Connect SDK's route), which would be a real player.
8. **"Open in the TV's media app" button.** The engine announces itself as a DLNA media server ("Stremio Turbo", the current title); the guest opens it from Roku Media Player or the TV's source/media menu. Original quality; the only no-mirroring route to Roku.
9. **Format ladders, and "Try another way".** DLNA: original → remux to TS with AC-3 audio → H.264 1080p/720p TS with AC-3/AAC → MPEG-2 PS, chosen from the TV's `GetProtocolInfo` Sink list; transcoded streams advertise time seek and restart ffmpeg on `TimeSeekRange`. Cast: remux → H.264 1080p + AAC (plays on every Cast device). Needs an LGPL ffmpeg build for arm64 in the APK.
10. **Help for hidden TVs.** Manual IP entry (probe DLNA, Cast and LG ports directly), a check that says whether the network isolates devices, and the hotspot guide (the TV joins the phone's hotspot; Samsung's "Wi-Fi sharing" keeps the phone on the rental's Wi-Fi).

## Status (2026-12-06, overnight build; details in `casting-plans/part-N.md`, measurements in research/findings/50)
| # | Method | Built | Verified here | Needs a real device |
|---|---|---|---|---|
| 1 | mpv on the external display | yes (Part 0) | emulator overlay display; **S25 Smart View → PC** (4K HDR, DV, subtitles, phone as remote) | S25 + HDMI, a real TV |
| 2 | Mirror screen button | yes | emulator settings screen; Win+K panel; **S25: opens Smart View's picker** | — |
| 3 | DLNA push | yes, on by default | Kodi: load, resume, seek (also paused), subtitles; **S25 → Macast**: discovery, resume, seek, ladder (casting-plans/s25-tests.md) | Samsung/LG/Sony quirks, subtitles |
| 4 | Google Cast | yes (own CASTV2 sender) | fake device | any Chromecast / Google TV |
| 5 | Wi-Fi Direct TVs in the list | yes (Android) | unit tests; **S25 lists the PC's receiver** | Roku, Fire TV, Samsung TVs |
| 6 | TV's browser | yes | headless Edge, also served from the S25: direct MP4, resume, subtitles, controls, stop | a TV browser |
| 7 | LG via SSAP | yes | fake TV | an LG TV (one "Allow") |
| 8 | TV's media app (DLNA server) | yes | Kodi's UPnP browser; S25: M-SEARCH and Browse, all items play | Roku, TV media menus |
| 9 | Format ladder + Try another way | yes (Windows and Android: bundled LGPL ffmpeg, H.264 through MediaCodec; part 9) | Kodi: all 4 rungs; Android emulator: every copy and the HLS route | real Sink lists; a 40–80 Mbps remux on the S25 (16 Mbps clip: 2.0x real time) |
| 10 | Can't find your TV? | yes | probe and network check on this LAN | an isolating network |

## Later, only if measured worth it
- On-phone video transcoding (MediaCodec decode → OpenGL scale and tone map → H.264 encode): would let methods 6 and 9 play any source. Native app code; measure fps, heat and battery for an hour on the S25 first.
- Sony Bravia `webappruntime?url=` (authenticated control API; Google TV Bravias already have Cast).
- A log of every TV met and which method played it, to reorder this list with real data.

## Not adding
AirPlay (Android can't send it), Roku "Play on Roku" (404 since OS 11.5) and ECP launch with a URL, Samsung's WebSocket app launch (broken on 2023+ sets), Hisense MQTT (encrypted, no URL playback), Matter Casting and Fire TV Fling (need an app on the TV), Android TV deep links (open only installed apps).

## Decisions (owner: "do what you think is best", 2026-12-06; the cast UI's picks: `casting-cleanup/part-2.md`)
- **LAN exposure:** methods 3–10 need the engine reachable from the TV: a second, media-only listener on the Wi-Fi address, open only during a cast, with a random per-session token in every URL; the API stays on 127.0.0.1.
- **Cast sender:** in the engine (go-chromecast, one implementation for both apps), not Google's closed Cast SDK in the Android app.

## Tests that decide the details (need the S25 and a TV)
1. Smart View connected: does Android report the TV as a presentation display, and does mpv play full screen on it?
2. Does Miracast work on a network that isolates devices (Wi-Fi Direct bypasses the router)?
3. Where `ACTION_CAST_SETTINGS` lands on One UI 7/8.
4. Does the Wi-Fi Direct search list Roku, Fire TV and Samsung TVs as Miracast sinks?
5. USB-C to HDMI: resolution, HDR, audio passthrough with mpv.
6. DLNA push of a 4K HEVC MKV to a Samsung and an LG: start time, seek, subtitles, audio track.
7. Cast with the fMP4 remux: start time, HDR kept or not.
8. LG: `system.launcher/open` with an `ip:port` URL; the `MediaPlayer` web app.
