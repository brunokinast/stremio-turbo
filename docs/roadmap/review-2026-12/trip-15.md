# Trip 15: checking the review on the phone and the TV

APK: https://github.com/brunokinast/stremio-turbo/releases/download/android-trip-15/stremio-turbo-trip-15.apk. It supersedes trip-14, so run trip-14's checks on it too:
- a source that trickles shows stuck after 10 min;
- with the hotspot on, the cast sheet asks no "turn off hotspot".

**The engine now needs the app's key** on every route except media reads. From another machine, /state, /settings and the rest answer 401 without it. Keep the key in a variable, and never print or log it:

    K=$(adb shell run-as br.com.kinast.stremioturbo cat no_backup/api-key)
    curl -H "X-Turbo-Key: $K" http://127.0.0.1:<forwarded port>/state

Keep the TV muted throughout, and report each item.

1. **The key:**
   - without it, `GET /settings` → 401;
   - with the header → 200;
   - the app works normally (home, details, Downloads).
2. **A cast (the TV's own player):** the controller works (pause, ±seek, volume).
   1. Leave the player: the mini bar shows, pages leave room for it, and tapping it opens the player.
   2. With the player parked, press Stop on the TV's remote mid-video. Expected: a toast "Stopped on <TV>", the mini bar goes, and the app doesn't navigate by itself.
   3. Cast again, and press Stop on the TV's remote with the player shown. Expected: "Stopped on the TV. Back on this phone.", paused near where the TV was, with no jump to the next episode or close.
   4. Optional: near an episode's end, park the player and let the TV finish. With binge watching on, the next episode plays on the TV and the mini bar follows it, with no navigation.
3. **Smart View:** mirror, play, leave the player, then tap the mini bar's "Play on this phone". Expected: the player opens and plays on the phone.
4. **The LAN token (optional):** during a cast, take the TV's URL from /cast/report and change its infohash: 404.
5. **Downloads:** deleting a playing file shows a toast that it stays, and the others delete.
6. **A restart while choosing:** start a download, force-stop the app while it says "choosing", and reopen it. Expected: failed, "the app restarted while it chose a source: try again".
7. **A gamepad (if handy):** with a cast parked, it drives the visible page.

**Cleanup:** TV stopped, volume 30 and unmuted; delete the test downloads.
