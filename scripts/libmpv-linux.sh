#!/usr/bin/env bash
# libmpv for the Linux app (the player): mpv from this repository's deps/mpv, which can draw on a
# Wayland surface the app gives it (--wid), with libplacebo (gpu-next: HDR, Dolby Vision) linked in
# at the version the Android app uses, because distributions ship older ones than this mpv needs.
# Everything else (FFmpeg, libass, Vulkan, VA-API, PipeWire) is the system's.
# GPL-2.0-or-later as a whole (mpv built with its GPL parts).
# Needs: a C and C++ compiler, meson, ninja, git, python3-jinja2, and the development packages
# apps/linux/README.md lists.
# The build happens in <work dir> and is reused from there: only what changed is rebuilt.
# Output: <out>/libmpv.so.2 (and libmpv.so, the name linkers look for), BUILD.txt.
# Usage: scripts/libmpv-linux.sh <out dir> <work dir>
set -euo pipefail

# Tag v7.387.0, the version scripts/libmpv-android.sh's build pins; move both together.
LIBPLACEBO_COMMIT=275f7dea27924cdd34ab2e6c20e448b6bc4fab65

root=$(cd "$(dirname "$0")/.." && pwd)
out=$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)
work=$(mkdir -p "${2:?work dir}" && cd "$2" && pwd)
prefix="$work/prefix"

placebo="$work/libplacebo"
stamp="$prefix/libplacebo.commit"
if [ "$(cat "$stamp" 2>/dev/null)" != "$LIBPLACEBO_COMMIT" ]; then
  [ -d "$placebo/.git" ] || git init -q "$placebo"
  git -C "$placebo" fetch -q --depth 1 https://code.videolan.org/videolan/libplacebo.git "$LIBPLACEBO_COMMIT"
  git -C "$placebo" checkout -q -f FETCH_HEAD
  # Header-only sources it compiles in; jinja, markupsafe and the Vulkan headers are the system's.
  git -C "$placebo" submodule update -q --init --depth 1 3rdparty/fast_float 3rdparty/glad
  rm -rf "$work/libplacebo-build"
  meson setup "$work/libplacebo-build" "$placebo" --prefix="$prefix" --libdir=lib --buildtype=release \
    --default-library=static -Dvulkan=enabled -Dopengl=enabled -Dshaderc=enabled -Dglslang=disabled \
    -Dlcms=enabled -Ddemos=false -Dtests=false
  meson install -C "$work/libplacebo-build" --quiet
  echo "$LIBPLACEBO_COMMIT" > "$stamp"
fi

# Configured once; meson reconfigures by itself when deps/mpv's build files change.
export PKG_CONFIG_PATH="$prefix/lib/pkgconfig"
if [ ! -f "$work/mpv-build/build.ninja" ]; then
  # No X11: --wid is a wl_surface here. No scripts, discs or command-line player: the app has a UI.
  # --exclude-libs: libplacebo stays private to libmpv. FFmpeg's libavfilter loads the system's own
  # into the same process, and neither may bind to the other's functions.
  meson setup "$work/mpv-build" "$root/deps/mpv" --prefix=/usr --libdir=lib --buildtype=release \
    -Dlibmpv=true -Dcplayer=false -Dgpl=true -Dwayland=enabled -Dvulkan=enabled -Dvaapi=enabled \
    -Dx11=disabled -Dlua=disabled -Djavascript=disabled -Dcdda=disabled -Ddvdnav=disabled \
    -Dlibbluray=disabled -Dmanpage-build=disabled -Dhtml-build=disabled \
    -Dc_link_args=-Wl,--exclude-libs,ALL
fi
ninja -C "$work/mpv-build" --quiet
install -m755 "$work/mpv-build/libmpv.so.2" "$out/libmpv.so.2"
strip --strip-unneeded "$out/libmpv.so.2"
ln -sf libmpv.so.2 "$out/libmpv.so"
{
  echo "libmpv from deps/mpv at $(git -C "$root" log -1 --format=%H -- deps/mpv), libplacebo $LIBPLACEBO_COMMIT"
  echo "Rebuild: scripts/libmpv-linux.sh in https://github.com/brunokinast/stremio-turbo"
} > "$out/BUILD.txt"
echo "$out/libmpv.so.2"
