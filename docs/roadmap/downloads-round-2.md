# Downloads, round 2: one flow for every video, nothing left behind (plan)

The owner's trip-11 test on the S25 (2026-12-14) and the review behind this plan found the issues below. The owner's rules for the round:
- every kind of video (movie, series episode, anime, anything an add-on lists) downloads the same way;
- a download keeps only the video: the torrent's other files are neither listed nor kept.

## What happens today (measured and traced)
1. **Extras on disk and in the list.** A torrent's pieces span file boundaries, so the piece holding a video's first or last bytes also holds the posters, NFO images or screenshots beside it. Fetching the video writes them whole.
   - Downloads lists every file with data and no record of its own as "unkept" when it is over 1 MiB (`engine/unkept.go`, finding 55). That rule was meant for episodes streamed and never kept, so 2 MB images get rows, with Watch buttons, under "Other" (Stranger Things: `discart.png`, `folder.jpg`, `NFO.png`).
2. **Tested sources leave data forever.** Smart play tests sources with temporary records (2 min lease). When the lease lapses, `deleteDownload` finds the extras its boundary pieces wrote (`folderHasOtherData`). It keeps the folder under a **leftover marker** instead of deleting it, and the marker keeps the janitor off for good.
   - Oppenheimer's page tested a 4K source and left `Oppenheimer 2023 4K Screen 05.jpg` filed under the movie.
   - Deleting a kept video does the same: its extras stay, marked.
3. **Movies were second-class.** The streams page offered downloads only for a video with a season and episode number (fixed for movies in trip-11 by a special case, not by one rule).
   - The engine's names still say episode for every video: the state's `episodes`, `EpisodeDownload`, job kind `episode`, `useEpisode`.
   - An anime episode (kitsu ids, no season) would hit the same gate.
4. **A weak quality hangs, then downloads a dead source.** A download's race measures each step for up to a minute (`DownloadStepTimeout`). 480p with 4 seeders sat on "Choosing… / Connecting…" for 2+ minutes, then kept the best-seeded source "blind", although it never connected to anyone. It stayed at 0 peers, and no toast came.
5. **Sizes disagree.**
   - The toast adds up the add-on's advertised size (`src.Size`, from the stream title: 1.6 GB), while the banner and Downloads use the file's real size (1.7 GB).
   - The delete dialog showed a size from when it opened.
6. **A one-peer torrent stalls** (the DTS test from the Mac): `peers 1, unchoked 1, wires []`, nothing for 45 s even after the seeder restarted. The engine kept a dead peer and didn't redial. It's not reproduced on the PC yet.

