# 56. Downloads after the cleanup: one episode state, one race

**Date:** 2026-12-10, the night after finding 55.

**Checked on:**
- the S25, with part 1;
- the Android emulator (on a fresh install, until it ran out of space);
- the Windows app, with the whole cleanup (`docs/roadmap/downloads-plans/`).

## What changed
- **Tests have owners** (`play/tests.go`). A test download goes only when the last race using it lets go: a page, a download, the next-episode race or a swap. Owners are per race run.
- **A page's session is its episode's.** The id comes from metaId and videoId, and the session outlives its page for 2 minutes. A page that comes back finds its race and tests.
- **A download is the page race's other outcome** (`play/download.go`):
  - It reuses what the background race measured.
  - It races only the asked quality. It doesn't step down (the owner, 12-10).
  - It allows 60 s per step instead of 20, so a cold torrent can get its metadata.
  - It keeps a blind fallback's test, and names the blind pick.
  - It outlives its page, and has Cancel and "Download fastest now".
- **Guards.** One download per episode and quality: `already_choosing`, `already_downloading`, `on_disk`.
- **Failures carry a reason** (`no_source`, `no_space`, `no_metadata`, `keep_failed`) and stay until dismissed. A cancel ends quietly.
- **`episodes` in the state document** is the one reading of an episode's download that every surface shows:
  - the streams page's banner and race panel;
  - the episode list's chip;
  - the season button;
  - the nav badge;
  - the Downloads screen's "Starting" section;
  - Android's notifications ("Choosing the best source…" with Cancel, and failures).
- **Slivers.** A file whose only data is a recorded neighbour's boundary piece isn't listed, and goes with its folder. Deleting a leftover next to a download keeps the bytes it shares with its neighbours.
- **The log.** The announcer warning is at most once per torrent per minute, naming its stale fields.

## Measured

| | Before (finding 55, S25) | After part 1 (S25) | After the cleanup (Windows, emulator) |
|---|---|---|---|
| Tests dropped by a page leaving | every close (13 drops in a 2-min replay) | 0 (drops only after the job ended) | 0 |
| Download measured its sources | no (blind, 50 s) | no (blind: 20 s too short for cold torrents) | yes: 3 candidates, leader 74× on 720p, kept in ~8 s |
| Leaving and returning mid-race | race lost, then nothing shown | race kept | race panel or banner shown ("Downloading 720p · 39% · 11.7 MB/s · 1 min left") |
| Unkept sliver rows | 3–4 | 0 | 0 |
| Announcer log lines | 463 of 1,530 | 4 in 2 min | — |

## Found while checking
- **The emulator:** a returning page's background race cancelled the download (its streams reload, and the likely quality's race started over the download's). A background race no longer replaces a race someone waits on. `TestDownloadSurvivesThePageComingBack` fails without the fix.
- **The Windows app showed a months-old UI.** A service worker registered by an earlier build kept serving its files: builds installed with the app have none, and the page that would unregister it never loaded. Builds without a worker now serve a `service-worker.js` that removes itself. Checked by installing a worker build, then the new build: the worker was gone on first launch.
- **The emulator's 6 GB disk:** a 123 MB APK no longer installs beside the other projects' apps. The phone and Windows checks cover the rest.

## Still to check on the S25 (`docs/roadmap/downloads-plans/phone-checks.md`)
The whole flow with the final build, and the choosing notification in the background.
