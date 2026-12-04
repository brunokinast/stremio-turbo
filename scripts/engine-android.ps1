<#
  Builds the engine as an Android library (librivulet-engine.so, c-shared) for the Android app:
  arm64-v8a (phones) and x86_64 (emulator), into apps/android/engine/src/main/jniLibs/<abi>/.
  The same flags as engine/Makefile's lib-android: cgo with the NDK clang (bionic's resolver; a
  pure-Go build has no DNS on Android) and -checklinkname=0 (github.com/wlynxg/anet).
  Needs ANDROID_HOME (mise.local.toml on a PC) and the NDK version apps/android pins.
#>
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Resolve-Path (Join-Path $PSScriptRoot '..')
if (-not $env:ANDROID_HOME) { throw 'ANDROID_HOME is not set (run through mise: mise run build:engine-android)' }
$gradle = Get-Content (Join-Path $root 'apps/android/app/build.gradle.kts') -Raw
$ndk = [regex]::Match($gradle, 'ndkVersion\s*=\s*"([^"]+)"').Groups[1].Value
$hostTag = if ($IsWindows) { 'windows-x86_64' } elseif ($IsMacOS) { 'darwin-x86_64' } else { 'linux-x86_64' }
$bin = Join-Path $env:ANDROID_HOME "ndk/$ndk/toolchains/llvm/prebuilt/$hostTag/bin"
if (-not (Test-Path $bin)) { throw "NDK $ndk is missing: $bin" }
$ext = if ($IsWindows) { '.cmd' } else { '' }
$api = 29 # minSdk
$targets = @(
    @{ abi = 'arm64-v8a'; goarch = 'arm64'; cc = "aarch64-linux-android$api-clang" },
    @{ abi = 'x86_64'; goarch = 'amd64'; cc = "x86_64-linux-android$api-clang" }
)
Push-Location (Join-Path $root 'engine')
try {
    foreach ($t in $targets) {
        $out = Join-Path $root "apps/android/engine/src/main/jniLibs/$($t.abi)/librivulet-engine.so"
        $env:CGO_ENABLED = '1'; $env:GOOS = 'android'; $env:GOARCH = $t.goarch
        $env:CC = Join-Path $bin "$($t.cc)$ext"; $env:CXX = Join-Path $bin "$($t.cc)++$ext"
        go build -trimpath -buildmode=c-shared `
            -ldflags '-s -w -checklinkname=0 -linkmode=external -extldflags "-lm -static-libstdc++"' `
            -o $out ./cmd/librivulet-engine
        Remove-Item ([IO.Path]::ChangeExtension($out, '.h')) -ErrorAction SilentlyContinue
        '{0,-10} {1:N1} MB' -f $t.abi, ((Get-Item $out).Length / 1MB)
    }
} finally {
    Pop-Location
    'CGO_ENABLED', 'GOOS', 'GOARCH', 'CC', 'CXX' | ForEach-Object { Remove-Item "env:$_" -ErrorAction SilentlyContinue }
}
