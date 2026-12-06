# Part 6: the TV's browser (method 6) and LG launch (method 7)

## Plan (after exploring)
- **A browser target in the engine** (`internal/cast/browser.go`), so the TV's web browser is a TV like any other.
  - **Arming:** "Open in the TV's browser" arms it (`POST /cast/browser`). The gateway then serves a short address to type with a remote, `http://<phone ip>:11471/`: a minimal page with a `<video>`. It serves nothing else without a token, and only while armed; it disarms after 30 min unused or on `DELETE`.
  - **In `/casting`:** while armed, the target appears as "TV's browser" (`type: "browser"`). Casting to it is core's ordinary CastToDevice, so the player's controls, the position follow and subtitles all work through the same commands. The page polls `/c/<token>/tv/poll` each second with its position, and gets the media, commands and subtitles back.
  - **Formats:** MP4/WebM go direct; everything else goes through `/hlsv2` (native HLS in Tizen's, webOS's and Safari's browsers). Where `<video>` has no HLS (desktop Chrome/Edge), the page falls back to the direct file. Subtitles are a WebVTT `<track>`.
- **UI:** the sheet's "Open in the TV's browser" arms the target, shows the address in large type, and starts the cast to it.
- **LG** (`internal/cast/lg.go`): an SSAP client over websocket (`coder/websocket`, already a dependency).
  - It registers once; the TV asks "Allow" the first time, and the key is stored in the engine's data folder.
  - Then `ssap://system.launcher/open {target: url}` opens the browser page by itself.
  - An LG found by DLNA discovery or the probe (port 3000) gets "Open on <TV>" in the sheet: `POST /cast/lg/open?host=`.
- **Tests:**
  - the page and poll on the gateway (armed vs not, token, commands and their sequence, position read back as status);
  - the browser target through `/casting`;
  - the page itself in desktop Edge (headless);
  - SSAP against a fake websocket TV (register with a prompt, then a stored key, then open).
- **Deviation:** the LG emulator is skipped. It's a VirtualBox VM from LG's SDK whose second-screen service (SSAP) isn't documented as running there, and the fake covers the protocol. VirtualBox gets uninstalled in Part 8.

## Done
- **Built:**
  - `internal/cast/browser.go` + `tv.html` (embedded): the page at the gateway root, served only while armed (30 min idle; `DELETE /cast/browser`). It polls `/c/<token>/tv/poll` each second. The poll carries the media (direct file, HLS when the container isn't MP4/WebM, WebVTT subtitles, start) and a short command queue (last 8, by seq), so a seek followed by a pause both arrive.
  - `api/casting_browser.go`: `POST /cast/browser` → `{url, deviceId}`. "TV's browser" (`type browser`) is listed in `/casting` while armed and driven through the same `/casting/:id/player` commands; status uses DLNA's state names.
  - `internal/cast/lg.go`: SSAP client (wss 3001 → ws 3000, self-signed TLS accepted). It registers with a PROMPT pairing, keeps the key in `<AppPath>/lg-keys.json`, then calls `ssap://system.launcher/open`. Every DLNA device whose name/model says LG/webOS, and any manual probe with port 3000/3001 open, is listed again as "<name> · via its browser" (`type lg`). A load there arms the page, opens it on the TV, then plays on the browser target.
  - UI: "Open in the TV's browser" in the cast sheet arms the page, shows the address in large type and casts to it.
- **Measured (headless Edge, muted, Sintel):**
  - The page was PLAYING at the resume point (1:31) 3 s after it opened.
  - Subtitles showed (26 cues).
  - Seek → pause → play from the API each landed (600 s, paused, playing).
  - The status read back correctly.
- **Bugs found and fixed while testing:**
  - A single "last command" lost a seek sent just before a pause: replaced by the queue.
  - Edge answers "maybe" to HLS, fails, and falls back to the file. The start position was lost on that fallback; it's now applied on whichever source loads.
- **Unverified:**
  - Real TV browsers (Tizen/webOS native HLS is expected; that's why HLS is offered first).
  - SSAP against a real LG (tested against a fake TV). The LG emulator was skipped (VirtualBox + an LG developer account; not worth it overnight).
- **Deviation:** the page lives at the gateway root `/` rather than `/cast/<token>/tv`, so the address is short enough to type on a TV remote; the token stays in the poll URL.
