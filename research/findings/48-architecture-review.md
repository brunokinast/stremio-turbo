# 48. Architecture review: one truth per behaviour

2026-12-04. The owner asked for a step back before casting and torrent speed: "Things need to talk to each other better, flows need to be unified so behaviors don't diverge." Scope is our code (upstream code stays, our touch points in it count). The owner expects this to be the last cleanup of this size, so the target is the end state, not patches.

## How it was done
- **Baseline (measured):**
  - our code is `ui/src` +8.2k lines (111 files against the last merged stremio-web), the engine +13.1k / −1.9k (108 files against rivulet main), `apps/android` 1.9k lines of Kotlin, plus our edits to the Windows shell, `apps/contract`, `deps/torrent` and go-utp;
  - jscpd found only 0.17% copy-paste in our new files, so the duplication is conceptual (the same behaviour built twice in different shapes);
  - knip found 15 unused exports in the UI (5 of them dead even in tests), and deadcode found one unreachable Go function (`internal/app/lookup.go:41` `MapLookup`).
- **Fan-out:** 8 reviewers, one per angle (starting playback, downloads, UI↔engine, apps and bridge, state and settings, engine internals, UI code, tooling and knowledge), plus 4 on alternative architectures (where logic lives, device topology, client and playback surfaces, our position in the Stremio ecosystem).
- **Verification:** the claims the conclusions rest on were checked at their file:line. Two were wrong and are dropped (end of this finding).

## The diagnosis in one paragraph
The engine owns every fact (records, bytes, rates, peers, leases, disk), but the UI makes every decision. So the UI keeps re-reading the facts (11 timers, about 12 fetch sites), re-deriving them (each place with its own rule), and storing its own copies (localStorage memories, module-level singletons), while the native apps each re-implement what the contract doesn't cover. Each new feature (season downloads, the swap, offline) added another reader and another copy instead of extending one owner. Behaviour diverges wherever two copies answer the same question.

