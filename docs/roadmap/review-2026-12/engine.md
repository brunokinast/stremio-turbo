# Engine review (engine/, with deps/torrent where it matters)

Scope: downloads (records, kinds, leftovers, completion, janitor/purge, sampler/phases), the play/jobs service, casting (sessions, gateway, ladder, GENA), and the HTTP/LAN surface. Read-only. Nothing in the repo was changed.

How the findings were checked:
- `go vet` on engine/internal/{engine,play,cast/...,api}: clean.
- Focused tests (`-run 'Download|Leftover|Unkept|Temporary|Lapse|Residue|Purge'` in internal/engine, `'Cast|Session|Ladder|Gateway|Event'` in api and cast): pass.
- `-race` can't run on this PC (no cgo toolchain), and CI never runs it (see L4).
- Three findings were confirmed with throwaway tests added through `go test -overlay`, so the repo stays untouched. The files are in `scratchpad/review/overlay/`:
  - `review_probe_test.go` (internal/engine): probes A and B, both fail as predicted;
  - `review_gw_probe_test.go` (internal/cast): the token-scope probe.

---

## HIGH

### H1. One LAN token opens the whole engine, and LAN clients can get one without asking
**Where:**
- `internal/cast/gateway.go:497` (`use(token)` and `Allowed(path)` are checked separately);
- `gateway.go:279-295` (`Allowed`);
- `internal/cast/browser.go:176-185` (`servePage` hands its token to anyone who loads `/`);
- `internal/cast/mediaserver.go:303-318` (`routeID`: Browse needs only the uuid that SSDP announces, and the DIDL item URLs carry the server's gateway token);
- `internal/api/api.go:999` (the stream route calls `EnsureEngine` for any infohash);
- `internal/engine/engine.go:1635` together with `downloads.go:319-364` (`notePlayed`).

**The flaw.** A token is minted per cast or per device, but `ServeHTTP` only asks "is this token live?" and "is this a media-shaped path?". It never asks whether this token was given this path.

The probe shows that a token published for `/<ihA>/0` also returns 200 for:
- `/c/<tok>/<anyOtherIh>/7`;
- `/c/<tok>/hlsv2/x/master.m3u8?mediaURL=http://example.com/a.mkv`.

A token can also be obtained without any cast:
- while the TV-browser target is armed, `GET http://<phone>:11471/` returns the page with its token (`/c/<token>/tv/poll`);
- while the media server is on, any LAN host can SSDP-discover it and Browse it, and the item URLs it returns contain the token.

**What a LAN client can then do:**
- Read every file in the cache (the owner's whole library).
- Make the engine join any swarm and download any torrent to disk. A gateway GET for `/<ih>/<idx>?tr=...` reaches `EnsureEngine` and then `NewReader`. That counts as a player reader, so `notePlayed` writes a **kept** record (origin `play`) and the whole file downloads in the background, from the owner's IP, and survives restarts.
- Use the engine as an open transcoding relay for any public URL (`/hlsv2/...?mediaURL=`).
- Start unbounded ffmpeg re-encodes through `/c/<tok>/tx/<variant>/...`. `serveVariant` and `runVariant` (`transcode.go:294-365`) run one ffmpeg per request with no concurrency cap, including 4K HDR tone-mapping.

**Token lifetime.** Tokens slide for 6 h after each use, and every GENA NOTIFY counts as a use (`serveEvent`, then `use`). Stop doesn't revoke the device's token (`casting.go:284` reuses it).

**Concrete scenario.** The owner casts at an Airbnb (the trip that started the casting cleanup) with the media server or browser method active. Another guest on the same Wi-Fi browses DLNA servers, sees "Stremio Turbo", takes a URL, and can now list and pull the library or get the owner's machine to download arbitrary torrents.

**Root-cause fix:**
- Make tokens capabilities, not passwords: `token → set of published paths`. Publish adds the exact path and the HLS or variant ids derived from it, and the gateway serves only those.
- The browser page's token reaches only what `Load()` gave it. The media server's item URLs use per-item tokens.
- Gateway requests must never create engines or records:
  - serve only torrents already loaded and files already published;
  - open readers through a non-recording path (as probes do);
  - drop `?tr=` on the LAN side.
- Revoke a device's token on Stop and when the session ends.
- Cap concurrent `/tx/` encodes (one per device, as hlsv2 has slots).
- Add a gateway test that a token cannot reach an unpublished path. Today's tests only check `Allowed()`.

---

## MEDIUM

### M1. Record removal ignores origins, and every caller checks first, then acts later
**Where:**
- `internal/engine/downloads.go:958-1009` (`deleteDownload` deletes whatever record holds the key: no kind, lease or origin check under `dl.mu`), reached from these callers:
  - `downloads.go:1263-1281` (`expireTemporary` snapshots the lapsed keys, then deletes later);
  - `internal/api/play.go:61-74` (`Drop` reads "is temporary", then calls `RemoveDownload`);
  - `internal/play/download.go:124-127` (`keepDownload` cancelled after Keep: `Remove`, though Keep may have merged into a record that already existed);
  - `internal/play/watch.go:508-510` (swap: `time.AfterFunc(5s, Remove(old))`, on a snapshot of `old`'s origins);
  - `watch.go:407-408` (next-episode replace);
  - `jobs.go:525-528` (retry replace).

**Failure.** A record that becomes kept between the check and the delete is deleted, with its data. Probe B shows it: a lapsed temporary is promoted with `AddDownload(kept, "manual")`, and the `deleteDownload` that `expireTemporary` would then run deletes the manual download.

The windows:
- expiry vs promotion or a player opening the file: microseconds;
- Drop vs `notePlayed` while handing off to the player;
- the swap's 5 s timer, during which the user can press Download on the old copy: its origin becomes `manual`, then the timer deletes it.

If the torrent is being read at that moment, the record is silently dropped and the kept intent released (`release(idx)`), so a played file stops being downloaded.

**Why it's structural.** `Origins` is already a set, but nothing uses it as a reference count.

**Fix:**
- Replace `Remove` and `RemoveDownload` (for internal callers) with one atomic call evaluated under `dl.mu`, such as `ReleaseRecord(ih, idx, origin, cond)`:
  - it removes `origin`;
  - it deletes only when no origin is left (or when `cond(entry)` still holds: temporary, lapsed);
  - it reports whether it deleted.
- `DELETE /downloads` stays the only unconditional delete.
- Add tests for each caller's race: lapse vs promote, Drop vs play, swap timer vs manual.

### M2. A stale cast poll can override a new load on the TV (the ladder isn't serialized per device)
**Where:**
- `internal/api/casting_session.go:288-378` (`poll`) and `:387-420` (`advance`);
- `internal/api/casting_ladder.go:228-253` (`nextFormat` loads `lastLoad(dev)`'s next rung, with no session id);
- `casting.go:405-412` (a load runs `castLoadOnce`; the old session's poll is only closed in `commanded`, after the load has finished);
- `casting_ladder.go:217-224` (`/cast/retry` calls `nextFormat` directly).

**Failure.**
1. Title A is cast and still `connecting` (`played == false`).
2. The user casts title B. B's `SetAVTransportURI` makes the TV emit STOPPED or TRANSITIONING. GENA wakes session A's poll at once (30-300 ms on the AU7700).
3. Poll A sees `failedLoad` (not played, STOPPED after `loading`) and calls `advance`, then `nextFormat`. The SOAP load of A's next rung lands on the TV while or after B's load: the TV plays **A**, converted, or plays B one rung down, labelled "refused".
4. Session B is published as `original`, which doesn't match what the TV shows.

`/cast/retry` racing the poll's own `advance` can also skip a rung.

**Fix:**
- One mutex per device (or one command goroutine per device) for load, advance, retry and stop.
- Give each load a sequence number (the session ID). `nextFormat(dev, wantSeq)` refuses when `lastLoad` is newer.
- Close the old session's poll when a new load **starts**, not after it succeeds.
- Test: a fake DLNA renderer that reports STOPPED during a second load; assert the TV's final URI is B's.

### M3. The residue rule counts the video being deleted, so test slivers stay listed again
**Where:** `internal/engine/downloads.go:974`:

```go
if !others && m.folderHasOtherData(k.ih, gone.Path) && m.videoBytes(k.ih) >= testResidueBytes {
```

`folderHasOtherData` excludes `gone.Path`, but `videoBytes` (`unkept.go:495`) walks the whole folder, including the file about to be deleted.

**Failure.** The owner deletes a kept 2 GB video. Beside it is a few-MB video sliver with pieces of its own: a source test of another file of the pack, a streamed-but-too-big file, or an older run's data. The 2 GB puts the folder over 256 MB, so it goes under a leftover marker instead of being purged, and the sliver shows as an "unkept" row. This is exactly what round 2 set out to end.

Probe A confirms it: an 8 MiB kept file, 2 MiB of other video, threshold 6 MiB, and the folder is marked.

**Fix:** use `videoBytes(ih) - bytesOf(gone.Path)`. Better, make `folderHasOtherData` return the bytes of other own-data videos and compare those. Then make scanLeftovers' rule and this one a single function: `folderVerdict(ih, excluding) → purge | mark`.

### M4. Five ways to delete a torrent folder; only one blocks concurrent loads
**Where:**
- `beginPurge` (`engine.go:798-812`) sets `m.purging[ih]`, which `EnsureEngine` waits on. These don't:
  - `deleteDownload`'s unloaded path (`downloads.go:998-1002`: `waitPurge`, then `RemoveAll`, then `forgetTorrent`, without marking);
  - its loaded-with-others path (`downloads.go:995` `unloadLocked`, then `deleteFileData` after unlocking);
  - `RemoveTorrentData`'s unloaded path (`downloads.go:783-795`);
  - `dropEmptyFolder` (`unkept.go:478-490`);
  - `RemoveUnkept` (`unkept.go:326-336`, which unloads and then rewrites files).

**Failure.** The torrent can be reloaded during the deletion: `tickDownloads` runs every 30 s on its own goroutine and re-adds torrents with incomplete records, and players and AddDownload also load torrents. The reloaded torrent opens storage while files are removed or rewritten under it. Worse, `forgetTorrent` wipes the piece-completion rows of a torrent that is live again, or `deleteFileData` marks pieces incomplete after the new torrent cached them as complete.

The fork's size check (`deps/torrent/storage/file-piece.go:108`) self-heals some of this. The probe run also logged `error marking piece not complete ... restoring part file: file already closed` during teardown: storage still working on a dropped torrent.

**Fix:** one primitive, `m.withTorrentExclusive(ih, func(){...})`. It sets `purging` (or a broader "busy" marker that `EnsureEngine` waits on), unloads if loaded, runs the file and completion edits, then releases. Every delete path uses it.

### M5. `Complete` only ever goes from false to true, and it hides live progress
**Where:**
- `downloads_sample.go:111-113` sets it and never clears it;
- `phaseOf` (`:183`) returns Complete when `en.Complete` is set, whatever the live numbers say;
- `downloadView` (`downloads.go:592-596`) then reports `done = size`;
- `tickDownloads` (`:1122`) never resumes it, and `unloadIfDone` unloads it.

**Failure.** Pieces of a finished file become incomplete later. Ways that can happen:
- the fork's `checkCompleteFileSizes` marks them incomplete when a file is missing or short;
- antivirus or the user removes the file;
- storage trouble on Android;
- the completion DB is lost.

The record still shows "done" with 100%, is never re-fetched, and offline play fails at the hole. Nothing surfaces it.

**Fix:** treat `Complete` as a cache. When the torrent is loaded and `p.known && p.done < p.size`, clear it (log it) and let `tickDownloads` resume. Report live `BytesCompleted` whenever it's known.

### M6. Jobs and the "choosing" phase live only in memory
**Where:** `internal/play/jobs.go` and `download.go` (`s.jobs`, `aheadChoosing`). Neither is persisted.

**Failure.** The user taps Download, and the race runs for up to `DownloadStepTimeout` (1 min) per wave, several waves for a season. If the engine restarts during that time (Android kills the engine process in the background; an update; a crash):
- no record and no failed job remain, so the toast and Downloads show nothing;
- the tests' temporary records lapse and are deleted.

The user believes a download was queued.

**Fix:** persist a job at its start, as a pending record per video: `kind: "choosing"`, meta and tier. Resume or fail it visibly at start. The downloads registry is the natural home, as "a record with no winner yet".

### M7. `sinkList` caches a failed format-list fetch as "no list" for the whole process
**Where:** `internal/api/casting_ladder.go:171-196`. `c.sinks[dev.ID] = sink` runs even when `DeviceByURLCtx` or `GetProtocolInfo` failed (the 4 s timeout, a busy TV).

**Failure.** With `sink == nil`:
- `ladder` "tries everything";
- `sinkSpelling` falls back to `video/x-matroska`, which the AU7700 refuses (finding 58: it needs `video/x-mkv`).

So one slow answer at the first cast makes that TV lose original-quality MKV (HDR) for the rest of the engine's life: every cast steps down to a remux after a refusal.

**Fix:** cache only a successful answer (or cache failures for about 1 min). Key the cache by device id plus its location.

### M8. The API trusts every loopback peer, and on Android that means every installed app
**Where:** `internal/api/api.go:1479-1487` (`settingsWriteAllowed`: loopback means allowed), plus `BIND_ADDRESS=127.0.0.1` from `apps/contract/engine-defaults.json`.

**Failure.** On Android every app shares 127.0.0.1. Any app with INTERNET permission can do what the UI does:
- list and read the library;
- add or delete downloads (`/downloads`, `/jobs`);
- cast;
- change settings.

**Fix (contract level):** the app generates a per-launch API secret, passes it to the engine (env) and to the UI (bridge), and the engine requires it on every non-media route. Media routes keep path tokens, as the gateway does.

---

## LOW

### L1. The state feed can publish an older document after a newer one
`internal/api/state.go:127-160`: `refresh()` builds outside `f.mu` and diffs inside it, and it runs from both `run()` and `fresh()` (`GET /state`, subscribe). When two builds interleave, the older one lands second: a patch moves a cast from playing back to connecting, or a job from done back to racing, for up to 1 s. A UI that fires toasts on transitions can fire twice. Fix: a `buildMu` around build-and-publish, or stamp builds and drop any older than the current one.

### L2. Each state tick lists downloads twice, with uncached piece lookups
- `buildState` calls `dl.Downloads()`, then `dl.Disk()` calls `Downloads()` again (`downloads.go:801-805`), at 1 Hz while anything is active.
- Each call runs `unkeptViews` (`unkept.go:128-265`), which walks every recorded folder.
- For each unrecorded video, `ownData` loops over completion lookups until it finds a complete piece. It isn't cached (`unkeptProgress` is), so a spill file scans all its pieces.
- Example: a 10-episode pack with 1.5 GB files and 4 MiB pieces is up to ~3.4k bolt reads per walk, about 7k per second.

Fix: compute `Downloads()` once per build and pass it to `Disk`, and cache `ownData` by (path, mtime, size) like `unkeptProgress`.

### L3. Deleting the video that is playing gets undone
`downloads.go:984-987`: a torrent being read only releases the record. The next reader open (mpv's next range request) runs `notePlayed`, which records it as kept again (`downloads.go:338-363`) and downloads the whole file. Either refuse with `ErrDownloadBusy`, as `RemoveUnkept` does, or remember a "deleted while playing" tombstone until the readers close.

### L4. The race detector is never run, in a codebase whose bugs are locking and ordering
Neither `scripts/test.ps1` nor `.github/workflows/ci.yml` runs `-race`, and it can't run locally (no cgo). The Linux CI runner has gcc. Add `go test -race ./internal/engine ./internal/play ./internal/api ./internal/cast/...` as a CI job, plus the race tests named in M1, M2 and H1.

### L5. A stopped Google Cast connection stays open
`casting_googlecast.go`: `stop` calls `sess.Stop()` but never `Close()`. The castv2 connection keeps its read and heartbeat goroutines (`castv2.go:119,124`) and the receiver app open on the TV until the next `Open` replaces it. Close it on stop and when the session ends.

### L6. `AddDownload` waits for metadata between its check and its record
`downloads.go:255-305`: `AddDownload` reads `existing`, then waits up to 30 s for the metadata, then records. If the torrent's only temporary record lapses meanwhile, `deleteDownload` purges the torrent, and the new record attaches to a dropped `*engine`. It recovers at the next `tickDownloads` (up to 30 s), but a temporary add in that window primes a dead torrent and its measurement reads 0. M4's exclusive primitive and M1's atomic release cover it.

---

## Architecture-level observations

1. **One record-lifecycle owner, with reference-counted origins.** Records are created in 3 places (`AddDownload`, `notePlayed`, `scanLeftovers`/`markFolder`) and deleted through 7 paths: DELETE, lapse, Drop, swap, ahead, retry and cancel. Each path checks its own conditions on a snapshot. The end state: a record is `{key, origins set, intent}`, and there is one `Acquire(origin)` and one `Release(origin)` under `dl.mu`. The data verdict (purge, mark, keep) comes from one `folderVerdict` used by lapse, delete and start. M1, M3 and M4 disappear as classes, not as individual patches.

2. **Folder and torrent operations need one exclusive gate.** Loading, purging, unloading for a file delete, and rewriting `.part` files are all "operations on ih" with different ad-hoc locking: `m.mu` plus `purging`, sometimes nothing. A per-infohash state machine (`loaded`, `unloading`, `purging`, `editing`) that `EnsureEngine` respects would make the engine's disk state provably consistent with the completion DB.

3. **The LAN gateway should be capability-based.** Today it is "a password that opens a filtered proxy to the API". The end state: `Publish` returns an unguessable URL bound to exactly one resource (the file, or its HLS or variant output), with nothing that creates state behind it. Discovery surfaces (the browser page, DLNA Browse) then hand out only those URLs. That also removes the need for `Allowed()` as a security boundary.

4. **Casting is half moved.**
   - Upstream's `api/casting.go` already differs from upstream in 846 of its 913 lines (`diff` against `up-server/main`, unchanged upstream since Nov 3), against the plan's "keeps its functions where they are".
   - Discovery and device state are package-level globals in `api`: `devicesMu`, `deviceClients`, `deviceCache`, `googleCastDevices`, the `rediscover` var.
   - The end state the cleanup plan described: `internal/cast` owns devices and sessions behind a `Session` interface, with one goroutine per device that serializes commands (which also fixes M2), and `api` only translates HTTP. The upstream file is then either reverted to near-upstream or knowingly owned. Right now it's neither, so upstream merges conflict without the code getting the benefit.

5. **Durable intent versus ephemeral race.** Smart play's races are memory-only by design, but a user's "Download" is durable intent. Persist intents (jobs, chosen next episode), not races. On start, turn each saved intent back into a race or a visible failure (M6). On Android the engine process can be killed at any time, so this matters more than on Windows.

6. **Loopback is not an auth boundary on Android** (M8). Before more control surfaces are added (cast session commands, jobs, lifecycle), add a per-launch API secret through the bridge contract, so every new route is born authenticated.

7. **Missing tests on the risky paths:**
   - concurrency between record lifecycle calls;
   - token-to-path scope on the gateway;
   - a stale poll vs a new load on the ladder;
   - concurrent refresh in the state feed;
   - a `Complete` file that later loses pieces.

   The existing suites are strong on single-threaded behaviour (the many `*_test.go` files in internal/engine) and have none of these. Without `-race` in CI (L4), the lock-order and ordering bugs above go untested.
