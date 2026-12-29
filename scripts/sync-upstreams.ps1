<#
  Merges every original project's latest code into its folder, moves the web
  UI to the latest Stremio core, then runs all tests (scripts/test.ps1).

  A merge conflict stops the script with the conflict left in the working
  tree: resolve it, commit, and run the script again.

  Usage: mise run sync [-SkipTests]
#>
param([switch]$SkipTests)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Import-Module (Join-Path $PSScriptRoot 'Upstreams.psm1') -Force
$root = Split-Path -Parent $PSScriptRoot

if (git -C $root status --porcelain --untracked-files=no) { throw 'commit or stash your changes first' }

foreach ($u in $Upstreams) {
    $head = Get-UpstreamHead $u
    $n = Get-UpstreamBehind $u $head
    if (-not $n) { Write-Host "$($u.Prefix): up to date"; continue }
    Write-Host "$($u.Prefix): merging $n upstream commit(s)" -ForegroundColor Cyan
    Merge-Upstream $u $head
}

# The shell's Cargo.lock isn't merged: the desktop apps' own takes what the merged manifest asks for.
cargo metadata --format-version 1 --manifest-path (Join-Path $root 'apps/Cargo.toml') | Out-Null
if (git -C $root status --porcelain apps/Cargo.lock) {
    git -C $root commit -m "apps: Cargo.lock has what the merged manifests ask for" apps/Cargo.lock
}

$core = Get-CoreWebVersions
if ($core.Used -ne $core.Latest) {
    Write-Host "web: @stremio/stremio-core-web $($core.Used) -> $($core.Latest)" -ForegroundColor Cyan
    Push-Location (Join-Path $root 'ui')
    try { pnpm add --save-exact "@stremio/stremio-core-web@$($core.Latest)" } finally { Pop-Location }
    git -C $root add ui/package.json ui/pnpm-lock.yaml
    git -C $root commit -m "web: @stremio/stremio-core-web $($core.Latest)"
}

if (-not $SkipTests) { & (Join-Path $PSScriptRoot 'test.ps1') }
Write-Host "`nAll upstreams merged." -ForegroundColor Green
