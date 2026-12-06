# Part 1: method 2, the "Mirror screen" button

## Plan
- **What:** a button that opens the system's own mirroring picker, since apps can't connect to Miracast receivers themselves (AOSP: only the system holds `CONFIGURE_WIFI_DISPLAY`). Once the system connects, Part 0's second screen takes the video.
- **Bridge (schema first):** capability `mirrorScreen` and the optional method `open-cast-picker` (no args).
  - Android: `Settings.ACTION_CAST_SETTINGS`, falling back to `ACTION_WIRELESS_SETTINGS`.
  - Windows: the Cast panel (`ms-settings-connectabledevices:devicediscovery`; if that URI doesn't open the Cast flyout on Windows 11, send Win+K).
- **UI:** the player's cast menu (`routes/Player/CastDevicesMenu`, upstream) gets a "Mirror screen" row at the bottom when the app declares `mirrorScreen`. The cast button opens the menu whenever the app has it, even without DLNA devices. Part 3 replaces the menu's contents with the cast sheet; this row moves there.
- **Reuse:** the `open-external` pattern in `apps/windows/src/stremio_app/app.rs`, `Bridge.invoke` on Android, `CastDevicesMenu`'s `Option` rows.
- **Tests:** the schema-to-UI contract test (`bridgeContract.test.js`), the Windows handshake test (`contract.rs`), an Android unit test that the handshake declares it; by hand, the settings screen opens on the emulator, and the Cast panel opens on Windows (screenshot).
- **Risks:** the emulator may have no cast settings screen, in which case the fallback opens Wi-Fi settings. One UI's landing screen stays unverified until the S25.

## Done (2026-12-06)
- **Built as planned.** Capability `mirrorScreen`, method `open-cast-picker` (schema, both apps, `bridge.md` tables). Android starts `Settings.ACTION_CAST_SETTINGS` (falls back to wireless settings); Windows opens `ms-settings-connectabledevices:devicediscovery`. The player's cast menu shows "Mirror screen to a TV" at the bottom, and the cast button now opens the menu whenever the app has the picker, even with no stream URL for DLNA.
- **Verified here:**
  - Windows: the URI opens the real Cast panel ("Transmitir", Win+K; screenshot taken).
  - Emulator: the bridge message sent from the real UI page opened `Settings$WifiDisplaySettingsActivity` (Android's own cast screen).
  - Checks: conformance Android 18/18, Windows 17/17; Windows 55 tests; UI lint, tsc, jest 100, build.
- **Unverified:** which screen One UI opens for `ACTION_CAST_SETTINGS` on the S25 (Smart View's picker or a settings page).
