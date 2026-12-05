<#
  Development run: the shell with the web UI from the dev server
  (http://127.0.0.1:8080/, `pnpm exec webpack serve --mode development
  --config webpack.local.config.js` in ui/) and a Rivulet built from engine/.

  The shell runs with --development, so it starts no server itself: this
  script starts Rivulet with the installed app's settings and makes the shell
  its owner, so Rivulet exits with the shell (after finishing downloads).

  Usage: pwsh scripts/dev.ps1 [-Url http://127.0.0.1:8080/] [-Rivulet <exe>] [-Shell <exe>]
#>
param(
    [string]$Url = 'http://127.0.0.1:8080/',
    [string]$Rivulet = (Join-Path (Split-Path -Parent $PSScriptRoot) 'out\rivulet-engine.exe'),
    [string]$Shell
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not $Shell) {
    $Shell = @(
        (Join-Path $root 'apps\windows\target\x86_64-pc-windows-msvc\release\stremio-turbo.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Stremio Turbo\stremio-turbo.exe')
    ) | Where-Object { Test-Path $_ } | Select-Object -First 1
    if (-not $Shell) { throw 'no shell: build it (scripts/build.ps1) or install Stremio Turbo' }
}
if (-not (Test-Path $Rivulet)) { throw "no Rivulet at ${Rivulet}: run scripts/build.ps1 -SkipWeb -SkipShell" }
$dataDir = Join-Path $env:LOCALAPPDATA 'rivulet-engine'
New-Item -ItemType Directory -Force $dataDir | Out-Null

# Stop any running app and server (downloads resume when Rivulet starts again).
Get-Process stremio-turbo, stremio-shell-ng, stremio-runtime, rivulet-engine -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Seconds 1

# The engine's environment from the contract every app uses (apps/contract/engine-defaults.json):
# env, app (no web UI folder: the dev server serves it) and dev. RIVULET_OWNER_PID is set below.
$contract = Get-Content (Join-Path $root 'apps/contract/engine-defaults.json') -Raw | ConvertFrom-Json
foreach ($setting in @($contract.env) + @($contract.app) + @($contract.dev)) {
    $value = $setting.value.Replace('{dataDir}', $dataDir)
    if ($value -notmatch '\{') { Set-Item "env:$($setting.name)" $value }
}
$ffmpeg = Split-Path $Shell
if (Test-Path (Join-Path $ffmpeg 'ffmpeg.exe')) { $env:PATH = "$ffmpeg;$env:PATH" }
elseif (Test-Path (Join-Path $root 'out\stage\ffmpeg.exe')) { $env:PATH = "$(Join-Path $root 'out\stage');$env:PATH" }

$shellProcess = Start-Process $Shell -PassThru -ArgumentList '--development', "--webui-url=$Url"
$env:RIVULET_OWNER_PID = "$($shellProcess.Id)"
Start-Process $Rivulet -WindowStyle Hidden | Out-Null
Write-Host "Shell $($shellProcess.Id) with $Url; Rivulet exits after it."
