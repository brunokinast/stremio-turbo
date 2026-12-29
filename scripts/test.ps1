<#
  Every folder's checks, or some areas': ui, go (= engine, torrent, utp, the
  three Go modules, which CI runs in parallel), windows, linux or android. Run through mise
  (`mise run test`, `mise run test:go`), which puts the pinned toolchains on
  PATH; CI runs the same script. Stops at the first failure.

  Usage: pwsh scripts/test.ps1 [ui|go|engine|torrent|utp|windows|linux|android ...]
#>
param([ValidateSet('ui', 'go', 'engine', 'torrent', 'utp', 'windows', 'linux', 'android')] [string[]]$Area = @('ui', 'go', $(if ($IsLinux) { 'linux' } else { 'windows' }), 'android'))
if ('go' -in $Area) { $Area = @($Area | Where-Object { $_ -ne 'go' }) + 'engine', 'torrent', 'utp' }

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path -Parent $PSScriptRoot

function In($dir, [scriptblock]$body) {
    Push-Location (Join-Path $root $dir)
    try { & $body } finally { Pop-Location }
}

# Puts a folder first in a path variable (PATH, LIB, LD_LIBRARY_PATH).
function Add-PathEntry($name, $dir) {
    $old = [Environment]::GetEnvironmentVariable($name)
    [Environment]::SetEnvironmentVariable($name, $(if ($old) { "$dir$([IO.Path]::PathSeparator)$old" } else { $dir }))
}

# Lines of code (not comments) in apps/<dir> that match a pattern.
function Find-AppCode($dir, $pattern) {
    $PSNativeCommandUseErrorActionPreference = $false # nothing found is exit code 1
    $lines = git -C $root grep -nIE --untracked $pattern -- "apps/$dir" ':!*.md'
    if ($LASTEXITCODE -gt 1) { throw 'git grep failed' }
    $lines | Where-Object { $_ -notmatch '^[^:]+:\d+:\s*(//|\*|;|#(?!\[))' }
}

