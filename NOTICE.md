# Licences

Stremio Turbo combines several projects, and each folder keeps its own project's licence. Changes made inside a folder are under that folder's licence.

| Folder | Project | Licence |
|---|---|---|
| `ui/` | [Stremio/stremio-web](https://github.com/Stremio/stremio-web) | GPL-2.0 ([ui/LICENSE.md](ui/LICENSE.md)) |
| `engine/` | [rivulet-kodi/rivulet-engine](https://github.com/rivulet-kodi/rivulet-engine) | MIT ([engine/LICENSE](engine/LICENSE)) |
| `deps/torrent/` | [anacrolix/torrent](https://github.com/anacrolix/torrent) | MPL-2.0 ([deps/torrent/LICENSE](deps/torrent/LICENSE)) |
| `deps/go-utp/` | [anacrolix/go-utp](https://github.com/anacrolix/go-utp) | MPL-2.0 ([deps/go-utp/LICENSE](deps/go-utp/LICENSE)) |
| `apps/windows/` | [Stremio/stremio-shell-ng](https://github.com/Stremio/stremio-shell-ng) | GPL-3.0 ([apps/windows/LICENSE.md](apps/windows/LICENSE.md)) |
| `apps/shared/` | the same: its code that the Linux app uses too | GPL-3.0 ([apps/shared/LICENSE.md](apps/shared/LICENSE.md)) |
| `apps/linux/` | ours, built on `apps/shared/` | GPL-3.0 ([apps/linux/LICENSE.md](apps/linux/LICENSE.md)) |

Everything else in this repository (the root files, `scripts/`, `docs/`, `research/`) is Copyright (C) 2026 Bruno Kinast and licensed under the GNU General Public License, version 2: see [LICENSE](LICENSE).

The installer also ships libmpv and ffmpeg/ffprobe, downloaded at build time under their own licences; `scripts/binaries.json` pins them. The Linux package ships libmpv built from `deps/mpv` (GPL-2.0-or-later) with [libplacebo](https://libplacebo.org) (LGPL-2.1-or-later) linked in; `scripts/libmpv-linux.sh` pins it.
