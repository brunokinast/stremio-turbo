<#
  The build steps the apps share, used by scripts/build.ps1 (Windows), scripts/build-android.ps1,
  scripts/build-linux.ps1 and CI: the version, the UI, the engine for each target and the desktop apps.
#>
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Resolve-Path (Join-Path $PSScriptRoot '..')

# The version a build carries: -Version x.y.z for a release, else apps/Cargo.toml's dev version
# (which any release reads as newer). With the commit and the build time.
function Get-BuildVersion([string]$Version) {
    if ($Version -and $Version -notmatch '^\d+\.\d+\.\d+$') { throw "version must be x.y.z: $Version" }
    $cargoToml = Join-Path $root 'apps/Cargo.toml'
    $v = if ($Version) { $Version } else {
        (Select-String -Path $cargoToml -Pattern '^version = "(.+)"' | Select-Object -First 1).Matches[0].Groups[1].Value
    }
    [pscustomobject]@{
        Version = $v
        Commit  = (git -C $root rev-parse --short HEAD).Trim()
        Date    = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    }
}

# ui/build: served by the engine from the app's own files, so no offline cache (a service worker
# would keep serving an earlier version's files after an update).
function Build-Ui {
    Push-Location (Join-Path $root 'ui')
    try {
        pnpm install --frozen-lockfile
        $env:SERVICE_WORKER_DISABLED = 'true'
        pnpm run build
    } finally {
        Pop-Location
        Remove-Item env:SERVICE_WORKER_DISABLED -ErrorAction SilentlyContinue
    }
}

# The engine. windows, linux: rivulet-engine(.exe) at -Out (pure Go). android: librivulet-engine.so (c-shared)
# for arm64-v8a (phones) and x86_64 (emulator) into apps/android/engine/src/main/jniLibs/<abi>/, with
# the flags of engine/Makefile's lib-android: cgo with the NDK clang (bionic's resolver; a pure-Go
# build has no DNS on Android) and -checklinkname=0 (github.com/wlynxg/anet). Android needs
# ANDROID_HOME and the NDK apps/android pins (ndkVersion, the one place it's named). -Abi limits the
# Android build to some ABIs (arm64-v8a for a phone). Android builds with -tags nosqlite: torrent
# piece completion uses bbolt, as on Windows (pure Go), instead of SQLite's C code, which c-shared
# mode recompiles on every build (25 s of a 30 s engine build per ABI).
function Build-Engine {
    param(
        [Parameter(Mandatory)] [ValidateSet('windows', 'linux', 'android')] [string]$Target,
        [Parameter(Mandatory)] $Build,
        [string]$Out,
        [ValidateSet('arm64-v8a', 'x86_64')] [string[]]$Abi = @('arm64-v8a', 'x86_64')
    )
    $stamp = "-X main.buildVersion=turbo-$($Build.Version) -X main.buildCommit=$($Build.Commit) -X main.buildDate=$($Build.Date)"
    $vars = 'CGO_ENABLED', 'GOOS', 'GOARCH', 'CC', 'CXX'
    Push-Location (Join-Path $root 'engine')
    try {
        if ($Target -ne 'android') {
            $env:CGO_ENABLED = '0'; $env:GOOS = $Target
            go build -trimpath -ldflags "-s -w $stamp" -o $Out ./cmd/rivulet-engine
            return
        }
        if (-not $env:ANDROID_HOME) { throw 'ANDROID_HOME is not set (run through mise, or set it to the Android SDK)' }
        $ndk = Get-NdkVersion
        $hostTag = if ($IsWindows) { 'windows-x86_64' } elseif ($IsMacOS) { 'darwin-x86_64' } else { 'linux-x86_64' }
        $bin = Join-Path $env:ANDROID_HOME "ndk/$ndk/toolchains/llvm/prebuilt/$hostTag/bin"
        if (-not (Test-Path $bin)) { throw "NDK $ndk is missing: $bin" }
        $ext = if ($IsWindows) { '.cmd' } else { '' }
        $api = 29 # minSdk
        foreach ($t in @(
                @{ abi = 'arm64-v8a'; goarch = 'arm64'; cc = "aarch64-linux-android$api-clang" },
                @{ abi = 'x86_64'; goarch = 'amd64'; cc = "x86_64-linux-android$api-clang" }) | Where-Object { $_.abi -in $Abi }) {
            $so = Join-Path $root "apps/android/engine/src/main/jniLibs/$($t.abi)/librivulet-engine.so"
            $env:CGO_ENABLED = '1'; $env:GOOS = 'android'; $env:GOARCH = $t.goarch
            $env:CC = Join-Path $bin "$($t.cc)$ext"; $env:CXX = Join-Path $bin "$($t.cc)++$ext"
            go build -tags nosqlite -trimpath -buildmode=c-shared `
                -ldflags "-s -w -checklinkname=0 -linkmode=external -extldflags `"-lm -static-libstdc++`"" `
                -o $so ./cmd/librivulet-engine
            Remove-Item ([IO.Path]::ChangeExtension($so, '.h')) -ErrorAction SilentlyContinue
            '{0,-10} {1:N1} MB' -f $t.abi, ((Get-Item $so).Length / 1MB)
        }
    } finally {
        Pop-Location
        $vars | ForEach-Object { Remove-Item "env:$_" -ErrorAction SilentlyContinue }
    }
}

