# 49. Architecture cleanup: before and after

2026-12-04 onwards. The fix plan for finding 48 (one truth per behaviour), measured as it lands. This file grows part by part; the before/after table comes at the end (Part 8).

## Part 0: safety net, baseline and spikes

### Safety net
- **Decision vectors:** `ui/tests/smartPlay/vectors.test.js` writes the inputs and outputs of health, decide, quality steps, grouping and ranking, release parsing, the season winner and the start hold into `engine/internal/play/testdata/*.json`. The engine's port replays them (Part 3).
- **Flow tests:** `ui/tests/smartPlay/flows.test.js` runs the real picker and download race over a fake engine (a fake `fetch`). It records each choice and every add, renew and delete with its second, into `flow-picker.json` (12 scenarios) and `flow-downloads.json` (5).
  - The hooks around them (`useSmartPlay`, `useNextSlot`, `useNowWatch`) need a renderer the tests don't have (no jsdom or testing library); they reach the engine only through these functions.
  - Frozen as found, for Part 3 to judge:
    - when no step is healthy, the weak winner's own test is deleted with its step before it plays;
    - a pick with an unknown runtime waits the whole 20 s step.

### Timing baseline (Windows, before the cleanup)
The installed app at `pre-cleanup`, 4K HDR (Peaky Blinders S6E1, on disk, the episode the owner is on), muted, 6 runs per row, first frame by the README bench's rule (`appplay.mjs`, the player's loading layers gone):

| Row | Median | Range |
|---|---|---|
| Resume (Details) → first frame | 1.47 s | 1.42–1.52 s |
| Quality row click → first frame | 1.54 s | 1.49–1.59 s |

From disk, so this measures our start path (UI, engine, player), not the swarm. Finding 45's bench covers swarm starts.

### Spike: the start hold as mpv options
- **Question:** can the player hold a slow start itself (finding 21: 4 s buffered before playing) instead of the UI pausing the video?
- **Mechanism:** mpv's `cache-pause-initial=yes` with `cache-pause-wait=4`, given as per-file options on `loadfile`. The engine's session asks for it only when the source is slow, so fast starts don't pay for it. Both apps already load with per-file options (Windows `player.rs`, Android `Player.kt:193`).
- **Fast start:** from disk, 4 runs each, first frame at 0.2 s with and without the hold (`mpvplay.py fileopts=…`). The hold costs nothing when the data is there.
- **Slow start:** not measured yet. A rate-capped local proxy didn't work: ffmpeg's jump to the MKV header at the file's end never reached it. This moves into Part 5's conformance hold check, which drives a slow clip.
- **Decision:** the player target's `load` takes `hold: seconds | null`, mapped to these per-file options.

