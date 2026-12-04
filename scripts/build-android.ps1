<#
  The full Android app: the UI (ui/build, as scripts/build.ps1 builds it for Windows), the engine
  library (scripts/engine-android.ps1) and the debug APK, which packs both
  (apps/android/app/build/outputs/apk/debug/app-debug.apk). -SkipWeb / -SkipEngine reuse what's
  already built. Needs ANDROID_HOME (run through mise: mise run build:android).
#>
param([switch]$SkipWeb, [switch]$SkipEngine)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Resolve-Path (Join-Path $PSScriptRoot '..')

if (-not $SkipWeb) {
    Push-Location (Join-Path $root 'ui')
    try {
        pnpm install --frozen-lockfile
        # Served by the engine from the app's files: no offline cache (see scripts/build.ps1).
        $env:SERVICE_WORKER_DISABLED = 'true'
        pnpm run build
    } finally { Pop-Location; Remove-Item env:SERVICE_WORKER_DISABLED -ErrorAction SilentlyContinue }
}
if (-not $SkipEngine) { & (Join-Path $PSScriptRoot 'engine-android.ps1') }

Push-Location (Join-Path $root 'apps/android')
try {
    if ($IsWindows) { ./gradlew.bat assembleDebug } else { ./gradlew assembleDebug }
} finally { Pop-Location }
$apk = Join-Path $root 'apps/android/app/build/outputs/apk/debug/app-debug.apk'
'{0} ({1:N1} MB)' -f $apk, ((Get-Item $apk).Length / 1MB)
