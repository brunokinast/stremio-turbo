# The original projects each folder follows, and how to read their latest
# code, plus the media binaries the build and the shell's tests need. Used by
# sync-upstreams.ps1, check-upstreams.ps1, build.ps1, test.ps1 and CI.

$ErrorActionPreference = 'Stop'
$script:root = Split-Path -Parent $PSScriptRoot

# The shell's files that aren't at their own path under apps/windows here: the Linux app uses these
# too, so they're in apps/shared. $null: not merged, the desktop apps have one lock (apps/Cargo.lock).
$script:ShellMap = @{
    'Cargo.lock' = $null
    'src/stremio_app/constants.rs' = 'apps/shared/src/constants.rs'
    'src/stremio_app/discord.rs' = 'apps/shared/src/discord.rs'
    'src/stremio_app/ipc.rs' = 'apps/shared/src/bridge.rs'
    'src/stremio_app/mpv_config.rs' = 'apps/shared/src/mpv_config.rs'
    'src/stremio_app/open_media.rs' = 'apps/shared/src/open_media.rs'
    'src/stremio_app/stremio_player/communication.rs' = 'apps/shared/src/player/messages.rs'
    'src/stremio_app/stremio_player/communication_tests.rs' = 'apps/shared/src/player/messages_tests.rs'
    'src/stremio_app/stremio_server/process.rs' = 'apps/shared/src/engine/process.rs'
}

# Every folder that tracks an original project. The shell comes in filtered
# (no binaries); the others are merged as they are.
$script:Upstreams = @(
    [pscustomobject]@{ Prefix = 'ui'; Remote = 'up-web'; Url = 'https://github.com/Stremio/stremio-web.git'; Branch = 'development'; Filtered = $false }
    [pscustomobject]@{ Prefix = 'engine'; Remote = 'up-server'; Url = 'https://github.com/rivulet-kodi/rivulet-engine.git'; Branch = 'main'; Filtered = $false }
    [pscustomobject]@{ Prefix = 'deps/torrent'; Remote = 'up-torrent'; Url = 'https://github.com/anacrolix/torrent.git'; Branch = 'master'; Filtered = $false }
    [pscustomobject]@{ Prefix = 'deps/go-utp'; Remote = 'up-utp'; Url = 'https://github.com/anacrolix/go-utp.git'; Branch = 'master'; Filtered = $false }
    # mpv's release branch matching libmpv-android's pinned FFmpeg and libplacebo (scripts/libmpv-android.sh).
    [pscustomobject]@{ Prefix = 'deps/mpv'; Remote = 'up-mpv'; Url = 'https://github.com/mpv-player/mpv.git'; Branch = 'release/0.42'; Filtered = $false }
    [pscustomobject]@{ Prefix = 'apps/windows'; Remote = $null; Url = 'https://github.com/Stremio/stremio-shell-ng.git'; Branch = 'main'; Filtered = $true; Map = $script:ShellMap }
)

# Binaries (libmpv, ffmpeg, the closed server.js and its runtime) stay out of
# the repository: build.ps1 downloads the ones we ship. The filter is
# deterministic, so the same upstream commits always give the same filtered
# commits and later merges find their common history.
$script:ShellFilter = @(
    '--invert-paths',
    '--path', 'bin/', '--path', 'bin-arm64/', '--path', 'mpv-arm64/', '--path', 'server.js',
    # Regexes, not globs: pwsh on Linux (CI) expands a bare '*.zip' against the working directory.
    '--path-regex', '\.zip$', '--path-regex', '\.dll$',
    '--path', 'mpv.lib', '--path', 'mpv.exp', '--path', 'mpv.def'
)

function Invoke-Git {
    param([Parameter(ValueFromRemainingArguments)] [string[]]$Args)
    $PSNativeCommandUseErrorActionPreference = $false # exit codes are checked here
    & git -C $script:root @Args
    if ($LASTEXITCODE -ne 0) { throw "git $($Args -join ' ') failed ($LASTEXITCODE)" }
}

