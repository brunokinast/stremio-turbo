<p align="center">
  <img src="docs/readme/banner.png" alt="Stremio Turbo: Stremio for Windows, rebuilt for speed. A close-up of the quality picker: tiers with their seeders." width="100%">
</p>

<p align="center">
  <b>Stremio for Windows, rebuilt for speed.</b><br>
  It races the sources and plays the fastest one that keeps up, on a faster open-source torrent engine.
</p>

<p align="center">
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest"><img src="https://img.shields.io/github/v/release/brunokinast/stremio-turbo?style=flat-square&label=release&color=6b5cf0" alt="Latest release"></a>
  <a href="https://github.com/brunokinast/stremio-turbo/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/brunokinast/stremio-turbo/ci.yml?branch=main&style=flat-square&label=tests" alt="Tests status"></a>
  <img src="https://img.shields.io/badge/Windows%2010%20·%2011-x64-171a21?style=flat-square" alt="Windows 10 and 11, x64">
  <img src="https://img.shields.io/badge/licence-GPL--2.0%20·%20MIT%20·%20MPL--2.0-171a21?style=flat-square" alt="Licences: GPL-2.0, MIT, MPL-2.0">
</p>

<hr>

<p align="center">
  <a href="https://github.com/brunokinast/stremio-turbo/releases/latest/download/StremioTurbo-x64.exe"><img src="docs/readme/button-download.png" alt="Download for Windows" height="60"></a>
</p>

<p align="center"><sub>Windows Defender may flag the installer: it isn't code-signed yet. The app updates itself, and every update is verified.<br><a href="#how-its-built">How it's built ↓</a></sub></p>

<hr>

<br>

## Features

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

Every layer of Stremio, forked, improved and bundled into one installer.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/readme/stack-dark.png">
  <img src="docs/readme/stack-light.png" alt="Four layers in one installer. Windows app (fork of stremio-shell-ng): starts and adopts the server, mpv, ed25519-signed updates. Web UI (fork of stremio-web): races the sources, downloads, swaps a slow source mid-episode. Streaming server (rivulet-engine, replacing Stremio's closed server.js): open source, downloads API, live source tests. Torrent engine (fork of anacrolix/torrent and go-utp): 8× download speed, uTP acks the whole reorder buffer, the player's bytes first." width="100%">
</picture>

**A few decisions worth a look**

- **Fix the cause in the layer that owns it.** No patch scripts or runtime workarounds: each change is a normal commit in its fork. ([UPSTREAMS.md](UPSTREAMS.md))
- **Prove it in a lab first.** A 150 ms relay with a real libtorrent sender showed uTP's 30-packet selective ack freezing a stream once per lost packet; acking the whole reorder buffer removed it. ([lab](research/findings/10-lab-results.md), [fix](research/findings/12-transport-fixes.md))
- **Only the player's bytes are urgent.** The chunks mpv needs are asked for first, by deadline, and taken from a slow peer once overdue. ([start-up reads](research/findings/14-startup-reads.md), [critical chunks](research/findings/15-critical-chunks.md))
- **One health rule for every choice.** 1.25× playback speed picks the source, prepares the next episode, triggers a switch and chooses download sources. ([the picker](research/findings/36-one-picker-next-slot-switching.md))

**Always ahead of the official app.** A release can't be built until every original project's latest code is merged and CI has passed on that exact code ([release workflow](.github/workflows/release.yml)).

**Quality.** About 2,200 tests (Jest, Go, Rust) on every change, run by CI for the folders it touches; 44 findings documents with before-and-after numbers.

**Stack.** Go · Rust · React · TypeScript · WebView2 · mpv · anacrolix/torrent · Inno Setup · GitHub Actions

<br>

## Build it

Needs [mise](https://mise.jdx.dev) (it installs the pinned Node, pnpm, Go, Rust and Java from `mise.toml`), the MSVC build tools and Inno Setup 6; the Android app also needs the Android SDK and NDK (`ANDROID_HOME`).

```
mise install         # the pinned toolchains
mise run test        # every folder's checks (test:ui, test:go, test:windows, test:android)
mise run test:contract windows  # the bridge, run inside an app (apps/contract)
mise run build       # installer in out/ (-Version x.y.z, -NoSign)
mise run dev         # the app against the web dev server
mise run sync        # merge every original project's latest code
mise run release x.y.z  # CI-checked main, built and published by the Release workflow
```

Each folder keeps its project's licence (`ui/` GPL-2.0, `engine/` MIT, `deps/` MPL-2.0; Stremio's shell states none), and the rest of the repository is GPL-2.0: see [NOTICE.md](NOTICE.md) and [LICENSE](LICENSE). Upstreams and how to sync them: [UPSTREAMS.md](UPSTREAMS.md).

<br>

<p align="center"><sub>Unofficial: not affiliated with Stremio. Stremio Turbo ships no content; what you can watch comes from the add-ons you install.<br>Made by <a href="https://github.com/brunokinast">Bruno Kinast</a></sub></p>
