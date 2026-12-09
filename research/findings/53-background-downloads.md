# 53. Downloads with the app out of sight on Android

2026-12-09. Android roadmap step 5, Part 4 (A3).
- **The need:** on the trip, episodes or a season are downloaded on the phone (or a 4K file is played, which makes it kept and downloads it whole). Then the app is left or the phone locked. The downloads must keep going, show their progress, and survive Android's background limits.
- **What existed:** casting's `KeepAlive` ran a foreground service of types `dataSync|mediaPlayback` while the engine's state said `keepAlive: downloads` or `cast`. Its notification was static.

## What was wrong
Read from the code and Android's rules (targetSdk 36):
- **The 6-hour limit:** a `dataSync` foreground service gets 6 hours per 24 h on Android 15+. After that, Android calls `onTimeout`, which the service didn't handle, so the app would have been stopped with an error mid-season.
- **Notifications hidden:** `POST_NOTIFICATIONS` was never asked for, so on Android 13+ the notification didn't show.
- **No progress:** the notification showed none.
- **No restart:** if Android killed the process, nothing restarted the engine until the app was opened again.
- **No network rule:** nothing kept downloads off mobile data in the background.

## Change (`apps/android`)
- **Downloads use a user-initiated data transfer job** (`DownloadJob`, Android 14+). That is Android's API for a download the user asked for:
  - no daily limit, and it runs through Doze;
  - it requires an unmetered network, so with the app out of sight downloads wait for Wi-Fi;
  - Android starts it again, in a new process if needed. The job then starts the engine (`EngineHost`, shared with the screen) and the engine resumes the kept files.
- **Older Android:** before 14 the `dataSync` service remains (no 6-hour limit there), started only on an unmetered network. Casting keeps its `mediaPlayback` service and its own notification.
- **Notifications** (`DownloadNotifications`, from each 3 s poll of `/state`):
  - one per kept file being fetched: title (show S01E02 · episode, or the file name), "45% · 18.0 MB/s · 2 min left", a progress bar, **Pause** and **Cancel**;
  - with several files they are grouped under a summary, which is the job's notification;
  - Pause stops the download and keeps the file, and its notification goes away; Cancel removes the download and its file (`DownloadActions`, which starts the engine first if needed);
  - a swiped-away notification is posted again;
  - a completed file leaves a "Downloaded" notice;
  - the permission is asked once, the first time the engine has work while the app is in front.
- **Owner's decisions:** every kept file downloads in the background, played files included; in the background only on Wi-Fi.

## Checked on the emulator (Android 16, API 36.1)
- **Seeder:** the emulator finds no peers in real swarms (roadmap item 17). `research/lab/android/seed.py` seeds generated files from the PC through qBittorrent, rate-limited, behind a local tracker that points the emulator at 10.0.2.2.
- **Free space:** the engine keeps 10 GB free before starting a kept download, and the emulator has 0.5 GB. The files were played instead, which makes them kept without that check.

| Check | Result |
|---|---|
| Permission prompt | Shown once, when the first file became kept with the app in front |
| Notifications | Group summary "Downloading 2 files · 2% · 0.3 MB/s"; per file "episode-01.mkv · 72% · 0.3 MB/s · 3 min left" with Pause and Cancel |
| Swipe the group away | Back within one poll |
| Pause | File paused and kept, its notification gone; the other file's notification took the summary's place |
| File completes | "Downloaded" notice; with nothing left the job finished itself (`app called jobFinished`) and Android froze the app |
| Screen off and forced Doze, 12 min | The job kept running past its first 10-minute timeout, which Android extended (this run carried no bytes, because the seeder had lost the emulator; see below) |
| Process killed (`kill -9`) | Android restarted the job in a new process at once; the engine came back and the download resumed at the seeder's rate |
| Wi-Fi off (mobile data) | Job stopped (`constraints`), notification "4% · Waiting for Wi-Fi", app frozen |
| Wi-Fi back | Job back after 7 s; the download resumed about 40 s later, without opening the app |
| Cancel | Record gone, `.part` file deleted, job finished, notification gone |

- **The Doze run:** the file being fetched had lost its only peer when its torrent unloaded and reloaded. The download kept going in Doze after the process-kill test, but a measured Doze run with bytes flowing is left to the S25.

## Still to check on the S25 (Samsung's own background limits)
- Bytes over ~10 min in each case: app in front, Home pressed, screen locked, forced Doze, swiped away from recents, process killed.
- Whether Samsung's app sleeping or battery settings stop the job.
- Whether the job's notification can be swiped away there.
