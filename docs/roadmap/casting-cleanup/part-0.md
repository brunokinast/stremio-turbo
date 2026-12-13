# Part 0: Instrument and reproduce

**Plan:** engine logs for discovery, the LAN pick, every cast command and every media-server request; a harness that drives the real UI to a stand-in TV; finding 57 ("before").

## Done
- Stopgap committed (58455dc4e6), trip-2 APK published (`android-trip-2` prerelease).
- Logs: `casting: discovery`, `casting: cast command` (`engine/internal/api/casting_log.go`), `cast: listening for TVs` (interface), `cast: media server request`.
- Harness: `research/lab/cast/castrepro.mjs` + `faketv.mjs` (DLNA renderer, media-app client, headless Edge as the TV browser).
- Found and fixed by the harness: the cast sheet sent its `/cast/*` requests to the engine's LAN address (refused: the API is loopback only); it now uses core's loopback transport URL.
- Found for Part 1: TVs appear only at the next discovery round (up to 30 s); the status poll fails (502) when a TV omits `RelCount`/`AbsCount`; the media server doesn't answer M-SEARCH on the PC (NOTIFY only) and its items lack size and duration; the TV page keeps "Press OK to start." while playing.
- Results: `research/findings/57-casting-flow.md`. All three PC paths (DLNA, the TV's browser, the media app) now pass from the real UI.
- Not yet: a "TVs met" record (folds into Part 1's discovery state); the emulator harness for Smart View stays manual (the overlay display, as in finding 57).
