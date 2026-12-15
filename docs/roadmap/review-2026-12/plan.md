# Architecture review, December 2026: the plan

## How the review ran
Three adversarial reviewers each took one area: [engine.md](engine.md), [ui.md](ui.md) and [apps.md](apps.md). Every finding names its file:line, a failure scenario and a fix. Some were confirmed by throwaway tests:
- engine H1, M1 and M3, through `go test -overlay`, so the repo was untouched;
- apps H1, already fixed in b4daf74f1b.

## Summary
| | high | medium | low |
|---|---|---|---|
| engine | 1 | 8 | 6 |
| UI | 3 | 6 | 7 |
| apps, bridge, release | 3 (1 fixed) | 8 | 7 |

The findings fall into four structural causes. The parts below fix each cause, not each symptom:
1. **Trust boundaries that don't hold:**
   - a LAN token opens the whole engine;
   - loopback is shared with every Android app;
   - whatever first takes port 11470 owns the UI's origin;
   - the Android app accepts a page URL from any intent.
2. **State with several owners:**
   - download records are deleted through 7 check-then-act paths;
   - 5 folder deletes, and only one blocks a reload;
   - casting commands aren't serialized per TV.
3. **The parked player is a mode upstream's Player doesn't know.** A hidden player still navigates, takes gamepad input and resumes local playback.
4. **Facts copied by hand across languages:**
   - error codes, the space rule, the weak-seeders threshold, the video-file regex;
   - the Android app's hand parsing of `/state`, which is how the `episodes` break happened.

## The owner's decisions (2026-12-15)
- Part 7: the full version. A per-launch secret, and the UI served from the app's own files, off the TCP port, on both apps.
- Part 10: the key that signed the installed Android app becomes the release key, kept as an Actions secret, so the phone updates in place.
- All parts back to back, then one trip APK for the TV and phone checks, then the README.

## Parts (in order)

### 1. LAN gateway: capabilities, not passwords (engine H1)
- A token maps to the exact paths published for it: a file, plus its HLS and variant ids. The gateway serves only those.
- The browser page and DLNA Browse hand out only those per-item URLs.
- Gateway requests never create engines or records, and never take `?tr=`.
- Revoke a device's token on Stop and when its session ends.
- Cap `/tx/` encodes at one per device.
- Test: a token can't reach an unpublished path, a different torrent or `hlsv2?mediaURL=`.

### 2. One owner for a record's life (engine M1, M3, M4, M5, L3, L6)
- **Releasing a record:**
  - `Release(ih, idx, origin, cond)` under `dl.mu` replaces internal `Remove` calls. It deletes only when no origin is left, or when `cond` still holds;
  - `DELETE /downloads` stays the only unconditional delete.
- **Deleting data:** one `folderVerdict(ih, excluding)` decides purge or mark. Delete, lapse and startup all use it, and it doesn't count the file being deleted.
- **Exclusive work on a torrent:** `withTorrentExclusive(ih, fn)` makes `EnsureEngine` wait. Every folder delete and `.part` rewrite goes through it.
- **`Complete` is a cache:** a loaded file that is short of its size clears it and resumes.
- **Deleting the playing file:** it is refused while it streams, as unkept rows already are.
- **Tests:** lapse vs promote, Drop vs play, swap timer vs manual, reload during delete, lost pieces.

### 3. Casting: one command lane per TV (engine M2, M7, L5, UI H1's engine side)
- **One lane per TV:** a goroutine (or mutex) per device runs load, advance, retry and stop.
- **Stale commands:** each load has a sequence number; a stale poll or `/cast/retry` can't load an older rung. A new load closes the old session's poll when it *starts*.
- **The TV's remote Stop vs the end:**
  - the session keeps the last position seen while playing;
  - `ended` only within a few seconds of the duration;
  - otherwise a new `stopped-on-tv` status, with that position.
- **`sinkList`:** only successful answers are cached.
- **Google Cast:** the connection closes on stop.
- **Tests:** a fake renderer that reports STOPPED during a second load; remote Stop mid-video.

