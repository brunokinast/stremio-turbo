<#
  Regenerates test.mkv, the conformance clip: 10 s of H.264 640x360 at 24 fps, two AAC audio
  tracks (eng, por) and one SubRip track (eng). Needs an ffmpeg with libx264: the one in out/stage
  after `mise run build`, or one on PATH.
#>
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Resolve-Path (Join-Path $PSScriptRoot '../../../..')
$ffmpeg = Join-Path $root 'out/stage/ffmpeg.exe'
if (-not (Test-Path $ffmpeg)) { $ffmpeg = 'ffmpeg' }
$srt = Join-Path ([IO.Path]::GetTempPath()) 'conformance.srt'
@"
1
00:00:00,500 --> 00:00:04,000
Conformance subtitle one

2
00:00:04,500 --> 00:00:09,500
Conformance subtitle two
"@ | Set-Content -Encoding utf8NoBOM $srt
& $ffmpeg -hide_banner -loglevel error -y `
    -f lavfi -i 'testsrc2=size=640x360:rate=24:duration=10' `
    -f lavfi -i 'sine=frequency=440:duration=10' `
    -f lavfi -i 'sine=frequency=660:duration=10' `
    -i $srt `
    -map 0:v -map 1:a -map 2:a -map 3:s `
    -c:v libx264 -preset veryslow -crf 40 -g 24 -pix_fmt yuv420p `
    -c:a aac -b:a 24k -ac 1 -c:s srt `
    -metadata:s:a:0 language=eng -metadata:s:a:1 language=por -metadata:s:s:0 language=eng `
    -fflags +bitexact -flags:v +bitexact -flags:a +bitexact `
    (Join-Path $PSScriptRoot 'test.mkv')
Remove-Item $srt
