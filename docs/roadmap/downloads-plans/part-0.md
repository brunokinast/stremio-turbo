# Part 0: Instrument and reproduce

## What
Make the engine say what it does today, before anything changes.

1. **Logs** (Info level, kept permanently):
   - `play/jobs.go runJob`: for each episode, the winner and whether it was measured (rate, or "blind": nothing measured, best seeded). Every `Keep` error, with the episode and the source. Every episode that ends failed, with its reason.
   - `api/play.go playHost.Test`: an `AddDownload` error (today `_ =`).
   - `api/play.go playHost.Drop`: what was asked and what happened (deleted, or kept because the record isn't a test). Which owner asked comes in Part 1, where owners exist.
   - `api/play.go` handlers: a refused `StartJob` or `Command`, with its error code (`no_session`, `no_tier`, …).
2. **The announcer warning** (`deps/torrent/client-tracker-announcer.go:521`): at most once per torrent per minute, naming only the fields that differ. Finding the missing trigger goes on the roadmap.
3. **The regression test** `TestPageEndKeepsTestsAJobUses` (play, fake host):
   - a page's background race tests sources;
   - a download job starts on the page;
   - the page ends while the job is still measuring;
   - assert that no test the job uses is deleted before the job keeps its winner.

   It fails today. It is committed with its fix in Part 1, so every commit stays green. The fake host's `Drop` now unloads a torrent with no records left, as the engine does (`downloads.go:914`).
4. **`research/lab/android/dlrepro.mjs`** (CDP, like `research/lab/player/appplay.mjs`): it replays the incident on the S25.
   - open an episode;
   - ⬇;
   - leave and return 3 times;
   - ⬇ again.

   It then reads `/state` and the engine log and prints counters: failures without a reason, blind picks, duplicate copies, sliver rows, add/purge cycles, log lines per minute.
5. **`research/findings/55-download-flow.md`**: the cause of job #1's failure, confirmed or replaced by what the logs show.

## Reuse
- `logging.For("engine")` / `logging.For("play")` (as in `engine/downloads.go`).
- The test fakes in `play/jobs_test.go` (`jobHost`, `page`, `jobOutcome`).
- The CDP helper in `research/lab/player/appplay.mjs` and the scratchpad's `cdp.mjs`.

## Checks
- `mise run test:go` (the new test excluded until Part 1).
- Build and USB install on the S25, then the repro script, before and after.

## Risks
- **Timing in the test:** fake clocks race in real time. A source the fake can't measure keeps the job running for its full 20 s virtual step, so the page ends while the job runs.

## Done (2026-12-10)
- **Built** (905f4ecbe):
  - logs in `play` and `api` (winner measured or blind, `Keep` and `Test` errors, drops, refusals);
  - the announcer warning rate-limited, with its stale fields named;
  - `TestPageEndKeepsTestsAJobUses`, skipped until part 1 (it fails today, as expected);
  - `dlrepro.mjs`.
- **Measured** on the S25, replaying with S6E4 (finding 55): every page close deleted the job's three tests, and the job measured nothing in 50 s and kept a source blind. 4 sliver or leftover rows; 19 log lines per minute (the announcer: 4 lines in 2 minutes).
- **Deviation:** none.
- **Test download deleted:** S6E4. S6E6 (the owner's) is complete. The four 0% unkept rows stay as part 1's test cases. Deleting the E5 sliver would break E6.
