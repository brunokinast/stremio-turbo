# Part 0: method 1, the video on a second screen

Plan: approved with the owner on 2026-12-06 (the session's plan file, "Casting method 1").

## Done (2026-12-06)
- **Android:** `ExternalDisplay.kt` shows an `android.app.Presentation` with its own video and subtitle views on the first presentation display (HDMI, Wi-Fi display, the emulator's overlay display). `MainActivity` moves mpv between the phone's surface and the TV's (`Player.attach`/`detach(surface)` now tolerate either order), lays the picture out without margins on the TV, replays subtitle styles there, keeps playing when the app goes to the background while a TV has the video, and only turns the phone with the picture while the phone shows it.
- **Bridge:** capability `externalDisplay` and the optional signal `external-display` `{name|null, width, height}`; `bridge.md`'s tables regenerated.
- **UI:** `phonePlayer/useExternalDisplay` (toasts "Playing on X" / "X disconnected: back on this phone") and `ExternalDisplayCard` ("Playing on X · Use this phone as the remote") where the picture was.
- **Conformance:** a new check (only for apps declaring `externalDisplay`): the runner turns the emulator's overlay display on and off mid-play; the video moves, time keeps advancing, and comes back. Android 18/18, Windows 17/17.
- **Checks:** Android unit tests (`ExternalDisplayTest`) and APK, Windows 55 tests, UI lint (0 errors, 253 warnings), tsc (none in our folders), jest 100, build.

## Unverified (needs the S25 and a TV)
- Whether One UI reports a Smart View TV as a presentation display (if not, mirroring still works, but shows the whole phone screen).
- HDR on the embed path on a Wi-Fi display; the TV continuing while the phone is locked; HDMI adapters.

## Note
- `mise run test:android | tail` hangs: the Gradle daemon keeps the pipe open. Redirect to a file instead.