# Fetches an upstream and returns the commit to compare and merge: the remote
# branch, or for the shell the head of the filtered copy (out/cache).
function Get-UpstreamHead($u) {
    $PSNativeCommandUseErrorActionPreference = $false # exit codes are checked here
    if (-not $u.Filtered) {
        $remotes = @(& git -C $script:root remote)
        if ($remotes -notcontains $u.Remote) {
            Invoke-Git remote add $u.Remote $u.Url
            Invoke-Git config "remote.$($u.Remote).tagopt" --no-tags
            Invoke-Git remote set-url --push $u.Remote DISABLED
        }
        Invoke-Git fetch --quiet $u.Remote $u.Branch
        return [pscustomobject]@{ Ref = "$($u.Remote)/$($u.Branch)"; Repo = $null; Commit = (Invoke-Git rev-parse "$($u.Remote)/$($u.Branch)") }
    }
    $cache = Join-Path $script:root 'out/cache'
    New-Item -ItemType Directory -Force $cache | Out-Null
    $mirror = Join-Path $cache 'shell-upstream.git'
    if (Test-Path $mirror) {
        & git -C $mirror fetch --quiet origin "+refs/heads/$($u.Branch):refs/heads/$($u.Branch)"
    } else {
        & git clone --quiet --bare --no-tags --single-branch --branch $u.Branch $u.Url $mirror
    }
    if ($LASTEXITCODE -ne 0) { throw "cannot fetch $($u.Url)" }
    $filtered = Join-Path $cache 'shell-filtered'
    if (Test-Path $filtered) { Remove-Item -Recurse -Force $filtered }
    & git clone --quiet --no-local --branch $u.Branch $mirror $filtered
    if ($LASTEXITCODE -ne 0) { throw 'cannot copy the shell upstream' }
    $python = if (Get-Command python -ErrorAction SilentlyContinue) { 'python' } else { 'python3' }
    Push-Location $filtered
    try {
        & $python -m git_filter_repo --force --quiet @script:ShellFilter | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'git filter-repo failed (pip install git-filter-repo)' }
        $commit = (& git rev-parse HEAD).Trim()
    } finally { Pop-Location }
    Invoke-Git fetch --quiet $filtered "$($u.Branch):refs/upstream/shell"
    return [pscustomobject]@{ Ref = 'refs/upstream/shell'; Repo = $filtered; Commit = $commit }
}

# How many upstream commits aren't merged yet (0 = up to date).
function Get-UpstreamBehind($u, $head) {
    $PSNativeCommandUseErrorActionPreference = $false # exit codes are checked here
    & git -C $script:root merge-base --is-ancestor $head.Commit HEAD
    if ($LASTEXITCODE -eq 0) { return 0 }
    return [int](Invoke-Git rev-list --count "HEAD..$($head.Commit)")
}

# Merges an upstream's new commits into its folder, history kept. A conflict throws, and stays in the
# working tree to resolve and commit as after any merge.
function Merge-Upstream($u, $head) {
    $name = "$($u.Url -replace '^https://github.com/|\.git$') $($u.Branch) ($($head.Commit.Substring(0, 9)))"
    $message = "Merge upstream $name into $($u.Prefix)/"
    if (-not $u.Map) {
        # A subtree merge: the upstream tree lands under the folder.
        Invoke-Git merge --strategy=subtree "-Xsubtree=$($u.Prefix)" --no-edit "--message=$message" $head.Commit
        return
    }
    # Some of its files are in other folders here. The same merge, on trees that have every file where
    # we keep it: first the commit's two parents, then the files.
    $base = Get-MappedTree $u (Invoke-Git merge-base HEAD $head.Commit)
    $theirs = Get-MappedTree $u $head.Commit
    Invoke-Git merge --strategy=ours --no-commit --no-ff "--message=$message" $head.Commit
    $PSNativeCommandUseErrorActionPreference = $false # exit codes are checked here
    Set-Item "env:GITHEAD_$theirs" $name # what conflict markers call it
    & git -C $script:root merge-recursive $base '--' HEAD $theirs
    if ($LASTEXITCODE -gt 1) {
        # Nothing was merged: a commit now would say it was.
        Invoke-Git merge --abort
        throw "git merge-recursive failed: $name is not merged"
    }
    if ($LASTEXITCODE) { throw "$name has conflicts: resolve them, commit, and run this again" }
    Invoke-Git commit --no-edit --quiet
}

