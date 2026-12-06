# Part 4: mirroring-only TVs in the list, and "Can't find your TV?"

## Plan (after exploring)
- **Wi-Fi Direct screens (method 5), through the bridge, not the engine.** This deviates from the overnight plan's "the app posts to the engine": the list only matters to the sheet, and tapping one needs the app anyway (`open-cast-picker`). So the app reports what it sees, like `external-display`, and the engine stays free of an Android-only concept.
  - **Schema:**
    - capability `nearbyScreens`;
    - method `find-nearby-screens` (none);
    - signal `nearby-screens` `{screens: {name, address}[], searching, denied?}`.
  - **Android `NearbyScreens.kt`:**
    - `WifiP2pManager.discoverPeers` for 20 s. A peer is a screen if its WFD info says sink (API 30+) or its primary device type is category 7 (Displays). The test is a pure function, unit tested.
    - Permission: `NEARBY_WIFI_DEVICES` (neverForLocation) on 33+, fine location up to 32, asked when the sheet opens.
    - Emulator without P2P: answers an empty list.
  - **UI:** `src/cast/useNearbyScreens` asks when the sheet opens. The sheet lists the screens as "{name} · screen mirroring"; a tap opens the system picker.
- **"Can't find your TV?" (method 10):**
  - **Engine** (`internal/cast/probe.go`, route `/cast/...`):
    - `GET /cast/probe?host=<ip>` (private addresses only), which:
      1. sends a unicast SSDP M-SEARCH for a MediaRenderer;
      2. TCP-probes the ports of Google Cast (8009), LG webOS (3000/3001), Samsung (8001/8002), Roku (8060) and AirPlay (7000).
    - A DLNA answer is added to the device list, so it appears under the TVs and casts like any other.
    - `GET /cast/network`: the LAN address, and how many UPnP devices answer an `ssdp:all` search (2 s).
  - **UI:** a "Can't find your TV?" row opens a help view in the sheet:
    - a manual IP field with what was found;
    - the network check's verdict: not on Wi-Fi / this Wi-Fi blocks discovery / discovery works;
    - the hotspot steps.
- **Tests:**
  - Android: `isScreen` unit tests.
  - Engine: the probe against a fake SSDP responder and listeners on loopback, private-address-only, the network report.
  - UI: the verdict function.
  - Conformance: `find-nearby-screens` answers a `nearby-screens` signal.
- **Risks:**
  - No Wi-Fi Direct sinks on the emulator, so the real list needs the S25 and a TV.
  - P2P discovery may briefly drop Wi-Fi throughput on some phones. The search runs only while the sheet is open (20 s).

## Done (2026-12-06)
- **Built as planned.**
  - Bridge: `nearbyScreens`, `find-nearby-screens`, `nearby-screens`.
  - Android `NearbyScreens.kt`, with its permission in the manifest and asked when the sheet opens.
  - Engine `internal/cast/probe.go`, plus `/cast/probe` and `/cast/network` (in openapi.json). A typed-in DLNA TV joins `/casting`'s list, and is fetched directly on later searches.
  - UI `src/cast/CastSheetExtras` (nearby screens, Mirror screen, "Can't find your TV?" with verdict, address check and hotspot steps) inside upstream's menu through a `children` slot. The mirror row moved here.
- **Measured here:**
  - `/cast/network` on the home Wi-Fi: LAN 192.168.0.124, 1 responder, in 2.0 s.
  - `/cast/probe` takes 3 s when nothing answers.
  - A public address is refused (`bad_host`).
  - Conformance: Android 19/19, including the new nearby-screens check (the emulator answers an empty list). Windows 17/17.
- **Deviation:** Kodi on this PC can't be probed by address, because Windows' own SSDP service holds port 1900. So the probe also tries the known description URLs: Samsung `:9197/dmr`, Sony `:52323/dmr.xml`. Unicast search and these URLs are unit-tested only, against a fake responder.
- **Unverified (needs the S25 and a TV):** the Wi-Fi Direct list on real hardware, One UI's permission dialog, and a probe of a real TV.
