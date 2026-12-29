<p align="center">
  <img src="docs/readme/banner.png" alt="Stremio Turbo: Stremio for Windows, rebuilt for speed. A close-up of the quality picker: tiers with their seeders." width="100%">
</p>

<p align="center">
  <b>Stremio for Windows, Android and Linux, rebuilt for speed.</b><br>
  It races the sources and plays the fastest one that keeps up, on a faster open-source torrent engine,<br>
  and casts to the TV in the room with nothing to install on it.
</p>

<p align="center">
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest"><img src="https://img.shields.io/github/v/release/brunokinast/stremio-turbo?style=flat-square&label=release&color=6b5cf0" alt="Latest release"></a>
  <a href="https://github.com/brunokinast/stremio-turbo/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/brunokinast/stremio-turbo/ci.yml?branch=main&style=flat-square&label=tests" alt="Tests status"></a>
  <img src="https://img.shields.io/badge/Windows%2010%20·%2011-x64-171a21?style=flat-square" alt="Windows 10 and 11, x64">
  <img src="https://img.shields.io/badge/Android%2010+-arm64-171a21?style=flat-square" alt="Android 10 and later, arm64">
  <img src="https://img.shields.io/badge/Fedora%2045-x64-171a21?style=flat-square" alt="Fedora 45, x64">
  <img src="https://img.shields.io/badge/licence-GPL--3.0-171a21?style=flat-square" alt="Licence: GPL-3.0">
</p>

<hr>

<p align="center">
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest/download/StremioTurbo-x64.exe"><img src="docs/readme/button-download.png" alt="Download for Windows" height="60"></a>
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest/download/StremioTurbo-android.apk"><img src="docs/readme/button-download-android.png" alt="Download for Android" height="60"></a>
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest/download/StremioTurbo-fedora.rpm"><img src="docs/readme/button-download-fedora.png" alt="Download for Fedora" height="60"></a>
</p>

<p align="center"><sub>Windows Defender may flag the installer: it isn't code-signed yet. The Windows app updates itself, and every update is verified.<br>On Android, install the APK (allow installs from your browser or files app); a newer APK installs over it, keeping your downloads.<br>On Fedora, <code>sudo dnf install ./StremioTurbo-fedora.rpm</code>; most video also needs RPM Fusion's <code>ffmpeg</code> (<a href="apps/linux/README.md">what it needs, and what it lacks</a>).<br><a href="#how-its-built">How it's built ↓</a></sub></p>

<hr>

<br>

## Features

