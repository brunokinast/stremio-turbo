# Stremio Turbo: project directives

One repository holding the owner's Stremio: `ui/` (stremio-web fork, every screen and the Turbo logic), `engine/` (Rivulet Engine fork, the streaming server), `apps/windows/` (stremio-shell-ng fork, the Windows app that hosts the UI, starts the engine and plays with mpv), `apps/android/` (ours, the same for Android), `apps/contract/` (the bridge every app keeps with the UI, and the defaults they share), `deps/` (anacrolix torrent and go-utp forks), `research/` (the measured findings behind every change; start at `research/README.md`). Plans ahead: `docs/roadmap/`. `ui/`, `engine/` (next to upstream's `AGENTS.md`) and `deps/torrent/` keep a short `CLAUDE.md` with their own rules; this file holds what applies everywhere.

## Principles
- **Proper implementations.** Fix root causes where they belong, in whichever folder that is. No patch scripts, runtime monkey-patching or env-var workarounds standing in for a real change.
- **Keep it simple.** Solve what's needed now; no over-engineering. Build on what the code already has before adding new pieces.
- **Keep upstream merges easy.** Self-contained additions with small touch points in upstream files. `apps/windows/` files keep upstream's line endings.
- **Thin apps, shared features.** Product behaviour lives once, in `ui/` and `engine/`; the apps only host the UI, start the engine, play video and do OS chores. A platform difference is a capability flag in the bridge, never a platform check in the UI. A bridge change starts in `apps/contract/bridge.schema.json`, lands in the UI and every app in the same commit, and every app passes `mise run test:contract`.
- **Explore the whole flow, proactively.** Measure first, trace end to end (addon → ui → core → engine → swarm → player), question limits by finding out why they exist, and bring flow-level improvements unasked, with numbers.
- **Research before proposing**, present options with trade-offs, ask when unsure. Discuss, then plan, then build, one part at a time. For UI choices, show a few options with previews.

## Architecture: who owns what
Decisions are split by data (research/findings/49): whoever owns the facts decides.
- **Engine** (`engine/internal/play`, `internal/engine`): every decision on engine facts. Smart play's sessions (rank the page's sources, race them, hand off, hold, swap), the player sessions (name and mark the played record, the Next slot, the mid-episode swap), download jobs and season choosers, rate memory, disk and port health. It publishes one state document: `GET /state`, `GET /state/stream` (SSE snapshot plus JSON Patch). Commands stay REST with typed error codes.
- **UI** (`ui/`): forwards core's inputs the engine can't see (the page's streams, the profile's add-ons via `PUT /addons`, `player.nextVideo`) and presents the state. The client and store are `ui/src/engine/` (types generated from the Go types: `mise run gen`). Smart play's UI is `ui/src/smartPlay/`, used only through `stremio/smartPlay` or a folder index (`autoplay`, `downloads`, `offline`, `notices`, `settings`).
- **Apps** (`apps/windows`, `apps/android`): host the UI, start the engine from `apps/contract/engine-defaults.json`, play with mpv and report player facts (`PUT /play/{id}/player`: position, paused, stalls, buffered ahead). They answer the bridge in `apps/contract/bridge.schema.json`; the UI reaches the player through one adapter, `ui/src/player/target.ts` (the start hold, the in-place swap). Casting targets come in behind the same adapter.

## Workflow
- Commit straight to `main` (LF line endings, `core.autocrlf=false`). Push to `origin` (brunokinast/stremio-turbo) once a change works. Never push to the original projects or force-push.
- Toolchains and commands come from `mise.toml` (pinned node, pnpm, go, rust; `GOWORK=off`): `mise tasks` lists them. Before committing, the touched folder's checks pass: `mise run test:ui` (lint, tests, build), `test:go` (gofmt -s, vet, `go test -p 1`), `test:windows` (cargo test), `test:android` (unit tests, debug APK), or `mise run test` for all (`scripts/test.ps1`); bridge changes also `mise run test:contract windows|android`. The owner's `GOFLAGS=-exec=…goexec.exe`, from `research/lab/tools/goexec`, runs test binaries from a firewall-allowed slot; never run binaries from other paths.
- CI (`.github/workflows/ci.yml`) runs the areas a push touches, in parallel, plus an unsigned installer; docs-only pushes don't run it. Original projects' updates: `mise run sync`. Releases: `mise run release x.y.z` starts the Release workflow, which refuses unless CI passed on main's HEAD and every upstream is merged, then builds that commit with the version stamped, signs and publishes; installed apps update themselves. Nothing release-related runs on the PC.
- User-facing text in the UI goes through `ui/src/smartPlay/i18n.en.json`.
- README images come from `node scripts/readme-images.mjs` (bench, capture, compose): rerun it after UI changes or a new benchmark.

## Testing
- The owner watches **4K HDR**: judge playback changes against 4K HDR sources. Test **muted** and **stop** playback when done.
- Restarting the app for tests is fine. Back up before changing the owner's Stremio account or server settings, and only when asked.
- Never print, commit or log the Stremio auth key, the server IPC key or the update signing key (`~/.stremio-turbo/update-signing-key.pem`, Actions secret `UPDATE_SIGNING_KEY`). Bind services to 127.0.0.1. `research/data/` stays local.
