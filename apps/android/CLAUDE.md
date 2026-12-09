# apps/android/: the Android app

Stremio Turbo for Android, ours (no upstream). A thin host like `apps/windows`: it starts the shared engine (`engine/`, as `librivulet-engine.so`), shows the shared UI (`ui/`) in a WebView and plays video behind it, answering the bridge in `apps/contract/` (read `apps/contract/bridge.md`). The root `CLAUDE.md` holds the principles, workflow and testing rules; these are the Android-specific ones.

- **No product logic here.** Behaviour belongs in `ui/` or `engine/`; a platform difference is a capability flag in the bridge's INIT.
- Kotlin, Gradle wrapper, Android Gradle Plugin with built-in Kotlin; `minSdk 29`, ABIs `arm64-v8a` (phones) and `x86_64` (emulator). Java comes from `mise.toml`, the SDK from `ANDROID_HOME` (a gitignored `mise.local.toml` on a PC).
- Checks before committing: `mise run test:android` (unit tests, debug APK) and, once the bridge exists, `mise run test:contract android` on the emulator or a phone.
- Build: `mise run build:android` (the UI, the engine `.so`, then the debug APK with the UI inside; `-SkipWeb` / `-SkipEngine` reuse what's built). Without `ui/build` (CI's `test:android`) the APK has no UI and the app says so.
- Layout: `MainActivity` (layers: video `SurfaceView`, `SubtitleView`, transparent WebView, splash), `Bridge` (the `chrome.webview` shim), `Player` (mpv on its own thread, the Windows mapping), `OutputPolicy` (embed or software, before the first frame), `WebAssets` (unpacks the UI to `filesDir/web` for the engine), `EngineHost` (starts the engine once per process, for the screen, a job or a notification button), `KeepAlive` (follows the engine's `keepAlive`: the cast service, the download job `DownloadJob`, the notifications `DownloadNotifications`).
- Debug builds enable WebView devtools: `adb forward tcp:9333 localabstract:webview_devtools_remote_$(adb shell pidof br.com.kinast.stremioturbo)`, then CDP on `http://127.0.0.1:9333/json`.
- Install on a phone over USB: `adb install -r app/build/outputs/apk/debug/app-debug.apk` (Brazil blocks unverified installs from other sources).
