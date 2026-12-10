# Downloads and smart play: design and architecture cleanup

## Context
**What happened.** On the S25 (2026-12-09), the owner tried to download one episode and got chaos. In their words: "it says 'Choosing a source...', no indicator of what's happening (why doesn't it follow the same racing thing?) … came back … now it's downloading a bunch of random episodes … no indicator that it was downloading S6E6 … clicked it again, now it's downloading again? … feels like vibe coded slop … are things even working together?" They asked for design and architectural passes toward "good design, architecture, simplicity".

**The bar:**
1. The user always knows what is happening to an episode's download, wherever they look.
2. One tap does one predictable thing: no duplicates, no surprise episodes.
3. Play and Download are one system: the same race and the same look.
4. The code ends up simpler, not with another layer on top.

**Timing.** Everything lands before the trip on Fri 2026-12-11 (owner: "we have time for a full cleanup"). Every commit leaves a working phone build.

**How this plan was made.** From the engine log and `/state` on the phone, four read-only audits (engine play, engine downloads, UI state, UX inventory), my own reading of the code, and an adversarial review. The review's blockers are folded in.

## What happened (evidence)
- **First failure.** At 02:26:47 UTC, ⬇ on S6E6 started job #1. Its race measured nothing (`rate: null`), and it ended "failed" with no reason. The page only ever said "Choosing a source…".
- **Probable cause** (a hypothesis: nothing logs it):
  - The UI makes a new page session id per mount (`ui/src/smartPlay/useSmartPlay.ts:82`).
  - Leaving the page ends the session, and its race drops its test downloads (`engine/internal/play/race.go:268`). When a torrent's last record is dropped, the torrent is purged (`engine/internal/engine/downloads.go:914`).
  - Jobs and pages share test records by file key, so the job's tests vanished: no bytes, so no rate.
  - `ChooseWinner` then picked blind (`play/season.go:238`). `Keep` reloaded the torrent and waited for metadata (`ErrDownloadNoMetadata` after 30 s), or failed fast.
  - `runJob` discards that error (`play/jobs.go:357`). The UI swallows `startJob` errors, including `no_session`.
- **Page churn.** E6's page opened and closed 6 times in 40 s; each time, 3 torrents were added and then purged.
- **Job #2 kept E6 from the season pack** without measuring anything, so it was a blind pick too.
- **Continue Watching opens the library's `video_id`, S6E1** (confirmed on the phone). Two jobs started there and kept E1 twice: nothing refuses a duplicate (`jobs.go:196` dedupes only by job id).
- **E2 and E5 in Downloads are piece-boundary bytes of the kept files.**
  - Deleting such a sliver must invalidate the shared piece. `markIncompletePieces` (`deps/torrent/storage/file-piece.go:150`) is right to do so.
  - The kept file then re-downloads that piece, which recreates the sliver.
  - Deleting a *real* leftover next to a complete kept file silently breaks that file's boundary piece. In a weak swarm, that is data loss.
- **Returning to the page showed nothing:**
  - The tier rows show a record only if its file is one of the page's current sources (`ui/src/smartPlay/QualityRows.tsx:59,76`); otherwise every ⬇ goes blank.
  - Five clients each derive "this episode's download" differently: QualityRows, the episode list, SeasonDownload, the nav badge, and Android's `DownloadNotices.kt`.
  - The background race's progress is never published (`play/session.go:646`).
- **Jobs are the only flow with their own race (`raceWave`, `jobs.go:419`).** Play, the next-episode download and the swap all use `Race`. Jobs also have no cancel; finding 37 claims they do.
- **Keep-alive:**
  - `keepAlive: downloads` counts test downloads (`engine/internal/api/state.go:64`).
  - A download race in progress adds nothing to keep-alive and has no notification.
- **Log noise:** 463 of 1,530 log lines are one announcer warning (`deps/torrent/client-tracker-announcer.go:521`), with no rate limit.
- **Dead or duplicated code:**
  - dead: `Service.Touch`, `useRecordsFor`, the `downloads.ts` wrappers;
  - duplicated: two `owns` helpers, two scrape-merges, five "is moving" rules, three percent formulas.
- **Vocabulary:** choosing / finding / testing / racing, and download / keep / save.

## Design (decided up front; visuals in Part 3)
- **The page session is the episode's session.**
  - Its id is deterministic (`page:<metaId>:<videoId>`), and leaving starts a 2-minute grace instead of closing it.
  - A page that comes back reattaches to the same race and tests, with no add/purge churn.
  - Guards become a lookup by key.
- **Download is a second outcome of the same race.**
  - `run.outcome` is `play` or `download`.
  - `POST /play/{id}` takes `download` (a tier, or a specific file), `cancel` and `leader`.
  - A pending download outlives its page, as a handoff already does (`session.go:606`).
  - A download race tests from the start of the file (fraction 0), not from the resume point. It keeps the first healthy source, as the next-episode download already does (`play/watch.go:353,372`).
  - Every race in progress is published, background ones included, with its outcome.
