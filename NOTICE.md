# Licences

Stremio Turbo is licensed under the GNU General Public License, version 3: see [LICENSE](LICENSE). Copyright (C) 2026 Bruno Kinast and contributors.

That covers everything here except the original projects' folders below, which keep their own licences, also for the changes we make in them.

| Folder | Project | Licence |
|---|---|---|
| `ui/` | [Stremio/stremio-web](https://github.com/Stremio/stremio-web) | GPL-2.0 ([ui/LICENSE.md](ui/LICENSE.md)) |
| `engine/` | [rivulet-kodi/rivulet-engine](https://github.com/rivulet-kodi/rivulet-engine) | MIT ([engine/LICENSE](engine/LICENSE)) |
| `deps/torrent/` | [anacrolix/torrent](https://github.com/anacrolix/torrent) | MPL-2.0 ([deps/torrent/LICENSE](deps/torrent/LICENSE)) |
| `deps/go-utp/` | [anacrolix/go-utp](https://github.com/anacrolix/go-utp) | MPL-2.0 ([deps/go-utp/LICENSE](deps/go-utp/LICENSE)) |
| `apps/windows/` | [Stremio/stremio-shell-ng](https://github.com/Stremio/stremio-shell-ng) | GPL-3.0 ([apps/windows/LICENSE.md](apps/windows/LICENSE.md)); some of its files are in `apps/shared/` |
| `deps/mpv/` | [mpv-player/mpv](https://github.com/mpv-player/mpv) | GPL-2.0-or-later as we build it ([deps/mpv/LICENSE.GPL](deps/mpv/LICENSE.GPL), [deps/mpv/Copyright](deps/mpv/Copyright)) |

The installer also ships libmpv and ffmpeg/ffprobe, downloaded at build time under their own licences; `scripts/binaries.json` pins them. The Linux package ships libmpv built from `deps/mpv` (GPL-2.0-or-later) with [libplacebo](https://libplacebo.org) (LGPL-2.1-or-later) linked in; `scripts/libmpv-linux.sh` pins it.
