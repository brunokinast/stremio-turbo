# A4: Smart View (mirroring) on the S25, with the PC as the TV

Goal: verify casting methods 1, 2 and 5 (docs/roadmap/casting.md) on a real phone. Step 7 of
`s25-tests.md` and tests 1–4 of casting.md's "Tests that decide the details".

## What
1. **The PC as a Miracast receiver.** Windows' Wireless Display ("Projecting to this PC", optional
   feature `App.WirelessDisplay.Connect`). The PC's Intel AX210 reports Wi-Fi Direct support; the
   "graphics driver: no" in `netsh wlan show drivers` is about sending, not receiving.
2. **Method 2, Mirror screen button:** where `ACTION_CAST_SETTINGS` lands on One UI (casting.md test 3).
3. **Smart View connects to the PC:** driven with adb (`uiautomator dump` + taps); the PC accepts.
4. **Method 1, the video on the second display:** does Android list the mirror as a presentation
   display (`dumpsys display`, `ExternalDisplay` log "video on …")? Does mpv play full screen on
   it, 4K HDR source, subtitles, with the phone as the remote? Picture checked by a PC screenshot of
   the Connect window.
5. **Method 5, Wi-Fi Direct list:** does the cast sheet list the PC as a Miracast sink, and does a
   tap open the picker (casting.md test 4)?
6. **Isolation (test 2):** only if the PC can join a network that isolates clients; otherwise noted
   as not verified.

## Risks / fallback
- Installing the feature needs admin: one UAC prompt on the PC for the owner.
- If the PC can't receive (driver), fall back to the emulator overlay display already verified, and
  leave real mirroring to a TV on the trip.
- Samsung may mirror at 1080p with the phone's aspect; Presentation should still get its own display.

## Record
Results in `s25-tests.md` (step 7), casting.md status table, memory.

## Done (2026-12-09)
- **Receiver:** Wireless Display installed (one UAC prompt); the S25's Smart View found and mirrored to the PC.
- **Test 1 (presentation display): yes.** The mirror is display 7, 1920×1080, `FLAG_PRESENTATION`; our Presentation window is on it, full screen. 4K HDR10 HEVC + E-AC-3 and a 4K DV 7 remux played with embedded subtitles drawn on the TV; phone as remote (mute, ±10 s, pause, seek); ending the mirror returns the video to the phone at the same position, paused.
- **Test 3 (where the cast settings land):** One UI's `ACTION_CAST_SETTINGS` is a bare "Google Cast" page that found nothing. Fixed: Mirror screen opens Smart View's `CastingDialog` first (exported; verified from the app).
- **Test 4 (Wi-Fi Direct list):** the cast sheet lists "DESKTOP-BRUNO · screen mirroring"; a tap opens the picker. Fixed the "No cast devices found" line shown above it.
- **Found on the way:** the Android app never defined `window.qt`, so stremio-video sent every HEVC / E-AC-3 / embedded-subtitle file through the server's HLS transcoder (1080p H.264 SDR) instead of giving mpv the original. Fixed in the shim, like the Windows app.
- **Not verified:** test 2 (isolating network), a real TV, HDR on the TV (the PC's receiver is SDR). Windows' receiver needed a restart before a second connection.
