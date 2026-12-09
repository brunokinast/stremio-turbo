# 52. A stream's share of the swarm is its read-ahead window: 2 s was too small

2026-12-09. Found in the S25 casting tests (A2, `docs/roadmap/casting-plans/s25-tests.md`).
- **Symptom:** on the phone, a fresh part of a 4K remux (~70 Mbps, about 9 MB/s, 16 MiB pieces) streamed at 3.6–7 MB/s while the torrent took in 15–18 MB/s. Parts already on the phone read at 30 MB/s. The TV page stalled whenever it reached data not yet downloaded.
- **Why the rest of the bandwidth went elsewhere:** playing a file marks it kept, so the whole file downloads at Normal priority (`ensureDownloading` → `File.Download()`). That is wanted; the question was why the stream didn't come first.

## Cause
- The stream's read-ahead window was 2 s of the measured speed, clamped to 8–64 MiB (`readaheadFor`, findings 03 and 06). At 18 MB/s that is about 2 pieces.
- Peers serve requests in the order they arrive (finding 44). The window's requests, though higher priority, wait behind the Normal-priority requests already queued on every peer.
- So the stream gets roughly one window per queue wait, whatever the swarm's total. The trace agreed: each 200 MB read waited behind 1,200–3,300 requests for other pieces (`/debug/trace` readerWaits, `aheadOtherPieces`).
- Finding 06 §8 item 6 had already proposed a window sized in seconds of playback; it was never built.

## How it was measured
- **Tool:** `research/lab/bench/stream_share.py`. It adds the torrent, plays the file so it is kept and downloads whole, then at fresh offsets (parts not yet downloaded) reads 200 MB continuously from the engine, sampling `/stats.json` every 2 s and the reader waits from `/debug/trace`.
- **Phone:** the S25 on the home Wi-Fi; the reads came over `adb forward` (USB carries 42 MB/s, finding 51). The swarm: the 4K remux, 90 GB, 15–19 peers.
- **Variants:** a temporary lab build read the window's seconds and cap from a file (never committed), 3 fresh offsets each.

## Results
| Window | Stream MB/s (3 offsets) | Torrent MB/s | Stream's share | First byte |
|---|---:|---:|---:|---:|
| 2 s, 64 MiB cap (before) | 6.6, 9.9, 8.2 | 17.5–23.7 | 0.41 | 1.2–2.3 s |
| 6 s, 192 MiB | 11.4, 9.5, 11.1 | 17.6–23.5 | 0.53 | 1.1–2.4 s |
| 10 s, 320 MiB | 12.2, 15.1, 14.4 | 19.5–21.4 | 0.68 | 0.9–2.2 s |
| **Shipped build (10 s, 320 MiB)**, warm swarm | 13.4, 16.4, 16.2, 17.7 | 21.2–23.8 | 0.63–0.75 | 1.3–1.8 s |

- The share follows the window. Only 10 s clears 1.3× the remux's bitrate (11.5 MB/s). Starts and seeks are no slower: the 8 MiB floor still puts the piece under the playhead first.
- (One more shipped-build offset, read right after an app restart on a cold swarm at 11 MB/s total, gave 5.8 MB/s; not counted.)

**End to end, the TV page** (headless Edge, muted, from 1:20:00, a part not yet on the phone): 407 s of video in 415 s, no stall after the 6 s start, the whole-file download running at 15–32 MB/s alongside. Thermal status peaked at 2 (status 3 in the A2 run before the change). Before the change the same kind of run paused twice for ~3 s in 7 minutes, starting from a part mostly on the phone.

**The PC, no regression** (`compare.py`, A/B of both engine builds, 3 rounds, cold resume 25 min in, 60 s each, the healthy 4K HDR swarm):

| Build | First frame (median, range) | MB/s (median) | Stalls |
|---|---:|---:|---:|
| Before | 9.7 s (8.6–14.2) | 36.4 | 2 (1.6 s) |
| After | 6.7 s (3.2–10.0) | 36.8 | 1 (0.6 s) |

## Change
- `engine/internal/engine/engine.go`: `readaheadFor` uses 10 s of the measured speed (`readaheadSeconds`), capped at 320 MiB (20 of a 4K release's 16 MiB pieces). The 8 MiB floor stays.
- The window is a priority range on disk, not memory: the in-RAM cache keeps its own size (`streamReadahead`, half the budget), and the disk's 1 GiB partial-piece budget holds a full window three times over.
- The TV page's transcode-ahead stays at 2 segments: with the window doing the read-ahead, the 2-segment run had no stalls, so a deeper one has nothing to fix.

## Next
- Finding 44's per-chunk cancels (`clearWayForCritical`) still apply only to a blocked read. Cancelling older Normal requests while a stream is short of its bitrate is the fallback if a weaker swarm still starves it.
- Whether a 90 GB file should download whole on a phone, and the heat of downloading and converting together: the A5 real-world check.
