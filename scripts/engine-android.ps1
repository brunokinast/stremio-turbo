<#
  Builds the engine as an Android library (librivulet-engine.so) for the Android app, into
  apps/android/engine/src/main/jniLibs/<abi>/ (scripts/Build.psm1's Build-Engine -Target android).
  Needs ANDROID_HOME (mise.local.toml on a PC) and the NDK version apps/android pins.
#>
$ErrorActionPreference = 'Stop'
Import-Module (Join-Path $PSScriptRoot 'Build.psm1') -Force
Build-Engine -Target android -Build (Get-BuildVersion)