# An app's folder is only its own: what two apps use is in apps/shared (or apps/contract).
function Assert-AppFolders {
    $apps = 'windows', 'linux', 'android'
    $bad = foreach ($dir in $apps + 'shared') {
        $others = $apps -ne $dir -join '|'
        Find-AppCode $dir "(\.\.|apps)[/\\]+($others)([^a-z0-9_-]|`$)"
    }
    if ($bad) { throw "another app's folder is used here (code for both goes to apps/shared):`n$($bad -join "`n")" }
}

# apps/shared's rule (its README): used by at least two apps, and no OS cfg, OS API or window toolkit.
function Assert-Shared {
    $bad = @(
        Find-AppCode shared '(^|[^a-z_])(cfg.*(windows|unix|target_)|os::(unix|linux|windows|fd)|extern +[^a-z ])'
        Find-AppCode shared '^(\[target\.|(winapi|windows|native-windows|webview2|libc|nix|rustix|gtk|gdk|glib|gio|webkit|wayland|x11|winit)[a-z0-9_-]* *=)'
        # What each app takes from the library: every turbo_shared:: path, up to its semicolon.
        $taken = foreach ($app in 'windows', 'linux') {
            $code = Get-ChildItem (Join-Path $root "apps/$app/src") -Recurse -Filter *.rs | Get-Content -Raw
            [regex]::Matches($code -join "`n", 'turbo_shared::[^;]*').Value -join "`n"
        }
        Get-ChildItem (Join-Path $root 'apps/shared/src') -Recurse -Filter *.rs |
            Where-Object { $_.Name -notmatch '^(lib|mod|.*_tests)\.rs$' -and @($taken -match "\b$($_.BaseName)\b").Count -lt 2 } |
            ForEach-Object { "$($_.Name): not used by two apps" }
    )
    if ($bad) { throw "apps/shared breaks its rule (apps/shared/README.md):`n$($bad -join "`n")" }
}

# gofmt -s must list nothing (deps/torrent is skipped: upstream leaves some files unformatted).
function Assert-Gofmt($dir) {
    $bad = In $dir { gofmt -s -l . }
    if ($bad) { throw "gofmt -s: $dir has unformatted files:`n$($bad -join "`n")" }
}

# TypeScript: none of our folders may have a type error; upstream's (stremio-web's own, which
# its build doesn't type-check) may not grow. Lower the ceiling when they go down.
$UpstreamTypeErrors = 36
$OurFolders = '^src/(smartPlay|engine|player|phonePlayer|routes/Downloads)/'
function Assert-Types {
    $PSNativeCommandUseErrorActionPreference = $false
    $errors = @(pnpm exec tsc --noEmit -p . | Where-Object { $_ -match 'error TS' })
    $PSNativeCommandUseErrorActionPreference = $true
    $ours = @($errors | Where-Object { $_.Replace('\', '/') -match $OurFolders })
    if ($ours) { throw "type errors in our folders:`n$($ours -join "`n")" }
    if ($errors.Count -gt $UpstreamTypeErrors) { throw "type errors grew to $($errors.Count) (ceiling $UpstreamTypeErrors):`n$($errors -join "`n")" }
    Write-Host "tsc: $($errors.Count) upstream type errors (ceiling $UpstreamTypeErrors), none in our folders"
}

if ('ui' -in $Area) {
    In ui {
        pnpm install --frozen-lockfile
        pnpm run lint
        Assert-Types
        pnpm test
        pnpm run build
    }
}

$env:GOWORK = 'off'
if ('engine' -in $Area) {
    Assert-Gofmt engine
    In engine {
        # cmd/librivulet-engine is a cgo library (built by Rivulet's own release tooling, not
        # here); the symlink test needs the privilege to create symlinks, which only an elevated
        # or developer-mode Windows has.
        $packages = @(go list ./... | Where-Object { $_ -notmatch '/cmd/librivulet-engine$' })
        $admin = $IsWindows -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
        $skip = if ($admin -or -not $IsWindows) { @() } else { @('-skip', 'TestArchiveResolveLocalPath_SymlinkEscape') }
        go vet @packages
        go test -p 1 @skip @packages
    }
}
if ('utp' -in $Area) {
    Assert-Gofmt deps/go-utp
    In deps/go-utp {
        go vet ./...
        go test ./...
    }
}
if ('torrent' -in $Area) {
    In deps/torrent { go test . }
}

if ($Area | Where-Object { $_ -in 'windows', 'linux', 'android' }) {
    Assert-AppFolders
    Assert-Shared
}
if ('windows' -in $Area) {
    Import-Module (Join-Path $PSScriptRoot 'Upstreams.psm1') -Force
    Get-MediaBinaries | Out-Null # the Windows app's build.rs needs libmpv's zip
    # The shared code's tests link libmpv too, and have no build script to say where it is: the
    # library for the linker (LIB), and the DLL the app's build.rs extracts to run (PATH).
    Add-PathEntry LIB (Join-Path $root 'apps/windows/mpv-x64')
    Add-PathEntry PATH (Join-Path $root 'apps/windows')
    In apps { cargo test --release --target x86_64-pc-windows-msvc -p stremio-turbo -p turbo-shared }
}

if ('linux' -in $Area) {
    # libmpv first: the app links to it, and its tests ask it for the options the app sets.
    $mpv = Join-Path $root 'out/linux/libmpv'
    bash (Join-Path $PSScriptRoot 'libmpv-linux.sh') $mpv (Join-Path $root 'out/linux/work')
    $env:LIBMPV_DIR = $mpv # for the app's build.rs
    # The shared code's tests link libmpv too, and have no build script to say where it is.
    Add-PathEntry LIBRARY_PATH $mpv
    Add-PathEntry LD_LIBRARY_PATH $mpv
    In apps { cargo test -p stremio-turbo-linux -p turbo-shared }
}

if ('android' -in $Area) {
    Import-Module (Join-Path $PSScriptRoot 'Upstreams.psm1') -Force
    Get-AndroidMediaBinaries # libmpv as scripts/binaries.json pins it, not an earlier build's
    # Unit tests and a debug APK (the Android SDK comes from ANDROID_HOME).
    $gradlew = if ($IsWindows) { './gradlew.bat' } else { './gradlew' }
    In apps/android { & $gradlew --console=plain test assembleDebug }
}
