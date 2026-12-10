# Things to check on the S25 (owner, 2026-12-10)

The cleanup was checked on Windows and the emulator: Go and Jest tests, plus the real app driving the same flow. These need the phone. The final build (b71e2d04f, CI-checked commits, already built on the PC) only needs installing over USB: plug the phone in, then `adb install -r apps/android/app/build/outputs/apk/debug/app-debug.apk`. About 10 minutes, muted, no playback needed.

1. **Download from a quality row.** Open an episode, scroll to the qualities and tap ⬇ on one.
   - The race panel shows "Choosing the best … source to download…", with the sources and their speed bars, "Download fastest now" and Cancel.
   - It ends in a blue-green banner above the qualities: "Downloading … · N% · MB/s · min left".
2. **Leave and come back while it chooses.** Tap ⬇, go back to the Board, return within a few seconds. You see the race panel again, or the banner if it already chose. Nothing starts twice, and the download isn't cancelled.
3. **Same quality again.** That row's ⬇ is gone while it downloads; other qualities still have one.
4. **Heading.**
   - Open the show from Continue Watching: the episode's heading reads "Continue · Peaky Blinders · S6 E1 · …".
   - Open an episode from the episode list: the heading reads "Peaky Blinders · S6 E… · title", without "Continue".
5. **Episode list.** The episode's chip says "Choosing…", then "N% · MB/s · min left", then "On disk".
6. **Notifications.**
   - Tap ⬇ and lock the phone at once: a notification "Peaky Blinders S06E0… · Choosing the best source…" with Cancel, then the usual progress one.
   - The progress notification's button now reads Delete (it deletes the file).
7. **Downloads screen.**
   - No "Testing" rows while a race runs.
   - No 0% E2/E3/E5 rows next to S6E6. The current ones should disappear: they hold only S6E6's edges.
   - A download still choosing shows under "Starting", with Open and Cancel.
8. **Cancel.** Tap ⬇, then Cancel in the race panel: the page goes back to the qualities, with no "Couldn't download" banner.
9. **Clean up.** Delete what you downloaded in these checks (S6E6 stays).

If something looks wrong, a screenshot and the time are enough: the engine log names every download ("play: download started / kept … measured=…").
