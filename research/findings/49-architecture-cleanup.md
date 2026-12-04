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
