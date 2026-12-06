# Part 2: the engine's casting foundation

## Plan (after exploring)
- **Found:**
  - Core already drives DLNA through the engine's `/casting` routes (`engine/internal/api/casting.go`: discovery, load, play/pause/seek/stop, status; off unless `RIVULET_ENABLE_DLNA`).
  - It sends the stream URL the local player would use: `http://127.0.0.1:11470/<infoHash>/<fileIdx>`. A TV can't reach that address, so today DLNA can't play anything from Turbo even when enabled.
  - The DIDL `<res>` has no `protocolInfo`, which Samsung and LG want.
- **What this part builds:**
  - **`engine/internal/cast/gateway.go`:** the LAN media gateway. A listener on the Wi-Fi address only, with the API still on 127.0.0.1.
    - It opens lazily on the first cast and closes when no token is left.
    - Every URL carries a random per-cast token (`/c/<token>/...`).
    - It serves only media paths (`/<infoHash>/<fileIdx>...`, `/hlsv2/...`, `/subtitles.vtt`). Everything else gets a 404.
    - Requests pass to the engine's own handler as loopback requests.
    - `Publish(localURL)` turns an engine URL into the TV's URL; other URLs (remote http) pass through.
  - **LAN address:** the local address of a UDP "connection" to a public IP. No packet is sent, and it works on Android, where `net.Interfaces` is blocked.
  - **Port:** `RIVULET_CAST_PORT`, default 11471 (a stable address to type for the browser method later), falling back to any free port.
  - **`casting.go`:** load and subtitles publish their URLs through the gateway. DIDL gains a title, `protocolInfo` (`http-get:*:<mime>:DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000`) and a subtitle `res` when given.
  - **`engine-defaults.json`:** `RIVULET_ENABLE_DLNA=1` for Turbo.
- **Deferred to Part 3,** where it's exercised end to end with Kodi: status polling as player facts.
- **Reuse:** `api.New`'s handler as the gateway's inner handler; `hostAllowed`; `isInfoHash`.
- **Tests (Go):**
  - a valid token is required;
  - the path allowlist;
  - `Publish` rewriting;
  - the listener refuses non-media paths;
  - Range requests pass;
  - the DIDL carries `protocolInfo`.
- **Risks:**
  - The Windows firewall may prompt for the new port. The engine's existing program rule should cover it; checked by hand.
  - Core's casting `time` and `source` contract is unchanged.

## Done (2026-12-06)
- **Built:**
  - `engine/internal/cast/gateway.go`: the LAN gateway, with these properties:
    - it listens on the Wi-Fi address only, on `RIVULET_CAST_PORT` (11471, or any free port);
    - it opens on the first cast and closes when every token has gone unused for 6 h;
    - each device gets its own token;
    - only GET and HEAD are served, and only for a torrent file, `/hlsv2/...` or `subtitles.*`;
    - dot segments and encoded slashes are refused;
    - requests reach the engine's handler as loopback requests, with Origin and Referer dropped.
  - `casting.go`: DLNA load publishes the player's URL, and the Samsung subtitle sidecar in `?subtitles=`, through the gateway. The DIDL now carries a title and `protocolInfo` with DLNA.ORG_OP=01 and streaming flags; the MIME comes from the file name, with MKV as the default.
  - `engine-defaults.json`: `RIVULET_ENABLE_DLNA=1`. The Windows pinned-env test was updated to match.
- **Tests:**
  - gateway: path allowlist (including traversal), Publish rewriting only engine URLs, token required, POST refused, expiry closes the listener, a real TCP fetch;
  - DLNA load against the fake AVTransport: the published URI, the published sidecar, protocolInfo, and an API URL refused with 502.
  - Checks: `test:go`, `test:windows` 55, `test:android` all green.
- **Deviation:**
  - The registry and session state machine aren't separate types yet. With one provider, `casting.go`'s device cache is the registry. They arrive with the second provider (Google Cast, Part 5), where merging by IP is first needed. This keeps it simple, as the root CLAUDE.md asks.
  - Status as player facts moved to Part 3, which has a renderer (Kodi) to measure against.
