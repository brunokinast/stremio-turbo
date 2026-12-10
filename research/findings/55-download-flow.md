# 55. Why downloading an episode went wrong on the phone

**Date:** 2026-12-10, on the S25 with the debug build at 905f4ecbe.

**Data:** the engine log and `/state` from the 2026-12-09 incident (Peaky Blinders S6E6). A replay of it with `research/lab/android/dlrepro.mjs` on S6E4: ⬇ on the "4k HDR" row, then leave and return 3 times, 3 s on the page each time. The new `play:` log lines from part 0 of `docs/roadmap/downloads-plans/`.

## What the owner saw
- ⬇ said "Choosing a source…" and nothing else; the first S6E6 download failed without a word.
- Coming back to the page showed nothing for E6.
- Other episodes of the season appeared in Downloads.
- E1 was downloaded twice. The page Continue Watching opens was E1 (the library's resume point), not E6.

## Cause 1: a page that closes deletes the download's test downloads (confirmed)
A download job and the page's own race test the same sources. A test is a temporary record keyed by file. Whoever calls `Drop` deletes it for both (`api/play.go playHost.Drop`). Each page open is a new session (`ui/src/smartPlay/useSmartPlay.ts:82`), and closing it drops its tests (`play/race.go:268`, `session.go abortRun`).

The replay shows it plainly:
- 03:20:49 the job starts: S6E4, 3 sources.
- 03:20:52, :57, 03:21:02 and :17 each page close drops all three tests (`play: test dropped`, then `engine: removed download on request`). That is the page's cleanup, and it hits the job's tests.
- 03:21:39 the job ends, having measured nothing in 50 s. It keeps a source blind (`download kept … measured=false rate=<nil>`): `ChooseWinner` falls back to the best-seeded source (`play/season.go:238`).

The 2026-12-09 jobs match:
- Both S6E6 jobs ended with `rate: null`.
- Job #1 lost its winner as well: `Keep` failed, and `runJob` discarded the error (`jobs.go:357`; the failure is logged now).

`TestPageEndKeepsTestsAJobUses` (play) reproduces it with the fake host: `add a:0 temporary, add b:0 temporary, delete a:0, delete b:0, add a:0 kept manual`. The job keeps a torrent that was purged under it.

## Cause 2: test data stays on disk as "unkept" files
After the replay, Downloads lists four 0% files the user never asked for:
- E2, E3 and E5 of the season pack. Each holds one boundary piece of a kept or tested neighbour (one piece is several MB, over the 1 MiB floor in `engine/unkept.go`).
- E6 of another release, which a test downloaded and then left behind.

Deleting a sliver of a kept file breaks that file's shared piece: half of the piece's bytes lived in the deleted file, so `markIncompletePieces` rightly clears it. Deleting the E5 sliver today would make the finished E6 incomplete again.

## Cause 3: nothing refuses a second download of an episode (from the code)
`StartJob` dedupes by job id only (`jobs.go:196`). In the replay, the UI hid ⬇ while the job raced ("second press not offered"). But leaving and returning after the job ends, or opening the episode from another page, starts another job. That is how E1 was downloaded twice.

## Cause 4: five places derive "this episode's download" differently (from the code)
QualityRows only shows a record that matches one of the page's current sources (`QualityRows.tsx:76`). The episode list, the season button, the nav badge and the Android notifications each have their own rule. After the job, the page showed nothing for an episode that was downloading.

## The log
- The torrent library's "announce dispatcher torrent input is not synced" warning was 463 of 1,530 lines (30%).
- Rate-limited to once per torrent per minute: 4 lines in the 2-minute replay, 19 log lines per minute in all.
- The fields it names (`fields=…`) will find the missing trigger (roadmap).

## What changes
`docs/roadmap/downloads-plans/plan.md`:
- tests get owners, and a page closes after a grace period instead of at once;
- download becomes an outcome of the same race as Play;
- guards apply per episode and quality;
- failures carry reasons;
- slivers are hidden, and their deletion keeps shared bytes;
- one `episodes` state that every surface reads.

Finding 56 will hold the before-and-after numbers.