## Current map: who decides what
| Behaviour | Decided in |
|---|---|
| Which source to play | 4 flows with their own candidate lists: Now (core streams + live seeders, `useSmartPlay.ts`), Next (`next.ts`), the swap (`nowWatch.ts`), manual and season (`manualDownload.ts` + `seasonPlan.ts`, its own race). The last three fetch add-ons themselves (`addonStreams.ts`, no timeout) and rank without live seeders. |
| Is a source healthy | `health.ts` (margin 1.25) at pick time, a 30 s `WindowRate` while watching, raw rate in the season race; the old rule in `supply.ts` is dead (no caller, not even tests). |
| Download rate | 4 estimators: `RateMeter` over `stats.json` (1 s polls), `WindowRate` over records, `rateMemory` (localStorage, 24 h), the engine's `Download.rate` (shown, never used for decisions). |
| Started / stalled | About 6 definitions: player buffering, the UI start hold, the shell's `video_ready`, steady playback (60 s), the 30 s unhealthy rule, the 10-minute stall on the Downloads screen. The player's real stall (`paused-for-cache`) drives nothing. |
| Temporary-record lifetime | Engine lease 2 min (`downloads.go:62`); renewed by 3 separate UI loops at 30 s (`picker.ts:32`, `manualDownload.ts:26`, `useSmartPlay.ts:77`); losers deleted by the UI in 4 files. |
| Download complete / moving / stalled | Re-derived in 6+ UI places with 3 definitions of "moving"; `useEpisodeDownload.ts:37` ignores the unkept-complete case that `isComplete` handles, so the episode page and Downloads disagree. Stall memory is a module `Map` reset on reload. |
| Next episode | core's `player.nextVideo` (navigation) and `next.ts` `nextEpisode` (download ahead): two rules. |
| What the user wants remembered | quality (per show, forever), rates (24 h), ahead source / slow / cancelled (30 d), ahead on/off: all in each WebView's localStorage, so per device and lost on a storage clear, while the records they describe are shared in the engine. |
| Show info | 3 fetchers: `useShowInfo.ts` (Cinemeta from the browser, writes back by PATCH), the engine's `shows` store, `app/lookup.go`; 2 `parseRuntime` with different rules (`supply.ts:32` reads "60" as minutes, `useShowInfo.ts:41` doesn't). |
| Disk space | 3 UI thresholds (10%, 20 GB, 10 GB spare); the engine never refuses. |
| Platform differences | Capabilities declared in 4 places (schema, `useShell.ts`, `shell.d.ts`, each app's handshake) and already drifted: `audioPassthrough` is sent by neither app, so its Settings toggle never shows; `nativeAssSubtitles` is sent by Windows and read by nothing. The UI still branches on `platform.name === 'windows'` (`Device.tsx:61`, `useSettingsSearch.ts:90`). |
| Engine start | Twice: Windows parses a stdout line and can adopt a running engine (`server.rs`, `process.rs`); Android polls `/settings` and runs the engine inside the app process (downloads stop when it dies). `dev.ps1` sets its own env and skips the contract (no `RIVULET_SPEED_LIMITS=0`, so dev runs are throttled, finding 43). The port lives in 4 places. |

## Findings by theme
Ranked by divergence risk, then complexity, then plain quality. ✓ = checked at file:line in this review.

1. **Downloads have no single description.** ✓ Engine kinds and states, then UI booleans on top in 6+ places; `useEpisodeDownload.ts:37` vs `isComplete`. The stall rule, progress, labels and the disk rule live in the UI; errors from the engine (404/400/409/503) are swallowed in about 8 places, so "disk problem", "engine busy" and "no source" all look the same. Offline, the Turbo add-on offers partial files as Downloaded while the Downloads screen refuses them.
2. **Polling instead of a feed.** ✓ One shared store in `downloads.ts`, bypassed by `next.ts:286`, `nowWatch.ts:131,192`, `manualDownload.ts:152,242,265`. Each store tick is 2 requests, and `Disk()` (`downloads.go:699`) rebuilds the full `Downloads()` view, which stats every file and walks every torrent folder. No restart signal: each loop recovers its own way.
3. **Source choice is four flows with three races.** ✓ (see the map). Season and manual downloads skip the health rule; the same episode can get different releases from the page, from Next and from a season download. Next and the swap are the same 10 s loop written twice.
4. **The playback start has no state machine.** A module singleton (`session.ts`: autoplay, racing, handoff), 6 refs and 7 timers; the handoff is matched by `url.includes(infoHash)`. Three entry points request autoplay (`usePrimaryAction`, `LibItem`, `Player.js`) with different fallbacks. The start hold is a UI pause because the shell doesn't expose mpv's cache options.
5. **Memories in the wrong place.** ✓ localStorage keys above; 6 hand-rolled storage helpers with different boolean conventions; no versioning; about 14 module-level mutable bindings in 11 files; the engine URL read 3 ways (one of them documented as looping the tree).
6. **Types and protocol written by hand three times.** Go `types.go`, TS interfaces, `openapi.json`; no generation, no cross-check; about 5 failure conventions across 12 fetch sites.
7. **Contract drift.** ✓ Capabilities (above). Engine startup, readiness, owner and origins built twice. Output, HDR and Dolby Vision policy decided separately per app (`OutputPolicy.kt`, `player.rs`) with only a one-bit `softwareDolbyVision5` flag shared. Subtitles drawn twice (Android `SubtitleView`/`AssText` covers italic/bold/underline only; mpv elsewhere). Conformance covers 13 playback checks and runs in CI for Windows only.
8. **Engine hot paths and internal sprawl.** ✓ Every player reader rewrites `downloads.json` under the registry lock on the start path (`notePlayed`, `downloads.go:302-320`, called from `engine.go:1646`). `Downloads()` is an I/O-heavy getter that also mutates and saves, with 6 callers. Per-file intent is spread over about 8 maps and 6 priority writers; teardown exists twice. 3 hand-rolled diagnostic stores; the atomic-write helper re-rolled 3 times (one write not atomic); locks held across socket and file I/O (`scrapeAgg.fold`, `EnsureEngine`); 9 background loops with 5 stop mechanisms and an unserialized `tickDownloads`. The flaky `TestFetchMetainfo` comes from serial wall-clock fetch jobs; a slow swarm is wrongly marked missing in production too.
9. **Tooling and knowledge drift.** Android has no CI build of the engine or the UI, no version number and no release path. The UI build is copied between `build.ps1` and `build-android.ps1`; the engine is built three ways. CI duplicates its ignore list, toolchain versions and the package job. `UPSTREAMS.md` still names the old subtree prefixes; findings 17, 18 and 22 aren't marked superseded by 36; code comments and the README still describe the removed race and preload. The orchestrators (`useSmartPlay`, `next`, `nowWatch`, `manualDownload`, about 1.9k lines) have no tests. Lint allows 287 warnings. Memory files describe deleted repos.

## The architecture options (high level)
| Question | Options weighed | Recommendation |
|---|---|---|
| Where product logic lives | smart UI (today); engine as the brain; a shared logic library linked into every app; split by data | **Split by data:** a decision lives where its inputs live. Engine facts (rates, bytes, peers, leases, records) mean engine decisions: the race, health, stall, leases, downloads and plans, download ahead, the memories. Core facts (add-ons, profile, library, next episode) stay in the UI, which forwards what the engine needs. Player facts (real stall, buffer, decoder capabilities) are reported by the apps. A shared library costs FFI and packaging on every platform for nothing the engine can't do. |
| How the parts talk | per-call fetches (today); one engine-owned state document pushed over SSE with one command API | **One pushed document:** downloads with derived phase, progress, stall and lease; disk with its rule; supply; preferences; capabilities and URLs; a `bootId`. One UI store, every hook a selector, types generated from the Go structs. A poll fallback on the same code path. |
| Playback across surfaces | per-surface code (today); one player-target contract | **One player target** (`load` with hold, `replace`, `stall`, `ready`, capability report, subtitle policy), adapted around stremio-video rather than a new stack. Smart play's hold, swap and stall-driven health are written once and reach every target; DLNA is driven by the engine; the capability report lets the picker choose what a TV can play. |
| Our place in the Stremio world | fork everything (today); add-on-shaped product; fork stremio-core; own client | **Stay on upstream UI and unforked core.** Forking core reaches no official client; an own client rebuilds every screen. Shape engine features as add-on resources where cheap (offline meta already is): later a "Turbo" stream resource can bring ranking and download badges to any Stremio client, including official TV apps. |
| Devices | islands (today); home hub; peers; islands with small shared state | **Islands now, ready for sync.** Engine-owned preferences make a later "state follows the user" sync a small step. A hub or LAN exposure needs real auth first and is a separate decision. |
| Clients | bespoke shells (today); Tauri or Capacitor; Flutter or React Native; a TV app | **Keep the shells, thinner.** A framework wouldn't remove Android's native player work; Flutter or React Native drops the upstream UI. An Android TV variant of the app is the strongest later TV path. |

## Proposed map
- **Engine:**
  - `play` service: candidates in, ranked tiers, the race with in-process temporary records, health, start hold decision, the watch loop (Now, Next, the swap) and stall;
  - `downloads`: one record type with derived `phase`/`progress`/`stalledSince`/`lease`, a debounced persister, the disk rule, typed errors;
  - `prefs`: quality, ahead on/off, slow and cancelled sources;
  - one swarm service (live numbers over scrape cache), one diagnostics recorder, one scheduler for background jobs, one per-file intent table;
  - state document + SSE + commands; show info resolved once, at record time.
- **UI:**
  - one engine client and store (selectors); presentation (quality rows, Downloads screen, notices); add-on and library inputs from core forwarded to the engine; one `startEpisode` entry; the player-target adapter.
- **Apps:**
  - the player target and a capability report; one engine-launch resolver from the contract (paths as placeholders, one readiness rule); capability list generated from the schema.
- **Counts, before → after (estimates):** UI timers against the engine 11 → 0 (one SSE stream); fetch sites ~12 → 3; hand-written type copies 3 → 1; rate estimators 4 → 1; race implementations 3 → 1; started/stalled definitions ~6 → 2; localStorage memories 4 → 0 (a first-paint cache); capability declarations 4 → 1; engine launch paths 3 → 1; show-info fetchers 3 → 1.

## Guardrails so it stays clean
Types generated and checked in CI; knip and deadcode in the checks; the lint ceiling ratcheting down; Android built (engine `.so` + UI + APK) and versioned in CI; conformance driven by the schema; flow tests that run every entry point against the same fake engine and expect the same choice.

## Claims dropped in verification
- "The 90% watched mark only happens when download ahead is on": wrong, it is a separate effect (`next.ts:176-183`).
- "Android never swaps": `shell.active` is true on Android (`useShell.ts:155`), so the swap's `loadfile` reaches Android's `PlayerProps` parser; how well it works there is unmeasured.

## Decisions (owner, 2026-12-04)
- **Logic split by data:** decisions on engine facts move into the engine; the UI forwards core's inputs and presents; the apps report player facts.
- **The playback start's state machine lives in the engine.**
- **Cleanup first, casting after:** the full cleanup comes before casting and torrent speed; casting is built on the new player target (before the trip only if time allows). The trip keeps today's Android app and downloads.
- **Preferences follow the user through the Stremio account if core allows extra profile settings; otherwise the engine owns them per device.**
