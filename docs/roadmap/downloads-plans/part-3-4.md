# Parts 3 and 4: the UI (design and build)

## The design (part 3), decided without the owner
The owner was asleep (2026-12-10 night), and the trip is the next day, so I used the plan's recommendation. Everything below can be revisited.
- **A download's race is Play's race panel** (option B), with "Choosing the best 4K HDR source to download…", the same candidates and bars, "Download fastest now" and Cancel. It comes back when you return to the page, since it's engine state.
- **One banner above the quality rows** for the episode's download, whatever page started it:
  - Downloading 4K HDR · 42% · 3.1 MB/s · 12 min left, with a bar;
  - Waiting;
  - Paused (or "couldn't write to the disk");
  - Stuck;
  - Couldn't download 4K HDR: reason [Try again] [Dismiss];
  - On disk · quality;
  - a blind-pick note;
  - a "2 copies on disk" note.

  The banner replaced the per-row status. That status only showed when the download's file was one of the page's current sources, which is why returning showed nothing.
- **⬇ on each row:** hidden on a tier that is on disk, on the download's own tier, and while choosing. Another quality stays downloadable.
- **The streams page heading:** "[Continue ·] Peaky Blinders · S6 E1 · Episode title". "Continue" shows when the page opened on the library's resume episode without passing through the episode list (Continue Watching, Resume).
- **The Downloads screen:**
  - a "Starting" section for episodes choosing a source or failed, each with Open and Cancel or Dismiss;
  - test downloads never listed.
- **Vocabulary:** "Choosing the best source" for both Play and Download.

Not done (left for the roadmap):
- the leftover-data section;
- origin tags;
- a Select button on the phone;
- the per-episode sheet (option C).

## Built (part 4)
- `stremio/engine`:
  - `useEpisodes` and `useEpisodeState` (the engine's `episodes`), plus `dismissJob`;
  - PATCH and DELETE reject on error instead of swallowing it.
- `smartPlay`:
  - `useEpisode(page, metaId, videoId)`: the episode's download and its commands (`download`, `leader` and `cancel` on the page session; dismiss through the job);
  - `RacePanel`, extracted from QualityRows;
  - `episodeText`: one wording per state, for the banner, the episode chip and the season;
  - `useEngineErrorToast`: typed codes in words. User actions show errors; only keepalive and teardown stay silent.
- **Episode list, season button and nav badge** all read `episodes`. Deleted:
  - `useEpisodeDownload`, `episodeDownloads.ts`;
  - the `downloads.ts` wrappers (`listDownloads`, `addDownload`, `markWatched`, `setPaused`, `removeDownload`, `isAutomatic`, `hasKept`);
  - `useRecordsFor`.
- **Engine:** `episodes` entries carry the show's name and type, for the Downloads screen.
- **Tests:** `episodeText.test.js`; the grouping test now expects tests never listed.

## Deviation
The `jobs` field and the `episode`/`keep` job kinds stay. Jobs are still the detail the season breakdown, retry and toasts read, and the kinds are a documented API mapped to the page's download (seven lines). The UI no longer uses those kinds.

## The final review (2026-12-10, b71e2d04f)
An adversarial review of everything built found:
- **a blocker:** cancelling a season job kept every episode;
- **8 important issues:**
  - Play silently cancelled a download that was choosing;
  - Cancel did nothing while the winner was being kept;
  - next-episode notifications showed an id instead of the show;
  - the quality label was lost after 10 minutes;
  - a failure beside an existing copy was hidden;
  - the page came back to a stale handoff;
  - a waiting play left `played` set;
  - season jobs skipped the guard.

All of these are fixed and tested (`b71e2d04f`).

**Left, as nits:**
- `Records()` (a disk walk) is still read under the service lock by `tiers` (performance, not measured).
- A download on a tier whose background race is still running starts a new race instead of taking that one over. The session's meter keeps the rates.
- "Download fastest now" may count a remembered rate as measured.
- Android says a failure again after a process restart (`failedShown` is in memory).
