# Upstreams

Every folder below holds an original project with its full history, plus our changes. `mise run sync` (`scripts/sync-upstreams.ps1`) merges each one's latest code; `mise run check-upstreams` reports what isn't merged yet, and the Release workflow refuses to release until everything is.

| Folder | Original project | Branch | Licence | Notes |
|---|---|---|---|---|
| `ui/` | [Stremio/stremio-web](https://github.com/Stremio/stremio-web) | `development` | GPL-2.0 | Also kept on the latest [`@stremio/stremio-core-web`](https://www.npmjs.com/package/@stremio/stremio-core-web). |
| `engine/` | [rivulet-kodi/rivulet-engine](https://github.com/rivulet-kodi/rivulet-engine) | `main` | MIT | An open-source replacement for Stremio's closed `server.js`. |
| `deps/torrent/` | [anacrolix/torrent](https://github.com/anacrolix/torrent) | `master` | MPL-2.0 | Used by `engine/` through a `replace` in its `go.mod`. |
| `deps/go-utp/` | [anacrolix/go-utp](https://github.com/anacrolix/go-utp) | `master` | MPL-2.0 | Used by `deps/torrent/` and `engine/` through `replace`s. |
| `apps/windows/`, `apps/shared/` | [Stremio/stremio-shell-ng](https://github.com/Stremio/stremio-shell-ng) | `main` | GPL-3.0 | Filtered: binaries (libmpv, ffmpeg, `server.js` and its runtime) are left out; `scripts/build.ps1` downloads the media binaries we ship, pinned in `scripts/binaries.json`. The filter is deterministic, so later syncs merge normally. Files keep upstream's line endings (some are CRLF). |

`apps/android/`, `apps/linux/` and `apps/contract/` are ours, with no original project. `apps/shared/` also has a few files of ours.

Upstream's own `.github/` folders (`ui/.github`, `engine/.github`) and `engine/.agents` are kept so syncs merge cleanly, but they're dormant here: GitHub runs only the root `.github`.

## Syncing by hand
A folder is merged with a subtree merge, which keeps the upstream history and lands its tree under the folder:

```
git fetch up-web development
git merge -s subtree -Xsubtree=ui up-web/development
```

Remotes are `up-web` (`ui/`), `up-server` (`engine/`), `up-torrent` and `up-utp` (`scripts/Upstreams.psm1`). The shell goes through the filter first; `sync-upstreams.ps1` does it (it needs `pip install git-filter-repo`).

The shell's files aren't all in one folder here: the ones the Linux app uses too are in `apps/shared/`. `$ShellMap` in `scripts/Upstreams.psm1` says where each of them is, and every other file, a new one too, goes to `apps/windows/`. So the script doesn't merge it as a subtree: it makes the same three-way merge on trees that have every file where we keep it (`Merge-Upstream`). Conflicts, `git merge --abort` and `git blame` work as in any merge. Moving one of Stremio's files means adding it to the map in the same commit.

Its `Cargo.lock` isn't merged, because the desktop apps share `apps/Cargo.lock`: the script adds what the merged manifest asks for.

## Sending a change back upstream
`git subtree split --prefix=engine -b engine-only` gives a branch with only that folder's history, at the original project's paths. Push it to a fork of the original project and open a pull request from there.
