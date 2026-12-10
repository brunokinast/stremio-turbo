# Part 2: Download as a race outcome; the `episodes` view

## What
1. **A page's download is its race's other outcome** (`play/download.go`).
   - New `PlayCommand` action `download`, with `tier` (or `file`, a source's ⬇). The `episode` and `keep` job kinds call the same function, so today's UI keeps working.
   - A download is a job in `s.jobs`: the registry of downloads in progress, with every kind, and its view, published as today.
   - With a tier, the page's race does the measuring:
     - If the background race of that tier already has a winner, it is kept at once, measured.
     - If that race is still running, it gets the download outcome.
     - Otherwise a new race starts, testing from 0 (not the resume point).
   - A file is kept as asked, with no race.
   - When the race ends, its winner is kept with origin `manual`, outside the lock. The result is logged as measured or blind. A blind winner adds a `download-blind` event.
   - `cancel` and `leader` act on a download race as on a play race.
   - A session doesn't idle out while its download is choosing.
2. **Job commands:** `DELETE /jobs/{id}` cancels a job that is choosing, or dismisses a done one. A job whose episodes failed stays until dismissed, so failures stay visible.
3. **Season and retry jobs keep `raceWave`**, which has owners since part 1. `raceWave` and `ChooseWinner` are now used only by seasons and retries.
4. **`fillNext`** marks its episode as choosing while its race runs, so the guard refuses a manual download of the next episode during it, and the view shows it.
5. **The `episodes` view** in the state document, keyed `metaId:videoId`, built once per document. Records are fetched once, outside the service lock. Each entry carries:
   - `state` (`choosing | downloading | waiting | paused | stuck | failed | done`);
   - `race` (`RaceView` + `outcome`) when a page race is downloading;
   - `rate` while a season job is measuring;
   - the record key, `progress`, `bytes`, `size`, `rate` and `eta`;
   - `quality`, `reason`, `copies`, `origin` and `job`.

   Seasons will aggregate it in the UI (part 4).
6. **Every race in progress is published,** with `outcome`: `play`, `download`, or empty for a background race.

## Tests
Go tests:
- a download reuses a finished background race (no new tests);
- a download takes over a running race;
- a download outlives its page;
- cancel and leader;
- a blind pick is named;
- a file download keeps the file;
- the job shim;
- DELETE /jobs dismisses and cancels;
- the `episodes` view for every state, copies included;
- `fillNext` choosing.

Plus `test:go`, and `mise run gen` for the UI types.

## Risks
- **Session lifetime:** a download race keeps its session past `SessionIdle`. It ends when the race does.
- **Keep happens outside the lock:** the job view is updated after it, with `notify()`.

## Done (2026-12-10)
- **Built:**
  - `play/download.go`: a page download is the page race's other outcome. It reuses a finished background race, cancels and leaves through the race, and outlives its page. The `episode` and `keep` jobs are shims onto it.
  - `play/episodes.go`: the `episodes` view in the state document.
  - `DELETE /jobs/{id}` to cancel or dismiss a job; a failed job stays a day unless dismissed.
  - Typed refusal codes for play commands and jobs.
  - The next-episode race marks its episode as choosing.
  - Every race in progress is published, with its outcome.
- **Owner's decision mid-part (12-10): a download doesn't step down.** It races only the asked quality and keeps the fastest source, slow or not.
- **Found on the S25 with part 1:** the download still kept a source it hadn't measured. The 20 s step is too short for cold torrents to get metadata. A download's step is now 60 s (`DownloadStepTimeout`), and a weak fallback keeps its test (`RaceOptions.KeepFallback`) instead of being dropped and added back cold.
- **Found in tests:** a cancelled run's clean-up deleted the next run's tests, because both runs had the session as owner. Owners are now per run (`id#n`).
- **Deviations:**
  - Retry still uses `raceWave`: it has no page.
  - The tidy-up of item 6 is left for part 4's deletions.
  - Single-episode `runJob` paths remain unused until the shims go.