## Measured on the PC (2026-12-14, Part 1)
- **The cache:** 14 torrent folders.
  - 4 have kept records: 86.6 GB, the owner's downloads.
  - 10 are **leftover folders from tested sources**, kept forever: 0.12 GB on disk (sparse `.part` files of tested slices), but 10 rows in Downloads ("Stopped (13)").
  - Extras beside kept videos: 6.2 MB (Stranger Things' art) plus a few `.txt` files.
- **The one-peer swarm:** a local tracker and webtorrent seeder, with the dev engine.
  - With nothing reading, the download stops at 12.4 of 21.4 MB, with 1 peer, unchoked, speed 0. That's the same signature as the phone's "stall", and it's normal: nothing wants more pieces.
  - With a reader, the whole file arrives in 1.5 s.
  - The phone's case (a DTS file, one peer, cast through ts-remux to the fake TV) works end to end on the PC: the full 26.6 MB is fetched by the TV in ~3 s.
  - So the phone's stall is something on the phone. It's traced there (the Mac session) before any change: no fix is guessed.

## Design
**One rule for what a download is:** one video of a title, keyed `metaId|videoId`, whatever the title's type. A season job is just many of them, and "next episode ahead" is one of them chosen for you.

1. **Videos, not episodes, in the contract.**
   - The engine's state `episodes` becomes `videos`, and `EpisodeDownload` becomes `VideoDownload`.
   - Job kind `episode` becomes `video`; the UI's `useEpisode` becomes `useVideoDownload`.
   - Season and episode stay optional fields: the record is named by them when present, by the title alone otherwise.
   - The streams page offers downloads for any video with a meta and video id, with no type checks.
   - Texts say "this video" or name the title.
   - **Downloads:** a title's group shows seasons only when its videos have them.
   - **Offline Watch** works the same for all (the Turbo add-on already serves movies; verify a movie end to end).
2. **A torrent's extras belong to its video.**
   - The engine tells a playable video from an extra: by extension and container (video types an add-on would stream), plus a size floor.
   - Extras are never listed: not as unkept rows, not under "Other". Their bytes count in their video's row, so the space still adds up.
   - Deleting a video deletes its folder's extras with it. When no video of the torrent remains, the whole folder goes. No leftover marker ever protects extras alone.
   - **Deleting extras while their video stays** is the one constraint:
     - the video's first and last pieces are shared with them;
     - the torrent library's file storage marks a piece incomplete if a file in it is missing;
     - so the video's first and last seconds would have to come from the swarm again, which breaks offline play.
     - **Option A (recommended):** extras live hidden exactly as long as their video, then go with it. It's safe and small: they're MBs.
     - **Option B:** delete them as soon as the video completes, and change our torrent fork (`deps/torrent`) so a piece's completion only needs the files someone wants. That's riskier: it touches piece verification. Owner's choice.
3. **Tested data goes with the test.**
   - A temporary record's lapse deletes all the data the test wrote when the torrent has no other record: video, extras, folder.
   - The leftover marker stays only for what it was made for: a folder from an earlier run that holds a real video. That's listed so you can delete it.
   - At start, folders holding only extras or tested slivers are deleted, not marked.
4. **A blind pick that never connects says so soon.**
   - Keeping the best-seeded source when none answered the speed test stays (the owner's earlier decision; the note shows).
   - The gap: a blind pick at 0 peers sat as "Downloading 0%" for minutes. The download's `stuck` state ("nothing arrived for a while") should apply within ~1 min for a file with no bytes yet, so Retry and the reason show.
   - Failing outright was tried and dropped: it would also fail torrents that only start slowly.
5. **One size everywhere:** jobs count the file's real size once the torrent's metadata is known. The add-on's size is an estimate shown only before that. The delete dialog reads live sizes.
6. **The one-peer stall:** doesn't reproduce on the PC (see Measured). Trace it on the phone with the same local swarm (the Mac session), with the engine's trace on, then fix where it belongs.

## Parts
1. **Measure:**
   - a local one-peer swarm on the PC (the stall);
   - a season-pack and a movie download with extras (what's written, listed and left after delete or expiry);
   - the chooser on a weak quality;
   - which files the AU7700's and S25's downloads have now.
2. **Engine:** extras and folder lifecycle (2), test data (3), dead-source rule and step time (4), real sizes (5), and the stall fix (6, after measuring).
3. **Contract rename** videos/`VideoDownload` (1), engine, generated types and UI in one commit, then the UI's one gate and texts.
4. **UI:** Downloads without extras, live sizes, the weak-quality hint, and the failed "no source connected" state.
5. **Tests:**
   - engine tests for extras and folder lifecycle, lapse, the dead-source rule, the movie and anime keys;
   - the downloads harness on PC;
   - the S25 through the Mac session: a movie, a season-pack episode, a weak quality, delete, offline Watch of a movie.
6. **Docs:** finding 59 (before and after), and the root `CLAUDE.md` downloads line.

## Decisions (owner, 2026-12-14)
- **Extras: Option A.** They're hidden and deleted with their video, so the video always plays offline in full.
- **Rename:** `episodes` → `videos` throughout (engine contract, generated types, UI).

## Done (2026-12-14)
- **Engine** (`bb619990c4`):
  - extras (`playableVideo`, upstream's `videoExts`) are never listed and never keep a folder;
  - test residue (under 256 MB of video) is deleted when the lease lapses and at start;
  - jobs count real sizes (`keptSize`);
  - an active download with no byte in 3 min is stuck.
- **Contract rename** (this commit):
  - `episodes` becomes `videos`, `EpisodeDownload` becomes `VideoDownload`, `EpisodeState` becomes `VideoState`, `EpisodeKey` becomes `VideoKey`;
  - job kind `episode` becomes `video`, `JobEpisode` becomes `JobOutcome`, and `DownloadJob.episodes` becomes `videos` (gopls renames, then the JSON names);
  - in the UI, `useEpisode`, `useEpisodeState` and `useEpisodes` become `useVideoDownload`, `useVideoState` and `useVideoDownloads`; `downloadText.ts`.
  - The season plan's `episodes` (a season's rows) keeps its name: it is about a season.
- **UI:**
  - any video with a meta and video id downloads; there's no type check;
  - toasts name the quality only for a video without a season.
- **Not done:**
  - extras' bytes counted into their video's row (MBs; the disk total still counts them under "other files");
  - the one-peer stall on the phone (waiting on the Mac session's trace).
