<#
  Builds Stremio Turbo for Linux: the UI, the Rivulet engine, libmpv (deps/mpv) and the app, then a
  Fedora package.

  Output (out/linux/):
    stage/                              the whole app: runs from there (stage/stremio-turbo)
    stremio-turbo-<ver>-1.<dist>.rpm    the package (with -Rpm)

  -Version x.y.z stamps that version; without it the build carries the dev version, which any
  release reads as newer. -SkipWeb, -SkipEngine and -SkipMpv reuse what's already built.
  Needs the development packages apps/linux/README.md lists, and rpm-build for -Rpm.

  Usage: mise run build:linux [-Rpm] [-Version x.y.z] [-SkipWeb] [-SkipEngine] [-SkipMpv]
#>
param([string]$Version, [switch]$Rpm, [switch]$SkipWeb, [switch]$SkipEngine, [switch]$SkipMpv)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path -Parent $PSScriptRoot
$out = Join-Path $root 'out/linux'
$stage = Join-Path $out 'stage'
$mpv = Join-Path $out 'libmpv'
$engine = Join-Path $out 'rivulet-engine'

function Step($name) { Write-Host "`n== $name" -ForegroundColor Cyan }

Import-Module (Join-Path $PSScriptRoot 'Build.psm1') -Force
$build = Get-BuildVersion $Version
Write-Host "Stremio Turbo for Linux $($build.Version) ($($build.Commit))"
New-Item -ItemType Directory -Force $out | Out-Null

if (-not $SkipWeb) { Step 'Web UI'; Build-Ui }
$web = Join-Path $root 'ui/build'
if (-not (Test-Path (Join-Path $web 'index.html'))) { throw 'ui/build is missing: build the UI' }
if (-not $SkipEngine) { Step 'Engine'; Build-Engine -Target linux -Build $build -Out $engine }
if (-not $SkipMpv) { Step 'libmpv'; bash (Join-Path $PSScriptRoot 'libmpv-linux.sh') $mpv (Join-Path $out 'work') }

Step 'App'
# The version is compiled in (CARGO_PKG_VERSION): stamped into Cargo.toml for this build only.
$manifests = 'Cargo.toml', 'Cargo.lock' | ForEach-Object { Join-Path $root "apps/linux/$_" }
$saved = $manifests | ForEach-Object { [IO.File]::ReadAllText($_) }
Push-Location (Join-Path $root 'apps/linux')
try {
    if ($Version) {
        $stamped = [regex]::new('(?m)^version = "[^"]+"').Replace($saved[0], "version = `"$Version`"", 1)
        [IO.File]::WriteAllText($manifests[0], $stamped)
    }
    $env:LIBMPV_DIR = $mpv
    cargo build --release
} finally {
    Pop-Location
    Remove-Item env:LIBMPV_DIR -ErrorAction SilentlyContinue
    0..1 | ForEach-Object { [IO.File]::WriteAllText($manifests[$_], $saved[$_]) }
}

Step 'Stage'
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
$licenses = New-Item -ItemType Directory -Force (Join-Path $stage 'licenses')
Copy-Item (Join-Path $root 'apps/linux/target/release/stremio-turbo'), $engine, (Join-Path $mpv 'libmpv.so.2') $stage
Copy-Item -Recurse $web (Join-Path $stage 'web')
Copy-Item (Join-Path $root 'LICENSE') (Join-Path $licenses 'LICENSE')
Copy-Item (Join-Path $root 'ui/LICENSE.md') (Join-Path $licenses 'stremio-web.LICENSE.md')
Copy-Item (Join-Path $root 'engine/LICENSE') (Join-Path $licenses 'rivulet-engine.LICENSE')
Copy-Item (Join-Path $root 'deps/torrent/LICENSE') (Join-Path $licenses 'anacrolix-torrent.LICENSE')
Copy-Item (Join-Path $root 'deps/go-utp/LICENSE') (Join-Path $licenses 'anacrolix-go-utp.LICENSE')
Copy-Item (Join-Path $root 'deps/mpv/LICENSE.GPL') (Join-Path $licenses 'mpv.LICENSE.GPL')
Copy-Item (Join-Path $out 'work/libplacebo/LICENSE') (Join-Path $licenses 'libplacebo.LICENSE')
@"
Stremio Turbo $($build.Version) ($($build.Commit))
Source: https://github.com/brunokinast/stremio-turbo

libmpv.so.2: mpv (https://mpv.io), GPL-2.0-or-later as built here, with libplacebo
(https://libplacebo.org, LGPL-2.1-or-later) linked in.
$(Get-Content -Raw (Join-Path $mpv 'BUILD.txt'))
"@ | Set-Content -Encoding utf8 (Join-Path $licenses 'THIRD-PARTY.txt')
Write-Host $stage

if ($Rpm) {
    Step 'Package'
    # rpmbuild's own folders stay in out/ too.
    rpmbuild -bb --quiet --define "_topdir $out/rpmbuild" --define "_rpmdir $out" --define '_rpmfilename %{NAME}-%{VERSION}-%{RELEASE}.%{ARCH}.rpm' `
        --define "turbo_version $($build.Version)" --define "stage $stage" --define "root $root" `
        (Join-Path $root 'apps/linux/packaging/stremio-turbo.spec')
    Get-ChildItem $out -Filter '*.rpm' | ForEach-Object { '{0} ({1:N1} MB)' -f $_.FullName, ($_.Length / 1MB) }
}