# HEAD's tree with an upstream commit's files instead of ours, each where $u.Map has it.
function Get-MappedTree($u, $commit) {
    $env:GIT_INDEX_FILE = Join-Path $script:root 'out/cache/mapped.index' # not the working tree's
    try {
        Invoke-Git read-tree HEAD
        Invoke-Git rm '-r' --cached --force --quiet $u.Prefix
        Invoke-Git read-tree "--prefix=$($u.Prefix)/" $commit
        foreach ($file in $u.Map.GetEnumerator()) {
            $entry = Invoke-Git ls-files --stage "$($u.Prefix)/$($file.Key)" # <mode> <blob> 0 <path>
            Invoke-Git update-index --force-remove "$($u.Prefix)/$($file.Key)"
            if (-not $file.Value) { continue }
            Invoke-Git update-index --force-remove $file.Value
            if ($entry) {
                $mode, $blob = ($entry -split '\s+')[0, 1]
                Invoke-Git update-index --add --cacheinfo "$mode,$blob,$($file.Value)"
            }
        }
        Invoke-Git write-tree
    } finally {
        Remove-Item $env:GIT_INDEX_FILE -ErrorAction SilentlyContinue
        Remove-Item env:GIT_INDEX_FILE
    }
}

# The latest @stremio/stremio-core-web on npm, and the one ui/ uses.
function Get-CoreWebVersions {
    $PSNativeCommandUseErrorActionPreference = $false # exit codes are checked here
    $package = Get-Content (Join-Path $script:root 'ui/package.json') -Raw | ConvertFrom-Json
    $used = $package.dependencies.'@stremio/stremio-core-web'
    $latest = (& npm view '@stremio/stremio-core-web' version).Trim()
    if ($LASTEXITCODE -ne 0) { throw 'npm view failed' }
    [pscustomobject]@{ Used = $used; Latest = $latest }
}

# The media binaries the app ships, pinned by sha256 in binaries.json, downloaded once into
# out/cache. libmpv's zip is copied into apps/windows/ (its build.rs links against libmpv and extracts the
# DLL from it); returns the cached paths of the bin/ files (ffmpeg, ffprobe) for the installer.
function Get-MediaBinaries {
    $cache = Join-Path $script:root 'out/cache'
    New-Item -ItemType Directory -Force $cache | Out-Null
    $manifest = Get-Content (Join-Path $PSScriptRoot 'binaries.json') -Raw | ConvertFrom-Json
    foreach ($file in $manifest.files) {
        $dest = Join-Path $cache ($file.path -replace '/', '_')
        $ok = (Test-Path $dest) -and ((Get-FileHash $dest -Algorithm SHA256).Hash -eq $file.sha256)
        if (-not $ok) {
            Write-Host "download $($file.path)"
            Invoke-WebRequest -Uri ($manifest.base + $file.path) -OutFile $dest -MaximumRetryCount 4 -RetryIntervalSec 5
            $hash = (Get-FileHash $dest -Algorithm SHA256).Hash
            if ($hash -ne $file.sha256) {
                Remove-Item $dest
                throw "$($file.path): sha256 $hash, expected $($file.sha256)"
            }
        }
        if ($file.path -like 'bin/*') { $dest }
        else { Copy-Item $dest (Join-Path $script:root "apps/windows/$($file.path)") }
    }
    # FFmpeg: ffmpeg.exe, ffprobe.exe and their DLLs from the pinned zip, unpacked once.
    $zip = Get-PinnedFile $manifest.windowsFfmpeg 'ffmpeg-windows'
    $unpacked = Join-Path $cache "ffmpeg-windows-$($manifest.windowsFfmpeg.sha256.Substring(0, 12))"
    if (-not (Test-Path (Join-Path $unpacked 'ffmpeg.exe'))) {
        $tmp = "$unpacked.tmp"
        if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
        Expand-Archive $zip $tmp
        New-Item -ItemType Directory -Force $unpacked | Out-Null
        Get-ChildItem $tmp -Recurse -File | Where-Object { $_.Directory.Name -eq 'bin' -and $_.Name -ne 'ffplay.exe' } |
            ForEach-Object { Copy-Item $_.FullName $unpacked }
        Remove-Item -Recurse -Force $tmp
    }
    Get-ChildItem $unpacked -File | ForEach-Object { $_.FullName }
}