### Spike: preferences through the Stremio account
- **`profile.settings` can't hold them.** Core 0.67's `Settings` (`stremio-core/src/types/profile/settings.rs`) is a typed serde struct with no catch-all field, so an extra key sent through `UpdateSettings` is dropped when deserialized. No live test was needed; the owner's account was not touched.
- **The add-on collection can.** The account syncs the installed add-ons with their transport URLs. A configurable add-on keeps its configuration in that URL (Torrentio's pattern): `…/turbo-addon/<config>/manifest.json`. Core's `UpgradeAddon` replaces the descriptor in place, and every client signed in to the account sees the new URL.
  - Fits: the default quality, download ahead on/off, and a bounded list of remembered qualities per show (the URL stays short).
  - Doesn't fit: slow and cancelled sources. Those are facts about one engine's swarm, so the engine records them.
  - The engine also reads the config when core fetches the add-on, so both sides see the same preferences.
- **For Part 4:** preferences in the Turbo add-on's URL (synced) against engine `prefs` (per device). The owner decides there.

### Spike: a pushed feed (SSE) in both WebViews
A throwaway SSE server on 127.0.0.1 (`retry: 1000`, `id: <bootId>:<rev>`, a snapshot event on connect, then a patch every second, a comment ping every 15 s). The app's own page opened it with `EventSource`; on Android the port came through `adb reverse`, because the app allows cleartext only to localhost.

| Check | WebView2 (Windows app) | Android WebView (emulator, API 36) |
|---|---|---|
| Delivery | every event | every event |
| Server restart (new bootId) | reconnected in ~1 s, sent `Last-Event-ID`, got the new snapshot | the same |
| Window minimized / app in the background | kept receiving for 30 s (the page stays `visible`) | kept receiving for 60 s after Home |

- **Decision:** the state feed is SSE, as planned. The client treats a new `bootId` or a rev gap as "take the snapshot", and keeps the 5 s `GET /state` poll for when `EventSource` errors persist.
- **Not covered:** Android Doze and a frozen cached process over longer backgrounds. The reconnect path is the same as for a restart, so the feed recovers when the app returns.

## Part 1: engine foundations

No API removed; the UI saw no change except new fields.

- **Registry writes off the start path.** One persister goroutine: add, remove and pause write at once; play time, name, size and layout are debounced by 2 s. The disk write happens outside `dl.mu`. A failed write shows as `DiskInfo.saveError`.
- **One sampler.** It runs every 1 s while a recorded torrent is loaded, every 10 s otherwise. It computes the rate (over 5 s), completion, layout and size on disk. Views are read-only and carry `phase`, `progress`, `lastProgressAt` and `stalledSince`; `DiskInfo.low` holds the one low-disk rule.
- **One intent table per file:** kept or held, with one `release` path.
- **One scheduler.** The downloads tick, sampler, janitor and limit loop are named jobs with coalesced kicks, and never run twice at once.
- **Metainfo fetch.** Three fetches run in parallel. Each gives up after 2 minutes with no peer connected, instead of after 2 minutes in total. `TestFetchMetainfo` had two separate flakes:
  - the serial wall-clock jobs failed 2 of 6 runs; fixed by the idle deadline;
  - the "dead" folder used a public torrent's hash, so the live DHT sometimes answered it (1 run in 20); fixed with a made-up hash.
- **Hygiene:**
  - `fsutil.WriteFileAtomic` for every persisted file;
  - no lock is held across I/O any more (scrape updates go through a writer goroutine; `EnsureEngine` reads saved metainfo before locking);
  - one `diag.Ring` and one diagnostics lifecycle hook (trace, dials, request log);
  - our types are out of upstream's `types.go` (the diff went from ~670 lines to 57);
  - `POST /lifecycle` (the old routes stay as aliases);
  - typed errors with a `code`; `disk_full` (507) when a kept file won't fit.
- **A failed data write** stops the torrent, as anacrolix's default does, and is now visible: its kept files are paused with `pauseReason: "disk"`, and `DiskInfo.writeError` is set until they are resumed. The UI notice for it lands with the Part 2 store.
- **Swarm.**
  - `requestTrackers` gives one tracker set per request, the same set announces use; records used to drop the torrent JSON's trackers.
  - Scrapes take the torrent client's proxy route instead of re-deriving it.
  - An open torrent skips the scrape cache, and its live figures come first.

Timing after Part 1 (the same rows, with only the engine swapped into the installed app, then A/B against the original engine straight after):

| Row (median of 6) | Original engine | Part 1 engine |
|---|---|---|
| Resume → first frame | 1.67 s (0.90–1.95) | 1.65 s (1.56–1.93) |
| Quality row → first frame | 1.60 s (1.49–1.68) | 1.68 s (1.56–1.71) |

Both engines measured about 0.15 s slower than the Part 0 baseline, so the machine's state had shifted since then. Between the two engines, the ranges overlap: no regression. Every later row is measured as an A/B in the same session for this reason. The data is local, in `research/data/cleanup-post-part1/` and `cleanup-ab-pre/`.

Dropped from the plan, with the reason:

| Item | Why it was dropped |
|---|---|
| Delete `MapLookup` | Upstream's library mode and tests use it. |
| `Downloader` folded into `EngineManager` | Upstream's optional-interface pattern keeps merges easy. |
| Cache the unkept walk | A view measured 11–15 ms. |
| Fold the API's `trackersFromSources` into ours | It is upstream code. Ours (`requestTrackers`) now covers the torrent JSON too. |

## Part 2: the state feed and generated types

- **Engine.** `GET /state` and `GET /state/stream` (SSE) serve one document: downloads keyed `infoHash:fileIdx` or `u:infoHash:path`, the disk, and incoming peers with an `unreachable` rule.
  - It is rebuilt every 1 s while something downloads or plays, every 5 s otherwise, and at once after a command.
  - Changes go out as RFC 6902 patches with `bootId:rev` event ids. A reconnect resumes from the last 64 patches.
  - Show name, poster and runtime come from the engine's saved shows, with one runtime rule.
- **Codegen.** `internal/tsgen` writes `ui/src/engine/generated.ts` from `internal/types` and keeps the Go doc comments. Its test fails when the file is stale, so CI checks it; `mise run gen` rewrites it. It goes straight from Go to TS with no JSON Schema step, so no new dependency was needed.
- **UI.** `ui/src/engine/` is the one store: the SSE stream, a 5 s poll fallback on the same code path, structural sharing for patches, and a typed `EngineError`.
  - The downloads poller, the movement tracking and the `isLive`/`isStopped`/`isStalled` rules are gone, along with `stall.ts`, DiskCheck's thresholds, PortCheck's interval and the runtime fetch.
  - A download paused because the disk failed now says so, on its row and in a toast.
- **Results.** The flow tests' choices and lifecycle calls are unchanged. The Downloads screen shows live data over SSE. Resume took 1.56 s and the quality row 1.61 s (medians of 6), unchanged.
- **Deferred to Part 3:** `listDownloads` (now a read through the store) stays until next/nowWatch/manualDownload move into the engine; the name search for unnamed records, and the shared error-toast helper, go with the session toasts.

## Part 3: the engine plays (sessions, the player, downloads)

Smart play's decisions moved into `engine/internal/play`. The UI forwards core's inputs and renders what the engine publishes in the state feed. The work landed in 130dc57aa, 89bad13ee, 01873b582, 4799cc2d4 and ee1bf2559.

- **Decisions in Go, checked against the TS tables.** The rules ported were release parsing, grouping and ranking, quality steps, health, decide, the season plan and the start hold.
  - `vectors_test.go` replays every Part 0 decision vector.
  - `TestRaceMatchesPickerFlows` replays the 12 picker flows.
  - `TestJobsMatchDownloadFlows` replays the 5 download flows.
  - The JSON tables stay frozen in `testdata/` now that the TS that wrote them is gone.
- **One race** (`race.go`). It runs in-process on temporary records, with no lease or renew loop. It samples the engine's own per-torrent counter through one rate meter. Losers are deleted as each step is decided, and the rate memory is an engine file (`rates.json`).
- **Page sessions** (`PUT/POST/DELETE /play/{id}`, published as `playback`).
  - The page posts core's streams. The engine ranks them by its own scrapes, marks the copies on disk, races the likely quality in the background and answers Play.
  - A handoff carries the URL, whether to hold, and whether to remember the quality.
  - This replaced `session.ts`, the picker, `pickDecision`, `candidates`, `supply`, `health`, `rateMemory` and `useLiveSeeders`.
- **Player sessions** (`PUT /play/{id}/player`).
  - The player reports what it plays, where it is, and core's `nextVideo`.
  - On a 10 s tick the engine names the record, marks it watched at 90%, fills the Next slot (asking the add-ons itself, `PUT /addons`) and publishes a swap when the file playing can't keep up.
  - This replaced `nowWatch`, `namePlaying`, `watch`, `useSteadyPlayback` and the Next slot in `next.ts`. Core's `nextVideo` replaces our own episode order.
- **Downloads** (`PUT /seasons/{id}`, `POST /jobs/{id}`, published as `seasons` and `jobs`). The season chooser's rows, episode and season races, keeping a chosen source, and retrying elsewhere all run in the engine. This replaced `manualDownload`, `seasonPlan`, `addonStreams` and `withDisk`.
- **Intended behaviour changes:**
  - a download race measures a source that is already kept (it was skipped, so a slower second copy got kept);
  - the race view carries the health margin and each candidate's health, so the UI holds no copy of the rule;
  - the old localStorage ahead memory (slow and cancelled marks) is not carried over.
- **A bug found only in the real app.** Torrentio's Cloudflare answers 403 to Go's default User-Agent, so every engine-side add-on request failed. The season chooser was empty, and the Next slot from 4799cc2d4 never fetched. The engine now sends `User-Agent: StremioTurbo`. Every add-on path (Next slot, retry, season) was checked live after the fix. The unit tests faked the fetch, so they could not catch this.
- **Size.** The five commits removed about 2,680 lines of UI TypeScript and added about 1,000, against about 6,200 added in `engine/internal` (tests included). `ui/src/smartPlay` is down to 31 files and about 2,100 lines.
- **Timing** (installed app, Peaky Blinders S6E1 from disk, 4K HDR, muted):

| Row | Part 0 baseline | After the page sessions (01873b582) |
|---|---|---|
| Quality row → first frame | 1.54 s | 1.54 / 1.54 / 1.59 s (3 runs after a warm-up) |
| Resume → first frame | 1.47 s | 1.37 s (median of 6) |

- **Checked live:**
  - The Breaking Bad S1 chooser filled in about 3 s with 11 quality rows.
  - A 360p episode job raced for 20 s, measured nothing and kept the best-seeded source.
  - Playing S1E2 queued S1E3 in 4K (7.3 GB) about 75 s in.
  - A player session ends when the player closes. Sessions left by a page reload expire after 2 min.
  - Every test download was deleted afterwards.
- **Not covered yet.** The swap's real-swarm check, and the toasts as seen on screen, belong to Part 5's conformance with a slow clip.

## Part 4: preferences (waiting for the owner)
- The spike showed that `profile.settings` drops unknown keys, so preferences can't follow the account through core's settings. The other two options are the Turbo add-on's URL config (synced through the account's add-on list) and engine prefs (per device). The owner picks; until then the localStorage values stay as they are.