The same app everywhere: every feature below works on Windows and on Android, and the Linux app shares them all but [a few](apps/linux/README.md#not-there).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-race-dark.gif">
  <img src="docs/readme/card-race-light.gif" alt="Races the sources: press Play on a quality and its top three sources are tested live; the best one that keeps up (at least 1.25× the speed the video needs) plays, and if none does it steps down a quality and says why. The clip shows three 4K DV sources racing and the 11.9 GB one winning at 5.1×." width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-engine-dark.png">
  <img src="docs/readme/card-engine-light.png" alt="A faster engine: fixes in the uTP transport, the request queue, storage and peer dialling, each measured before and after. Downloaded in the first minute of a fresh 4K HDR episode, median run: Turbo 27.2 MB/s, qBittorrent 15.8, official Stremio 3.3; 8× the official app." width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-resume-dark.gif">
  <img src="docs/readme/card-resume-light.gif" alt="Resume at once: the top of Continue Watching is prepared in the background, so Resume shows the picture in about a second; a source that falls behind is swapped mid-episode at the same second." width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-downloads-dark.gif">
  <img src="docs/readme/card-downloads-light.gif" alt="Downloads: an episode or a whole season, each from its fastest source; the next episode downloads while you watch, and downloads finish after the app is closed. The clip scrolls the Downloads screen and switches its tabs." width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-android-dark.png">
  <img src="docs/readme/card-android-light.png" alt="On your phone too: the same app on Android, with the same source race, downloads and resume, over mpv with HDR10 and Dolby Vision; downloads go on in the background on Wi-Fi. The picture shows the Android app's home and a show's page." width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/card-cast-dark.png">
  <img src="docs/readme/card-cast-light.png" alt="Cast to the TV in the room: it finds the TVs on the Wi-Fi with nothing to install on them (the TV's own player, Google Cast, LG, its browser); a file the TV can't play goes as a converted copy, and the app says so. The picture shows a TV playing a film and the phone as its remote." width="100%">
</picture>

**Casting, in more detail.** The phone (or the PC) downloads and serves the video; the TV fetches it over the Wi-Fi.

| | How | What it gets |
|---|---|---|
| **The TV's own player** | DLNA, on almost every smart TV (Samsung, LG, Sony, Philips, Hisense…) | The original file when the TV can play it (4K HDR included). Otherwise a converted copy, chosen from the formats the TV lists, and the controller says why. Subtitles, seeking, volume and the TV's remote follow. |
| **Google Cast** | Chromecast, Google TV and Android TVs | The file when the receiver plays it, else an HLS copy |
| **LG** and **the TV's browser** | an LG TV's browser opened by the app, or an address typed on any TV | The file, or an HLS copy for what a browser can't play |
| **The TV's media app** | the app shows up as a media server, "Stremio Turbo" | the file, browsed from the TV |
| **Mirroring** (Android) | Smart View or an HDMI adapter: the app's player draws on the TV | mpv's picture (SDR when mirroring) |

Leave the player while the TV plays and a mini bar follows you through the app. If the TV finishes an episode with binge watching on, the next one starts on the TV. Only what you cast is reachable on the Wi-Fi, and only while it plays.

<br>

## How fast

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/stats-dark.png">
  <img src="docs/readme/stats-light.png" alt="A fresh 4K HDR episode on a healthy swarm: 4.2 s from click to first frame (official 4.7 s); 8× the download speed (27.2 vs 3.3 MB/s); 2.3 s frozen in the first minute (official 4.2 s). Thin swarm: 4.0 s vs 5.8 s, 12.8 vs 3.0 MB/s." width="100%">
</picture>

On a thin swarm (about 40 peers) Turbo starts in **4.0 s** against the official app's 5.8 s, and downloads at 12.8 MB/s against 3.0 (qBittorrent 7.5).

<sub>Median of 6 runs per client, each starting fresh with nothing cached, in rotating order; the same player (the app's mpv) plays for Stremio and Turbo. qBittorrent has no player: its line is the same torrent downloading.</sub>

Every run, and how fair the test is: [BENCHMARK.md](BENCHMARK.md).

<br>

## How it's built

Every layer of Stremio, forked, improved and shipped as a Windows installer, an Android app and a Fedora package. All three host the same UI and engine; what differs is a capability in their bridge, never a fork of a feature.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/stack-dark.png">
  <img src="docs/readme/stack-light.png" alt="Four layers, shipped as a Windows installer, an Android APK and a Fedora package. Windows, Android and Linux apps (Windows a fork of stremio-shell-ng, the others new): mpv in all, one bridge contract, signed updates. Web UI (fork of stremio-web): races the sources, downloads, swaps a slow source mid-episode. Streaming server (rivulet-engine, replacing Stremio's closed server.js): live source tests, casts to TVs. Torrent engine (fork of anacrolix/torrent and go-utp): 8× download speed, uTP acks the whole reorder buffer, the player's bytes first." width="100%">
</picture>

**A few decisions worth a look**

- **Fix the cause in the layer that owns it.** No patch scripts or runtime workarounds: each change is a normal commit in its fork. ([UPSTREAMS.md](UPSTREAMS.md))
- **Prove it in a lab first.** A 150 ms relay with a real libtorrent sender showed uTP's 30-packet selective ack freezing a stream once per lost packet; acking the whole reorder buffer removed it. ([lab](research/findings/10-lab-results.md), [fix](research/findings/12-transport-fixes.md))
- **Only the player's bytes are urgent.** The chunks mpv needs are asked for first, by deadline, and taken from a slow peer once overdue. ([start-up reads](research/findings/14-startup-reads.md), [critical chunks](research/findings/15-critical-chunks.md))
- **Measure the real TV.** Casting was built against a Samsung measured request by request: it spells MKV `video/x-mkv`, plays DTS silent while reporting PLAYING, and tells why a load stopped. The app follows the TV's own events and format list. ([finding 58](research/findings/58-samsung-au7700.md))
- **One health rule for every choice.** 1.25× playback speed picks the source, prepares the next episode, triggers a switch and chooses download sources. ([the picker](research/findings/36-one-picker-next-slot-switching.md))

**Always ahead of the official app.** A release can't be built until every original project's latest code is merged and CI has passed on that exact code ([release workflow](.github/workflows/release.yml)).

**Quality.** About 2,400 tests (Go, Jest, Rust, Kotlin) on every change, run by CI for the folders it touches, plus the race detector on the engine and a bridge conformance run inside each app; 57 findings documents with before-and-after numbers.

**Stack.** Go · Rust · Kotlin · React · TypeScript · WebView2 · Android WebView · WebKitGTK · mpv · FFmpeg · anacrolix/torrent · Inno Setup · GitHub Actions

<br>

## Build it

Needs [mise](https://mise.jdx.dev) (it installs the pinned Node, pnpm, Go, Rust and Java from `mise.toml`), the MSVC build tools and Inno Setup 6; the Android app also needs the Android SDK and NDK (`ANDROID_HOME`). The Linux app needs the packages [its README](apps/linux/README.md) lists.

```
mise install         # the pinned toolchains
mise run test        # every folder's checks (test:ui, test:go, test:windows or test:linux, test:android)
mise run test:contract windows  # the bridge, run inside an app (apps/contract)
mise run build       # installer in out/ (-Version x.y.z, -NoSign)
mise run build:android  # the Android APK (-Abi arm64-v8a for a phone only)
mise run build:linux    # the Linux app in out/linux/stage (-Rpm for the Fedora package)
mise run dev         # the app against the web dev server
mise run sync        # merge every original project's latest code
mise run release x.y.z  # CI-checked main, built and published by the Release workflow
```

Licensed under [GPL-3.0](LICENSE), except the original projects' folders, which keep their own licences (`ui/`, `engine/`, `deps/`): see [NOTICE.md](NOTICE.md). Upstreams and how to sync them: [UPSTREAMS.md](UPSTREAMS.md).

<br>

<p align="center"><sub>Unofficial: not affiliated with Stremio. Stremio Turbo ships no content; what you can watch comes from the add-ons you install.<br>Made by <a href="https://github.com/brunokinast">Bruno Kinast</a></sub></p>
