# Part 1: Engine correctness

## What (in commit order)
1. **Test ownership.** A new `play/tests.go`:
   - The `testOwners` registry maps a file key to the set of owners using that test. `s.owned(owner)` returns the `RaceHost` that each race, job and session uses: `Test` registers the owner, and `Drop` unregisters it and calls `host.Drop` only when no owner is left.
   - Owners: the session id for page and player races, including the tick's renewal of a held winner; the job id for jobs; `next:<session>` for `fillNext`; `swap:<session>` for the swap.
   - A step's losers still go at once, since their owner lets go.
2. **A page session outlives its page.**
   - The id is deterministic in the UI: `p-` plus `metaId` and `videoId`, cleaned to the id alphabet and hashed when longer than 64.
   - `End` no longer closes a page session; it idles out after `SessionIdle` (2 min), as a page with no keepalive does today. A page that comes back within that window reattaches.
   - On `End`:
     - a race the user was waiting on (Play) stops waiting: it becomes a background race, so nothing plays by itself later;
     - a handoff keeps today's rule (it waits for its player).
   - On reattach, after leaving: a handoff whose player never opened resets to idle, so the page doesn't jump to the player again.
   - In the UI, events already said before the page came back aren't said again: the "said" mark starts at the first snapshot's last event.
   - Deleted: `Touch`, unused.
3. **Guards.** `StartJob` for `episode` and `keep` refuses:
   - an episode already racing in a job, for the same tier or file → `already_choosing`;
   - a kept record of the episode that is not complete and not stalled, from the same tier or file → `already_downloading`.

   Typed errors and HTTP codes go to the UI. The UI maps them in part 4. Until then, the existing hidden ⬇ hides itself.
4. **Failure reasons.** Each episode carries `reason` (`no_source`, `no_space`, `no_metadata`, `disk_error`, `keep_failed`), and the job's `error` is always set when an episode fails. The `Keep` error maps to a reason.
5. **Slivers and test leftovers** (`engine/unkept.go`, `engine/downloads.go`):
   - **Listing:** an unkept file is hidden when all its bytes lie in pieces it shares with a kept file of the same torrent. It is checked from the torrent's files and piece length; a torrent without metainfo shows everything, as today.
   - **Deleting a kept file:** the slivers it leaves go with it, so they don't show as 0% leftovers.
   - **`RemoveUnkept` next to a kept file:** only the pieces wholly inside the file are deleted, and the shared ends stay, so the neighbour stays complete.
   - **A test's data** never becomes an unkept row. When the last record of a torrent is deleted and only tests ever had data there, the folder goes. To be confirmed in the code (`deleteDownload`, `markFolder`), since that is how the E6 leftover of the other release appeared.
6. **Keep-alive:** `downloads` counts kept records that are fetching, plus download jobs racing, and no longer temporary tests.
7. **Cleanups:**
   - one `owns` helper;
   - one scrape-merge helper;
   - `Downloader.Record(ih, idx)` for `Drop`, `Kept` and `Completed`, so they stop walking the disk through `Downloads()`.

## Tests
- `TestPageEndKeepsTestsAJobUses` unskipped.
- New tests:
  - the ownership registry (two owners, drop one, then the other);
  - a page that leaves and comes back reattaches, with no new tests;
  - a waiting Play becomes background on leave;
  - the guards;
  - failure reasons;
  - `unkeptViews` hides slivers and shows real leftovers;
  - `RemoveUnkept` keeps the shared ends;
  - keep-alive.
- `mise run test:go`, `test:ui` (for the session id change).
- dlrepro on the S25: 0 tests dropped on revisits, a measured winner, 0 sliver rows.

## Risks
- Sessions living 2 minutes after their page leaves hold their tests and keep scraping. That is cheap: 3 tests that only fetch their start, and it is today's idle rule.
- The UI's events and autoplay effects assume a fresh session per mount; covered by seeding "said" and by the reattach reset.
