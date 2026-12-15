<#
  The full Android app: the UI, the engine library, ffmpeg (scripts/binaries.json) and the debug
  APK, which packs them
  (apps/android/app/build/outputs/apk/debug/app-debug.apk), through scripts/Build.psm1 as the
  Windows build and CI use it. -Version x.y.z stamps that version (else Cargo.toml's dev one);
  -Test runs the unit tests too; -SkipWeb / -SkipEngine reuse what's already built; -Abi arm64-v8a
  builds and packs only the phone's ABI (a faster engine build, a smaller APK to install). Needs
  ANDROID_HOME (run through mise: mise run build:android). -Release builds the unsigned release
  APK instead (the Release workflow signs it).
#>
param([string]$Version, [switch]$Test, [switch]$SkipWeb, [switch]$SkipEngine, [switch]$Release,
    [ValidateSet('arm64-v8a', 'x86_64')] [string[]]$Abi = @('arm64-v8a', 'x86_64'))
$ErrorActionPreference = 'Stop'
Import-Module (Join-Path $PSScriptRoot 'Build.psm1') -Force
$build = Get-BuildVersion $Version
"Stremio Turbo for Android $($build.Version) ($($build.Commit))"
if (-not $SkipWeb) { Build-Ui }
if (-not $SkipEngine) { Build-Engine -Target android -Build $build -Abi $Abi }
Import-Module (Join-Path $PSScriptRoot 'Upstreams.psm1') -Force
Get-AndroidMediaBinaries # ffmpeg and ffprobe, pinned in scripts/binaries.json
$apk = Build-AndroidApk -Build $build -Test:$Test -Abi $Abi -Release:$Release
'{0} ({1:N1} MB)' -f $apk, ((Get-Item $apk).Length / 1MB)