### 4. The parked player's contract (UI H2, H3, M2, M6, L2, L3, L7)
- **A pure `castEndAction`:** `castEndAction(was, now, {parked, resumeHere, binge, hasNext})` makes every end decision; the hook only carries it out. Table-tested.
- **What a parked player never does:**
  - navigate;
  - show its picture or resume playback;
  - take gamepad or wheel input (Media Session stays, so the OS media keys drive the TV).
- **Endings while parked:**
  - failed or taken: a toast with the reason;
  - stopped: "Stopped on <TV>".
- **Second screen:** "Play on this phone" reopens the player.
- **Smaller fixes:**
  - the start hold is keyed by stream URL, not by mount;
  - `setParked` publishes only real changes;
  - no TV follow on Back (POP).
- **Moving our code out of upstream's file:**
  - our code in upstream's `Player.js` moves into `usePlayerTurbo`, leaving a few one-line hooks;
  - the dead `playbackDevices` goes.
- **Tests:** `getNextViews` and `castEndAction`.

### 5. Facts come from the engine (UI M1, M3, M4, L1, L4, L5, L6, arch 3, arch 5)
- **Error codes:**
  - the engine's error codes (play, cast and `ahead-failed`'s reason) become generated unions;
  - the UI maps them with `Record<Code, string>`, so a missing text fails `tsc`;
  - one engine client and one error type (casting joins `engineFetch`).
- **Season rows and downloads:**
  - the engine publishes `SeasonRow.fits` and `SeasonRow.weak`, plus `Download.playable` and an always-set `type`;
  - the UI's `SPARE`, `WEAK_SEEDERS`, `NOT_VIDEO` and type guesses go.
- **State store:**
  - a fatal stream error (non-200) falls back to polling at once;
  - one sync in flight;
  - nothing republishes when `rev` hasn't changed.
- **Small UI fixes:**
  - the delete dialog reads live sizes and says when playing items were skipped;
  - the mini bar's height pads every scroll area;
  - the controller's ± steps are relative;
  - the remaining labels and units go through i18n.

### 6. Android hardening (apps H2, H3 part 1, M2, M3, M4, L1, L2, L3, L4, L6)
- **Untrusted input:**
  - `webui-url`, `mpv-diag`, `mpv-opts` and `surface-fps` only in debug builds, and only for localhost;
  - intents take only `content://` torrents.
- **The engine:**
  - the engine is "ready" only when `/settings` echoes this launch's secret;
  - an engine that stops is noticed and restarted, and KeepAlive treats a dead engine as idle;
  - KeepAlive follows `/state/stream` instead of polling the whole state every 3 s.
- **The WebView:**
  - navigation stays on the UI's origin; other links open in the browser, and `magnet:`/`stremio:` go to open-media;
  - `onRenderProcessGone` rebuilds the WebView instead of killing the process (and the engine);
  - a page reload resets the bridge (`ready`, `reply`) and queues opens until `app-ready`.
- **Small fixes:**
  - `win-visibility-changed` on app-ready, onStart and onStop;
  - the foreground service stops itself (no start/stop race).

### 7. Loopback authentication (engine M8, apps H3 part 2): **decision needed**
- **The secret:** a per-launch API secret from the app. It goes to the engine through the environment and to the UI through INIT. The engine requires it on every non-media route; media routes keep their path tokens.
- **The UI's origin:** off the TCP port, so a squatter can't own it:
  - Android: `WebViewAssetLoader`;
  - Windows: a virtual host mapping.

  It touches the contract, the UI, both apps and the engine in one commit (the bridge rule).

### 8. Windows app (apps M1, M8, L5, arch 6)
- mpv observers deduplicated, as Android does.
- ffmpeg and ffprobe built from the same recipe as Android's (9.1).
- The updater matches the architecture.
- The dead `dragdrop` and the IPC dev-mode leftovers removed.