# A desktop app: a package of the workspace in apps/, built into apps/target. The version is compiled
# in (CARGO_PKG_VERSION, and the Windows exe's version resource, which the installer reads): stamped
# into the workspace for this build only, then put back.
function Build-DesktopApp {
    param([Parameter(Mandatory)] [string]$Package, [Parameter(Mandatory)] $Build, [Parameter(Mandatory)] [string[]]$CargoArgs)
    $files = 'Cargo.toml', 'Cargo.lock' | ForEach-Object { Join-Path $root "apps/$_" }
    $saved = $files | ForEach-Object { [IO.File]::ReadAllText($_) }
    Push-Location (Join-Path $root 'apps')
    try {
        $stamped = [regex]::new('(?m)^version = "[^"]+"').Replace($saved[0], "version = `"$($Build.Version)`"", 1)
        [IO.File]::WriteAllText($files[0], $stamped)
        cargo build -p $Package @CargoArgs
    } finally {
        Pop-Location
        0..1 | ForEach-Object { [IO.File]::WriteAllText($files[$_], $saved[$_]) }
    }
}

# The NDK version apps/android pins.
function Get-NdkVersion {
    $gradle = Get-Content (Join-Path $root 'apps/android/app/build.gradle.kts') -Raw
    [regex]::Match($gradle, 'ndkVersion\s*=\s*"([^"]+)"').Groups[1].Value
}

# The Android app: the debug APK with the UI and engine built before (Gradle packs ui/build and the
# jniLibs), stamped with the build's version; -Abi packs only those ABIs. Returns the APK's path.
function Build-AndroidApk {
    # -Release: the unsigned release APK (the Release workflow signs it); else the debug APK.
    param([Parameter(Mandatory)] $Build, [switch]$Test, [string[]]$Abi, [switch]$Release)
    Push-Location (Join-Path $root 'apps/android')
    try {
        $gradlew = if ($IsWindows) { './gradlew.bat' } else { './gradlew' }
        $tasks = @(if ($Test) { 'test' }) + $(if ($Release) { 'assembleRelease' } else { 'assembleDebug' })
        $props = @("-PturboVersion=$($Build.Version)") + @(if ($Abi) { "-PturboAbis=$($Abi -join ',')" })
        & $gradlew --console=plain @tasks @props | Out-Host
    } finally { Pop-Location }
    if ($Release) { Join-Path $root 'apps/android/app/build/outputs/apk/release/app-release-unsigned.apk' }
    else { Join-Path $root 'apps/android/app/build/outputs/apk/debug/app-debug.apk' }
}

Export-ModuleMember -Function Get-BuildVersion, Build-Ui, Build-Engine, Build-DesktopApp, Get-NdkVersion, Build-AndroidApk