# The Android app's ffmpeg and ffprobe (binaries.json's android: our LGPL build from
# scripts/ffmpeg-android.sh, published by the ffmpeg-android workflow), downloaded once into
# out/cache and unpacked as libffmpeg.so / libffprobe.so into the engine module's jniLibs.
# Downloads a pinned file ({url, sha256}) into out/cache once, checked by sha256; returns its path.
function Get-PinnedFile($pin, $name) {
    $cache = Join-Path $script:root 'out/cache'
    New-Item -ItemType Directory -Force $cache | Out-Null
    $file = Join-Path $cache "$name-$($pin.sha256.Substring(0, 12))$([IO.Path]::GetExtension($pin.url))"
    $ok = (Test-Path $file) -and ((Get-FileHash $file -Algorithm SHA256).Hash -eq $pin.sha256)
    if (-not $ok) {
        Write-Host "download $($pin.url)"
        Invoke-WebRequest -Uri $pin.url -OutFile $file -MaximumRetryCount 4 -RetryIntervalSec 5
        $hash = (Get-FileHash $file -Algorithm SHA256).Hash
        if ($hash -ne $pin.sha256) {
            Remove-Item $file
            throw "$($pin.url): sha256 $hash, expected $($pin.sha256)"
        }
    }
    return $file
}

# The Android app's media binaries: ffmpeg and ffprobe into the engine's jniLibs, and libmpv (the
# libmpv-android workflow's AAR, built from deps/mpv) into apps/android/app/libs.
function Get-AndroidMediaBinaries {
    $cache = Join-Path $script:root 'out/cache'
    $pins = Get-Content (Join-Path $PSScriptRoot 'binaries.json') -Raw | ConvertFrom-Json
    if ($pins.androidMpv) {
        $libs = Join-Path $script:root 'apps/android/app/libs'
        New-Item -ItemType Directory -Force $libs | Out-Null
        Copy-Item (Get-PinnedFile $pins.androidMpv 'libmpv-android') (Join-Path $libs 'libmpv-android.aar')
    }
    $zip = Get-PinnedFile $pins.android 'ffmpeg-android'
    $jni = Join-Path $script:root 'apps/android/engine/src/main/jniLibs'
    $tmp = Join-Path $cache 'ffmpeg-android'
    if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
    Expand-Archive $zip $tmp
    foreach ($abi in 'arm64-v8a', 'x86_64') {
        New-Item -ItemType Directory -Force (Join-Path $jni $abi) | Out-Null
        Copy-Item (Join-Path $tmp "$abi/*.so") (Join-Path $jni $abi)
    }
    Remove-Item -Recurse -Force $tmp
}

Export-ModuleMember -Function Get-UpstreamHead, Get-UpstreamBehind, Merge-Upstream, Get-CoreWebVersions, Get-MediaBinaries, Get-AndroidMediaBinaries, Invoke-Git -Variable Upstreams