### 9. Bridge contract (apps M7)
- Real JSON Schema for the args.
- `sub-add`/`sub-remove` listed with their capability.
- `bridgeVersion` in INIT.
- The UI contract test covers stremio-video's ShellVideo.
- Conformance gains: repeated observe, reload with app-ready resends, and the navigation policy.

### 10. Release pipeline (apps M5, M6): **decision needed**
- **Signing the Windows update:** a separate job on a fresh runner, which runs no package manager and uses a protected `release` environment.
- **Android:** a release build signed with a real key, built by the Release workflow. Optionally an in-app update through the same ed25519 descriptor.

### 11. Durable download intent (engine M6)
- A job is saved when it starts, as a pending record per video.
- At startup it resumes, or fails visibly.

### 12. Checks that would have caught these (engine L4, apps arch 3)
- A `go test -race` job in CI, on Linux, which has gcc.
- The conformance page on the Android emulator in CI.

### 13. Casting moves out of upstream's file (engine arch 4)
- `internal/cast` owns devices and sessions, with the lane from part 3.
- `api` only translates HTTP.
- Upstream's `casting.go` returns to near-upstream.

## Then
The README rework, which presents the Windows and Android features together.

## Done
- **Part 1 (LAN gateway):**
  - A token is now a grant of what was published under it:
    - a file by its path;
    - subtitles by path and query;
    - an HLS transcode by its id, with its `mediaURL`;
    - converted copies of a granted file.
  - Publishing under an expired or revoked token fails. Stop revokes the device's token.
  - A token runs one ffmpeg at a time: a new request stops the earlier one.
  - Tests: `TestTokenReachesOnlyWhatWasPublished` and `TestOneEncodePerToken`.
  - Revoking when the TV ends a session by itself waits for part 3's per-TV lane, since a stale poll could otherwise revoke a new cast's token.
- **Part 2 (records):**
  - Deletes are now checked when they happen, not when the caller looked:
    - `deleteDownload(k, cond)` checks `cond` under `dl.mu`;
    - the lapse path re-checks `stillLapsed`;
    - the play service's `Remove` became `Release(origins, keepComplete)` (`ReleaseDownload`), which deletes only what its origins alone wanted;
    - Drop uses it too.
  - Torrent folders are edited behind one gate: `lockTorrent` (unload, then make `EnsureEngine` wait) is used by every folder and file delete, by `RemoveUnkept` and by the residue sweep. `removeFolder` gives up if a record appeared meanwhile.
  - Whether a folder is worth keeping (`keepsFolder`) no longer counts the file being deleted.
  - `Complete` is now a cache: a loaded file that is short gets fetched again.
  - Deleting the file being played returns `busy`.
  - Tests: `downloads_release_test.go`, plus a drain test with a file really on disk.
- **Part 3 (casting lane):**
  - Load, stop, `/cast/retry` and the ladder's `advance` now run in the TV's lane (`casting.lane`).
  - A load supersedes the old session's poll as soon as it starts.
  - `advance` checks, inside the lane, that its session is still the TV's cast. Test: `StaleAdvanceLoadsNothing`.
  - The TV's remote Stop before the end is the new status `stopped_on_tv`, with the last position seen playing. Only within 30 s of the end is it `ended`. The UI treats it as a stop for now; part 4 refines that.
  - A session that ends on the TV revokes its token, in the lane, unless a newer cast took the device.
  - `sinkList` caches only an answer; a failure is asked again after a minute.
  - A Google Cast connection closes on stop.
- **Part 4 (parked player):**
  - **The cast's end:** `cast/castEnd.ts` decides it, by status × parked × resumeHere × binge watching. Parked, the player never navigates. The end follows the next episode on the TV (`moveParked`: the router moves the parked view to the next player address, same key), or the player closes with a toast that names the TV and the reason. A parked player never shows its picture or plays here. The Smart View "Play on this phone" opens the player first.
  - **Input:** gamepad and content navigation register only while the route has focus. `useContentGamepadNavigation` gained an `enabled` argument.
  - **Smaller fixes:**
    - the start hold is keyed by the stream, so a reused (parked) player takes it;
    - `setParked` publishes only real changes.
  - **Moved out of upstream's file:** the casting block left `Player.js` for `routes/Player/usePlayerTurbo.ts`. The router's view logic is pure and tested in `router/views.ts`.
  - **Tests:** `tests/cast/castEnd.test.js` and `tests/router/views.test.js`. castrepro dlna and leave pass against the dev app.
  - **Not done:**
    - L7 (Back into an older player while one is parked) stays as upstream's behaviour;
    - `playbackDevices` isn't dead (upstream's OptionsMenu uses it).