## Part 5: the player target and the contract
- **The start hold moved into the player.** The bridge gained mpv's `cache-pause-initial` and `cache-pause-wait` (schema, Windows `communication.rs`, Android `PlayerProps`). At the handoff, before the player loads, the UI sets up a held start when the engine says so (`ui/src/player/target.ts`). mpv then waits for 4 s buffered by itself, the rule from finding 21. Before, the UI paused the first frame and watched `buffered - time`. The browser keeps that paused hold. The 20 s cap now releases the hold with `cache-pause-wait 0`, and mpv's defaults return once the file plays.
- **One player adapter.** `target.ts` holds the hold and the in-place swap (`loadfile replace`). `usePlayerSmartPlay` no longer sends raw mpv commands or checks `shell.active` itself.
- **Stall facts reach the engine.** PlayerFacts gained `buffering` (mpv's `paused-for-cache`) and `buffered` ahead. The swap rule uses them:
  - 60 s buffered counts as healthy whatever the rate;
  - a stall while the download is unhealthy swaps at once, without waiting out the 30 s (`TestSwapFollowsThePlayersBuffer`).
- **Android drift removed.**
  - `sub-add`, `sub-remove`, `vf` and `force-media-title` were accepted but are in neither the schema nor the UI. That handling is gone, and a new test refuses any property outside the schema.
  - `hwdec` is set only by the output decision (it was also set at init).
  - The UI-side drift (`platform.name` in `Device.tsx` and `useSettingsSearch.ts`, `nativeAssSubtitles`) is upstream code and stays.
- **Conformance** gained a swap check (`loadfile replace` mid-play continues at the given position) and a hold check: 17/17 on Windows and on the Android emulator. The hold check first matched a `time-pos` left over from the previous file; it now waits for the new file's own start window.
- **Deferred to the casting plan:** the rich capability report (containers, codecs, HDR, DV, passthrough). Today only `softwareDolbyVision5` uses such a fact, and casting targets are what need the full report, so it is designed there with them.
- **Timing** (installed app with this build, Peaky Blinders S6E1 from disk, 4K HDR, muted): quality row → first frame 1.53 s median of 6 (2.24, 1.57, 1.58, 0.76, 1.50, 1.53), against 1.54 s at Part 0. No regression.
- **Seen in passing, a later improvement.** On House of the Dragon S2E1 the "4k HDR" row's two top sources had no peers. The race waited the full 20 s step timeout at 0 B/s before it widened, and then found three healthy sources at once (5.9, 4.3 and 0.7 MB/s), so the first frame came after 28–53 s. The timeout is the same as the pre-cleanup picker's (`STEP_TIMEOUT = 20000`), so this is not a regression. Widening early when no candidate moves at all (for example after 6–8 s with zero bytes) would cut this case by about 12 s.

## Part 6: starting the engine, once
- `apps/contract/engine-defaults.json` holds the whole launch: `env`, `app` (placeholders each app fills: data folder, log, web UI folder, owner process) and `dev` (origins, pprof). Windows, Android and `dev.ps1` read it; dev runs now get the speed limits off.
- Windows adopts a running engine through `/lifecycle`; the `/downloads/owner` and `/downloads/exit-when-done` aliases are gone. Checked live: adopted, and the engine exited 1 s after the app.
- `backgroundDownloads` capability (Windows only). Android's Downloads screen says downloads continue only while the app is open.
- Android packages every `apps/contract/*.json` from the engine module; the native library loads lazily.

## Part 7: tooling and guardrails
- CI: one toolchain action reads mise's `min_version` and Inno Setup's version from `mise.toml`; `ci-passed.ps1` reads `ci.yml`'s ignore list.
- Checks: `tsc` (no error in our folders; upstream's 36 may not grow), lint ceiling 287 → 253, `mise run gen` regenerates the TS types, the README fixture and `bridge.md`'s tables, each compared in tests.
- `smartPlay/` split into `autoplay`, `downloads`, `offline`, `notices`, `settings`, imported only through their indexes (eslint `no-restricted-imports`); one `<SmartPlayServices/>` mount.
- One DevTools helper (`scripts/cdp.mjs`) for the README captures and `appplay.mjs`.
- **Decided not to do:**
  - knip and Go deadcode as permanent gates: both are new tools to install and pin, for a codebase that just had its dead code removed; measure once when needed.
  - the package job as a reusable workflow: the toolchain action already removed the duplication, and Release can't be tested without releasing.
  - Release attaching the APK: waits for the owner's keystore secret.

## Part 8: knowledge
- `UPSTREAMS.md` subtree prefixes fixed; findings 17, 18 and 22 marked superseded by 36; an architecture section in the root `CLAUDE.md`; `bridge.md`'s tables generated from the schema; the Android roadmap redated (casting Sun 6 – Tue 8 on the player adapter, then torrent speed).
- "Race" stays as the name: it is what the engine does now (`play` sessions race a step's sources) and what the UI shows.

## Before and after (finding 48's counts, re-measured 2026-12-05)
| What | Before (`pre-cleanup`) | After |
|---|---|---|
| UI timers against the engine | 11 | 0 (one SSE feed, poll only as its fallback); the 11 left are a keepalive per play and season session, the start hold's cap and touch gestures |
| UI fetch sites | ~12 | 3: the engine client, the store, and two upstream-shaped ones (show info, required add-ons' manifests) |
| Hand-written type copies | 3 | 1 (Go types; TS and the README fixture generated) |
| Rate estimators | 4 | 1 (the engine's) plus its persisted rate memory |
| Race implementations | 3 | 1 (engine `play`) |
| Started/stalled definitions | ~6 | 2: the engine's session states and the player's facts (`buffering`, `buffered`) |
| localStorage memories of engine facts | 4 | 1 (remembered quality, waiting on Part 4); the rest are UI-only (camera area, notices seen, debug) |
| Capability declarations | 4 | 1 schema, checked by tests in the UI and both apps |
| Engine launch definitions | 3 | 1 (`engine-defaults.json`) |
| Show-info fetchers | 3 | 1 (the engine's `shows` store, plus the Downloads screen's reader of it) |
| Our UI code (`smartPlay`, `engine`, `player`, `phonePlayer`, `routes/Downloads`) | 5,825 lines | 4,740 lines |
| Engine non-test Go (`internal/`) | 44,182 lines | 49,955 lines (the decisions moved here, with Go tests) |
| Disk play, quality row → first frame (4K HDR, median of 6) | 1.54 s | 1.53 s |
| Conformance | 15/15 (Windows) | 17/17 on Windows and Android |