- **Seasons keep their wave plan** (one test per torrent across episodes, which `Race` can't do). `raceWave` stays for seasons only, fixed:
  - its tests get owners;
  - it uses `RateMeter`;
  - failures carry reasons;
  - each episode's candidates are published as `CandidateView`.
- **The next-episode download (`fillNext`)** registers as its episode's download race, so guards, `episodes` and notifications see it. The swap stays internal.
- **`episodes` in the state document,** keyed `metaId:videoId`.
  - Built once per document from sessions, season jobs and records; the records are fetched once, outside the service lock.
  - Fields:
    - `state`: `choosing | downloading | waiting | paused | stuck | failed | done`;
    - `race` (`RaceView`, with its outcome);
    - record key, `progress`, `rate`, `eta`, quality label;
    - `reason`, `copies`, `origin` (`manual | season | next | play`).
  - Seasons aggregate it.
  - Every client reads only this: UI surfaces, the nav badge, Android notifications.
- **Blind picks are named.** "Kept without a speed test (best seeded)" (owner rule: inform on automatic decisions).
- **Failures live in memory on the episode** until dismissed or retried.
  - Reasons: `no_source`, `too_slow`, `no_space`, `no_metadata`, `disk_error`, `no_session`, `cancelled`.
  - Android's failure notification covers the app being closed.
  - Not written to `downloads.json`: a record with no file breaks the loader (`downloads.go:174`) and every consumer.
- **Guards per tier or file:**
  - the same tier or file already choosing or downloading returns `already_downloading`, which the UI shows;
  - a copy on disk in another quality returns `other_quality_on_disk`, and the UI asks "1080p is on disk, also download 4K?".

## Part 0: Instrument and reproduce
- **Engine logs** (Info level, permanent):
  - the winner choice (measured or blind);
  - every `Keep` and `Test` error;
  - refusals (`no_session` and others);
  - `Drop`, with its owner.
- **Rate-limit the announcer line** to once per torrent per minute, with only the fields that differ. Finding its missing trigger goes on the roadmap.
- **Go test** (fake host, as in `play/jobs_test.go`): the page ends, the job's tests are dropped, `Keep` fails. It is a failing test that Parts 1–2 turn green.
- **`research/lab/android/dlrepro.mjs`** (CDP, like `research/lab/player/appplay.mjs`) replays the incident on the S25. It prints counters:
  - failures without a reason;
  - blind picks;
  - duplicate copies;
  - sliver rows;
  - add/purge cycles;
  - log lines per minute.

  It is for observing only, since the swarm varies; the Go tests are the gate.
- **Finding:** `research/findings/55-download-flow.md`.

## Part 1: Engine correctness
1. **Test ownership inside `play`.** A refcount per file key: `Drop` removes the record only when its last owner lets go.
   - A step's losers still go at once (`race.go:276`).
   - The grace period applies only to a page that leaves.
   - The `RaceHost` interface is unchanged.
2. **Deterministic page session id with the grace period,** with the UI id change in the same commit.
3. **Guards** in `StartJob` and the `download` command, per tier or file; new error codes.
4. **Typed failure reasons,** kept in memory; `job.error` is always set.
5. **Slivers** (`engine/internal/engine/unkept.go`, `downloads.go`):
   - **Listing:** hide files whose data lies only in pieces shared with a *kept* file of the same torrent. Checked live; a file stays visible without metainfo; files smaller than a piece count as slivers.
   - **Deleting a kept file** removes its orphaned slivers.
   - **`RemoveUnkept`** deletes only a leftover's interior pieces and keeps the shared ends, so the neighbour stays complete.
6. **Keep-alive** counts kept records that are fetching plus download races in progress, and no longer test downloads.
7. **Cleanups:**
   - delete `Touch`;
   - one `owns` and one scrape-merge helper;
   - `Downloader.Record(ih, idx)` for `Drop`, `Kept` and `Completed` (`engine/internal/api/play.go`);
   - records fetched once per state document.
- **Checks:** Go tests per item; Part 0's test green; `mise run test:go`; the repro counters drop.

## Part 2: Engine: download as a race outcome, the `episodes` view
1. **Downloads as a race outcome:**
   - `run.outcome`;
   - `download`, `cancel` and `leader` on `POST /play/{id}`;
   - a pending download outlives its page;
   - background race published;
   - start fraction 0 for downloads;
   - blind picks named.
2. **Shims:** the `episode` and `keep` job kinds become shims onto the session's `download` until Part 4 removes them. The UI keeps working throughout.
3. **Season jobs:** `raceWave` fixed (owners, `RateMeter`, reasons, `CandidateView`). Retry becomes a `download` that excludes the stalled file.
4. **`fillNext`** registers its race as the episode's download race.
5. **The `episodes` view** and season aggregates; `mise run gen`.
6. **Last, only if all of the above is green:** move the season chooser out of `jobs.go`, and split the job state type from the episode state type.
- **Checks:** Go tests for:
  - both outcomes;
  - reattaching within the grace period;
  - a pending download after leaving;
  - the shims;
  - the guards;
  - `fillNext` visibility;
  - season aggregation.

  Plus `test:go` and the repro script.

## Part 3: UI design pass (the owner picks from previews)
A local HTML preview page at phone and desktop widths, with real strings.
- **Where a download's race shows:**
  - (A) inline in the quality row;
  - (B) Play's race panel replacing the list, which returns when you come back;
  - (C) a per-episode sheet.

  I recommend B.
- **The ⬇ control's states on every tier row:**
  - ⬇;
  - a ring with ✕ while choosing;
  - a ring with % while downloading;
  - ✓ on disk;
  - ⚠ with the reason.

  Plus the "also download 4K?" prompt.
- **Episode list chip and Season button,** one look per state.
- **Downloads screen:**
  - sections: Choosing, Downloading, Paused or stuck, Failed, On disk, Leftover data (collapsed, with Clean up);
  - test downloads hidden;
  - origin tags;
  - a "2 copies" chip;
  - a visible Select button on the phone.
- **Streams page header:** the show name, a large "S6 · E6" and the title. "Continue · S6 E1" when the page was opened directly on the library's resume episode. The page already knows both: `fromVideos` and `libraryItem.state.video_id`.
- **Vocabulary:**
  - Download;
  - "Choosing the best source" for both Play and Download;
  - Downloading, Waiting, Paused, Stuck, Failed, On disk;
  - Cancel stops and Delete removes the file, in the app and in the notification.

## Part 4: UI build
1. **Hooks:** `useEpisode(metaId, videoId)` and `useSeason(metaId, season)` in `ui/src/smartPlay` read `episodes`. They replace:
   - `useEpisodeDownload`'s derivations;
   - `downloads/episodeDownloads.ts`;
   - SeasonDownload's job and record math;
   - `useRecordsFor` (`ui/src/engine/hooks.ts`);
   - the percent and "moving" helpers.

   QualityRows, `routes/Details/Videos/Video.tsx`, SeasonDownload and the nav badge only render.
2. **`RacePanel`:**
   - extracted from QualityRows (lines 180–244 plus its helpers);
   - takes an `outcome` prop: "Play fastest now" or "Download fastest now";
   - used by Play, downloads and the season breakdown;
   - QualityRows splits into TierRow, RacePanel and SourceList.
3. **Commands:** downloads use `playCommand('download' | 'cancel' | 'leader')`.
4. **Errors:**
   - `ui/src/engine/client.ts` rejects with `EngineError`;
   - one helper maps error codes to reasons for user actions;
   - only keepalive and teardown stay silent;
   - a start shows its pending state at once.
5. **Identity:**
   - the header from Part 3 (`routes/Details/Details.tsx` passes the show title to Streams);
   - ⬇ waits until the season and episode are known (no more S0E0);
   - toasts say "S6 E6".
6. **`ManualDownloadToasts` → `DownloadOutcomes`:** the end toast opens the episode when tapped. Failures persist on the surfaces.
7. **Delete, together with the engine side:**
   - the shims;
   - the `jobs` field;
   - the dead wrappers;
   - `useRecordsFor`;
   - the duplicate `KEEPALIVE` and id generators.
- **Checks:** Jest tests for the hooks and RacePanel; `mise run test:ui` and `test:go`.

## Part 5: Downloads screen, Android, docs
- **Downloads screen** (`ui/src/routes/Downloads/*`) per Part 3. The nav badge counts episodes that are choosing or downloading.
- **Android:** `DownloadNotices.kt` and `DownloadNotifications.kt` read `episodes` instead of their own filter:
  - "S6 E6 · Choosing the best source…" with Cancel;
  - progress as today;
  - "Couldn't download S6 E6: reason" with Retry;
  - Cancel stops; Delete removes.

  A tap opening the episode needs a bridge message (`apps/contract`, both apps, `test:contract` on both). It goes in only if cheap; otherwise it goes on the roadmap.
- **Windows:** the desktop layout of every changed surface. No app change.
- **Docs:**
  - finding 37 corrected;
  - findings 55 and 56 (before and after);
  - `docs/roadmap/android.md`, including the announcer trigger hunt;
  - the architecture line in the root `CLAUDE.md` (downloads are a race outcome; `episodes` is the published state).

## Verification
- **Checks:** `mise run test:go`, `test:ui` and `test:android`; `test:contract android`, plus windows if the bridge changes. CI green per part.
- **Repro script on the S25** after Parts 1, 2 and 4:
  - 0 failures without a reason;
  - 0 duplicate copies;
  - 0 sliver rows;
  - 0 add/purge cycles on revisits within the grace period;
  - blind picks named;
  - the announcer warning at most once per torrent per minute.
- **Manual phone pass of the incident:**
  - ⬇ on E6 shows the race;
  - leaving and returning shows the race or the progress;
  - Continue Watching shows "Continue · S6 E1";
  - ⬇ again says "Already downloading";
  - the notification shows the choosing stage.
- **Final:** a USB install from main HEAD, then a desktop pass on Windows.
- **Test hygiene:** test muted, and delete the test downloads afterwards. S6E6 stays: it's the owner's.

## Order
Part 0, then Parts 1 and 2 (engine, back to back), then Part 3 (stop: the owner picks the visuals), then Parts 4 and 5. Commits on main per part, with CI green before the next. Each part gets a mini plan file, then explore, build, test, and a Done section.