- **Part 5 (facts from the engine):**
  - **Error codes:**
    - `types.PlayErrorCode` and `types.CastErrorCode` are generated unions, and the UI maps them with `Record<Code, …>`, so a code without its text fails `tsc`. New texts: `no_episode`, `no_leader`, `conflict`.
    - `ahead-failed` carries a `JobReason`, shown in words.
    - Casting uses the engine's one client and its `EngineError`.
  - **Rules and fields:**
    - tsgen emits number constants (`Values`): `WeakSeeders` comes from Go.
    - The season row's space rule uses the engine's `disk.spare`.
    - Downloads carry `playable`, which replaces the UI's file-name regex.
    - A video's `type` is always set (guessed from its id for older records).
  - **State store:**
    - a stream that closes for good (non-200) falls back to polling at once;
    - one sync in flight;
    - a poll of the same revision changes nothing.
  - **Small UI fixes:**
    - the delete dialog reads live rows and says when playing files stay;
    - the mini bar's room is one global rule over every nav-bar page;
    - the mini bar's open target is a real button;
    - the controller's labels go through i18n;
    - ± taps add up until the TV answers.
- **Part 6 (Android):**
  - **Untrusted input:**
    - `webui-url` counts only in a debug build and only for localhost (`DevUrl`, tested); the mpv diagnostics are debug-only too;
    - intents open only `content://` torrents and magnets.
  - **The WebView:**
    - only the UI's own origins load in it; other links open outside, and `magnet:`/`stremio:` go to open-media;
    - a renderer that dies recreates the activity instead of killing the process (and its engine);
    - a page reload waits for `app-ready` again;
    - `win-visibility-changed` is sent on app-ready, onStart, onStop and fullscreen changes.
  - **The engine:**
    - it counts as ready only while its thread runs, so another server on the port isn't taken for it;
    - an engine that stopped starts again, and KeepAlive treats it as idle after 3 failed polls;
    - the foreground service is stopped only once it's up (or 10 s later), so it can't crash on a start/stop race.
  - **Not done:** KeepAlive still polls `/state` every 3 s instead of following the stream. Measure its cost first; the document is small while idle.
- **Part 7 (loopback key):**
  - **The engine:** with `RIVULET_API_KEY` set, every route but media reads (GET/HEAD of a file, HLS, subtitles), the UI's files and `/identity` answers 401 `no_key` (`api/apikey.go`, tested). `GET /identity?nonce=` returns HMAC-SHA256(key, nonce), so the app can tell its own engine from whatever else holds the port without sending the key. The same test vector is checked in Go, Kotlin and Rust.
  - **The key and the contract:** the key is made once per install, kept in the app's private files (Android `noBackupFilesDir/api-key`; Windows `%LOCALAPPDATA%\rivulet-engine\api-key`) and never logged. The contract passes it as `{apiKey}` and leaves it out for development runs.
  - **Android:**
    - the engine counts as ready only once it proves itself;
    - the WebView gets the key as an HttpOnly cookie for the engine's origin, set only after that proof;
    - the app's own calls send the `X-Turbo-Key` header.
  - **Windows:**
    - the WebView adds the header to every request to the engine;
    - adopting a running engine needs its proof first.
  - **Checked on both apps:** the built app's page gets 200, and another program gets 401.
    - Windows: `test:contract windows` 17/17.
    - Android, on the emulator: the page loads from the engine, its scripts don't see the cookie, and `test:contract android` passes 19/19.
  - **What changed from the plan, and why:** the UI stays at `http://127.0.0.1:11470/web/` instead of moving to the app's own files. Moving it changes the page's origin, so its storage starts empty: the Stremio login, settings and quality memory would be lost (a sign-in again, and a migration to write). The identity proof covers the same risk: the app loads the UI, and sends the key, only after the engine on the port proves it's ours. Moving the origin can still come later, with a migration.
