#!/usr/bin/env bash
# libmpv for the Android app (the player): MakD/libmpv-android's buildscripts at a pinned commit (the
# sources of the io.github.makd:libmpv 1.2.0 the app used before: FFmpeg, libplacebo, libass and the
# rest at the versions they pin), building mpv from this repository's deps/mpv instead of upstream's
# tag. Their download step clones each dependency only when its folder is missing, so deps/mpv is put
# in place first. All four ABIs, as their build does; GPL-3.0-or-later as a whole, like their AAR.
# Linux only (the libmpv-android workflow runs it, with their toolchain: JDK 17, autoconf, pkgconf,
# libtool, ninja, gperf, nasm, meson). Output: <out>/libmpv-android.aar, BUILD.txt.
# Usage: scripts/libmpv-android.sh <out dir>   (needs ANDROID_HOME)
set -euo pipefail

# Tag v1.2.0 (mpv 0.42.0, FFmpeg 9.0.2, libplacebo 7.387.0, NDK 30.0.16248370). deps/mpv tracks the
# mpv release branch these were made for (scripts/Upstreams.psm1); move both together.
LIBMPV_ANDROID_COMMIT=452063f00489f150ce9cb0b05e1f9ccdeeb54823

root=$(cd "$(dirname "$0")/.." && pwd)
out=$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git init -q "$work/libmpv-android"
git -C "$work/libmpv-android" fetch -q --depth 1 https://github.com/MakD/libmpv-android "$LIBMPV_ANDROID_COMMIT"
git -C "$work/libmpv-android" checkout -q FETCH_HEAD
bs="$work/libmpv-android/buildscripts"

# Their scripts expect the SDK at buildscripts/sdk/android-sdk-linux (their CI links it the same way).
mkdir -p "$bs/sdk"
ln -s "$ANDROID_HOME" "$bs/sdk/android-sdk-linux"

# Our mpv, before their download step would clone upstream's.
mkdir -p "$bs/deps"
cp -r "$root/deps/mpv" "$bs/deps/mpv"

(cd "$bs" && IN_CI=1 ./download.sh && ./build.sh)

aar="$work/libmpv-android/libmpv/build/outputs/aar/libmpv-release.aar"
cp "$aar" "$out/libmpv-android.aar"
mpv_commit=$(git -C "$root" log -1 --format=%H -- deps/mpv)
{
  echo "libmpv-android $LIBMPV_ANDROID_COMMIT (MakD/libmpv-android), mpv from deps/mpv at $mpv_commit"
  grep -E '^v_(mpv|ffmpeg|libplacebo|ndk)=' "$bs/include/depinfo.sh"
  echo "Rebuild: scripts/libmpv-android.sh in https://github.com/brunokinast/stremio-turbo"
} > "$out/BUILD.txt"
(cd "$out" && sha256sum libmpv-android.aar)
