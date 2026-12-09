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

## Checked on the Galaxy S25 (Android 17, One UI), 2026-12-09
- **Setup:** USB adb, home Wi-Fi 5 GHz, battery setting "Optimized" (default). A kept download of a 21.8 GB 4K HDR file from a healthy public swarm, from 0, once per build. Bytes completed read once at each end of a step, so polling didn't keep the app awake.
- **Killing the process:** `am kill` refuses a process with a running service or job, so it was killed with `am crash`. Swiping from recents used `cmd activity stack remove <task>`.

| Step | Before (d8a4c5ef6, `dataSync` service) | After (54f194c07, user-initiated job) |
|---|---|---|
| App in front | 18.4 MB/s (start of the download) | 32.4 MB/s |
| Home pressed | 28.8 MB/s | 41.3 MB/s |
| Screen locked | 28.8 MB/s | 23.6 MB/s |
| Doze | 29.1 MB/s (forced deep Doze) | 22.8 MB/s (light Doze only, see below) |
| Swiped from recents | 28.2 MB/s, process kept by the service | 20-33 MB/s, process kept by the job |
| Process killed | **stopped**: nothing restarted it | **new process within 2 s**, download resumed |
| Notification | hidden (permission never asked) | shown, with progress, Pause, Cancel |

- **The speeds:** they follow the swarm; only the process-kill row differs between the builds.
- **Deep Doze:** it couldn't be forced on the second run, because Android won't enter it with an alarm due within the hour (a calendar reminder). The emulator covers the job through deep Doze; on the S25 the job ran through light Doze.
- **File complete:** the progress notification became "Downloaded", the job finished itself and Android froze the app.
- **Swiping the notification:** One UI lets the user swipe it away (Android 14+ allows it for jobs' notifications). It is posted again within a few seconds. There's no way to prevent the swipe for downloads: Android 14 made every ongoing notification dismissible except CallStyle, media, device-management and the Search Selector's (developer.android.com, Android 14 behavior changes); Android 16's Live Updates are dismissible too.
- **Wi-Fi only:** the home Wi-Fi was marked metered (`cmd netpolicy set metered-network`, instead of using mobile data). The job stopped, the notification read "0% · Waiting for Wi-Fi", and Android froze the app within a minute. Marked unmetered again, the job was back within 5 s ("Looking for peers").
- **Pause from the notification:** the file paused and stayed kept; its notification went away and the job ended. Resuming from outside the app (the API, with the app in the background) doesn't start the job again until the app is opened, because Android only accepts a user-initiated job from a visible app. Resuming is done in the app, so that's fine.
- **Cancel from the notification,** after the process had been killed and restarted by the job: record and `.part` file gone, job ended.
- **Samsung's app sleeping:** with the app's battery setting "Restricted" (what Samsung's deep sleeping applies), the job stopped about a minute after leaving the app (`BACKGROUND_NOT_RESTRICTED` unsatisfied). With the restriction lifted it restarted by itself. Samsung only puts apps to sleep after days unused, so a download started from the app isn't affected; an app set to "Restricted" by hand downloads only while open.
- **Offline 4K:** airplane mode, the downloaded file played from Downloads (4K HDR, muted).
- **Bug found and fixed:** the Downloads screen still said "Downloads continue only while the app is open". Android now sets the bridge's `backgroundDownloads` capability.
- **Found, then fixed (2026-12-09):**
  - Adding a kept download that doesn't fit the free space was refused with 507, but left the torrent loaded with an unkept 16 MB partial that showed in Downloads. Now `AddDownload` drops a torrent it loaded only for the refused file (`dropRefused`, nothing else recorded on it); on the S25 a 90 GB add leaves no record and no folder.
  - On a narrow phone the Downloads rows cut the size ("21.8 G") and the name. The phone layout (≤ 640 px) is now touch-first: the page scrolls as one; a row is its name (titles wrap) over its state, with the size level with the bar (under the name when complete); round Watch / Pause / Resume buttons; no checkboxes or delete buttons until a long press starts selecting, then taps toggle and the sticky bar deletes; show and season sizes join their "N files" line.