- **Part 8 (Windows):**
  - **mpv:** one observer per property; observing again replaces it, as on Android, so a change goes out once however many times the player opened.
  - **FFmpeg:** 4.4 (2021) replaced by BtbN's 9.1 LGPL shared build, the version Android ships. It's mirrored to this repo's release `ffmpeg-windows-n9.1-r1` and pinned as `windowsFfmpeg`, and the installer deletes the old DLLs. Checked on this PC: the 4K HDR → 1080p H.264 conversion with its tone mapping (Media Foundation, AMF) and the remux. The installed size grows from 62 to 155 MB.
  - **Updater:** it takes only its own architecture's installer (`arch`, x64 by default).
  - **Dead code removed:** the `dragdrop` message (dropped files still don't open a window) and the `stremio_server_ipc_key` injection.
- **Part 9 (bridge contract):**
  - The schema lists `sub-add` and `sub-remove` (capability `nativeAssSubtitles`). The UI's contract test now scans stremio-video's `withHTMLSubtitles` as well as ShellVideo.
  - INIT carries `bridgeVersion`, and the conformance page checks it against the schema it fetches.
  - A new conformance step, "observing again still sends each change once", failed on the old Windows build (3 messages) and passes on the new one.
  - Results: `test:contract windows` 18/18, android 20/20.
  - **Not done:** method args as real JSON Schema. They stay as prose, and the conformance page exercises them.
- **Part 10 (release):**
  - The Release workflow builds Windows and Android in jobs of their own, with no keys.
  - A `publish` job holds the keys: a fresh runner that checks out the scripts alone, installs nothing and builds nothing. It signs the APK (zipalign plus apksigner from the runner's SDK) and the Windows update files, then publishes. The release carries `StremioTurbo-<v>-android.apk` and `StremioTurbo-android.apk`.
  - Android has a `release` build type: unsigned, not debuggable, so the development extras are off.
  - The signing key is the one that signed the phone's debug builds (SHA-256 DD:46…CA:00), now the Actions secrets `ANDROID_SIGNING_KEYSTORE` and `ANDROID_SIGNING_PASSWORD`, so the phone updates in place.
  - Checked on this PC: a release build signed the same way has that certificate and runs on the emulator (not debuggable, engine up behind its key, UI loaded). The workflow itself runs at the next `mise run release`.
  - **Not done:**
    - an in-app update on Android;
    - a protected environment with reviewers (it would add a manual approval to every release).
- **Part 11 (durable intent):**
  - `play/journal.go` keeps the jobs that are choosing in `jobs.json`.
  - A job a restart cut short is published as failed with the new reason `interrupted`, until dismissed. The UI, the Android notification and the toasts say it in words.
  - Races aren't resumed: their sources were the page's, gone with the restart.
  - Test: `TestInterruptedJobShowsFailed`.
- **Part 12 (checks):**
  - CI has a Linux `race` job: `go test -race` over `internal/engine`, `play`, `api` and `cast`, on every push that touches the engine.
  - **Not done:** conformance on an Android emulator in CI. It's slow and flaky on hosted runners (this PC's emulator wedged once during this work); the Android contract still runs by hand.
- **Part 13 (casting's file):**
  - `casting.go` was 846 of 913 lines ours, so it's now openly owned: a header says so, and so does `engine/CLAUDE.md`.
  - Finding TVs moved to `casting_discovery.go`: SSDP, the device cache, typed addresses and the hardened UPnP client.
  - Reverting toward upstream would undo the TV-verified behaviour.
  - **Not done:** moving devices and sessions into `internal/cast` behind a per-TV goroutine. Part 3's lanes give the serialization that move was for, and the rest is churn on code the real TV verified.
