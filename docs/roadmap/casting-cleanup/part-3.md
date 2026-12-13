# Part 3: UI: one cast module

`ui/src/cast/` presents the engine's `cast` state, and core is no longer used for casting.

1. **State and commands:**
   - `useCast()` reads `state.cast`;
   - `castCommand()` sends to `POST /casting/{id}/player` (core's route), and the error codes map to text in one table;
   - `searchTVs()` runs on sheet open and every 5 s while it's open.
2. **`CastSheet`:**
   - "This phone" first, then the TVs (`cast.devices`); tapping a TV opens it;
   - an opened TV shows its best way with a round play button, then the other ways: its other methods, the TV's browser (LG: opened for you), its media app, and mirroring;
   - "Can't find your TV?" opens by itself after 8 s with no TV.
3. **`CastController`:** over the player while this video's session is live.
   - It sends play/pause, ±10 s, seek and subtitles to the TV, and Stop.
   - The local player stays paused, and core's progress follows `session.position`.
   - An ended, failed or taken session gives the video back to the phone at the TV's position, with the reason.
4. **`CastKeeper` and `CastMiniBar`** (App level):
   - leaving the player while casting keeps core's player model loaded with the same stream;
   - progress follows the TV every 10 s;
   - the bar shows the cast on every other screen, and tapping it opens the player again;
   - Next episode while casting goes to the same TV.
5. **Delete:** `useCastDevice`, `useCastPosition`, `castPosition`, the `CastDevicesMenu` route component, `CastSheetExtras`, the `pendingCast` wait, the type filter, and core's device polling and cast events.
6. **The TV page** (`engine/internal/cast/tv.html`): restyled, avoiding CSS that Tizen 6's browser lacks (`inset`, flex `gap`).

## Done

- **`ui/src/cast/`** is the one cast module:
  - `useCast` and the commands (`useCast.ts`);
  - `CastSheet`, `CastController`, `CastMiniBar` and `CastKeeper`;
  - `usePlayerCast`, the player's side;
  - `castKeep`, the store for what the player leaves behind.
- **The player:**
  - Play and pause go to the TV while it plays; Play no longer stops a cast;
  - Next episode, and the TV ending with binge watching on, go to the same TV (`followCast`, guarded so it only fires for the next source);
  - the title goes with the load.
- **Deleted:** `useCastDevice`, `useCastPosition`, `castPosition`, `CastDevicesMenu`, `CastSheetExtras`, the `pendingCast` wait, the type filter and core's device polling from the player.
- **Engine:**
  - The session publishes `address` for the TV's browser, and the controller's Connecting screen shows it. Before, the sheet closed and the address was never seen.
  - The TV's browser waits 5 min to start (others 45 s).
  - A load that can't reach a TV searches again and retries once where the TV answers now. A TV that restarted gets a new DLNA port and was listed at the old one for up to 2 min.
- **Harness (`castrepro.mjs`) from the real UI on the PC**, all OK:
  - DLNA: bytes 2.3 s after the tap; the controller shows "Playing on …".
  - Leave: the mini bar shows, core's player model stays loaded, the session keeps playing, and a tap returns to the controller.
  - TV's browser: the page plays 2.8 s after it's opened.
  - Media app: listed and browsable.
  - One run hit a TV on a moved port: the engine found it and played there 6.3 s after the tap.
- **Bugs found on the way:**
  - the player's variable `cast` shadowed the Cast SDK's global (`cast.framework`);
  - the mini bar reopened the home route instead of the player's.
- **Screens checked at desktop and phone size:** sheet, connecting, controller and mini bar.
