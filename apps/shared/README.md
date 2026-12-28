# turbo-shared

The code the Windows and Linux apps both use: the bridge's messages, the contract's defaults, the engine's process and key, mpv's messages, opened links and files, Discord. Most of it comes from Stremio's Windows shell.

## The rule
A file belongs here when **at least two apps use it** and it has **no OS in it**: no OS `cfg`, no OS API called directly, no window toolkit.

- Each app keeps what its system decides: launching the engine and other players, the data folders' permissions, the display and HDR, mpv's event loop, the window.
- An app never reads another app's folder. What two of them need moves here, or to `apps/contract/` when Android and the UI need it too.
- What differs between the apps is an argument: each passes its version and capabilities to `RPCResponse::get_handshake`.
- `constants.rs` stays in one piece, though only Windows uses a few of its values: Stremio's updates merge into it.

`mise run test:windows` and `test:linux` check the rule (`scripts/test.ps1`) and run the tests here with the app's own. The tests link libmpv, and that script tells them where it is.

## Stremio's updates
`mise run sync` brings them here too: `$ShellMap` in `scripts/Upstreams.psm1` says where each of Stremio's files is now. Moving another one here means adding it there in the same commit. The files keep Stremio's line endings (some are CRLF).

## Licence
GPL-3.0, as Stremio's shell: [LICENSE.md](LICENSE.md).
