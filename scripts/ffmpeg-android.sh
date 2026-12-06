#!/usr/bin/env bash
# ffmpeg and ffprobe for the Android app (casting's TV-friendly copies, Google Cast's HLS, probing):
# LGPL only (no GPL or nonfree parts), static executables for arm64-v8a and x86_64, built with the
# NDK apps/android pins. zimg is in for zscale (the engine's HDR to SDR tone mapping); MediaCodec
# gives the hardware H.264/HEVC encoders and decoders (LGPL has no libx264).
# The app ships them as lib<name>.so in jniLibs, the only place Android lets an app run binaries
# from; the engine finds them on PATH. Linux only (the ffmpeg-android workflow runs it); output:
# <out>/<abi>/libffmpeg.so, libffprobe.so, and ffmpeg-android.zip of both ABIs.
# Usage: scripts/ffmpeg-android.sh <out dir>   (needs ANDROID_HOME with the pinned NDK)
set -euo pipefail

FFMPEG_TAG=n9.1
ZIMG_TAG=release-3.0.6
API=29

root=$(cd "$(dirname "$0")/.." && pwd)
out=$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)
ndk_version=$(sed -n 's/.*ndkVersion = "\(.*\)".*/\1/p' "$root/apps/android/app/build.gradle.kts")
ndk="$ANDROID_HOME/ndk/$ndk_version"
tc="$ndk/toolchains/llvm/prebuilt/linux-x86_64"
[ -d "$tc" ] || { echo "no NDK $ndk_version under $ANDROID_HOME" >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git clone -q --depth 1 --branch "$FFMPEG_TAG" https://github.com/FFmpeg/FFmpeg "$work/ffmpeg"
git clone -q --depth 1 --branch "$ZIMG_TAG" --recurse-submodules --shallow-submodules https://github.com/sekrit-twc/zimg "$work/zimg"
(cd "$work/zimg" && ./autogen.sh >/dev/null)

# What the engine runs (internal/media, internal/cast, internal/dvr): read files and the engine's
# HTTP URLs; decode what torrents carry; write MPEG-TS, MPEG-PS, HLS, WebVTT; encode AC-3, AAC,
# MPEG-2 and H.264/HEVC through MediaCodec; scale, convert, tone map.
components=(
  --disable-everything
  --enable-protocol=file,http,tcp,pipe
  --enable-demuxer=matroska,mov,mpegts,mpegps,mpegvideo,avi,flv,ogg,wav,aac,ac3,eac3,dts,truehd,mp3,flac,h264,hevc,srt,ass,webvtt,concat,hls
  --enable-muxer=mpegts,mpeg2vob,mp4,mov,matroska,hls,segment,webvtt,srt,ass,null,adts,ac3
  --enable-decoder=h264,hevc,vp8,vp9,av1,mpeg1video,mpeg2video,mpeg4,msmpeg4v3,vc1,wmv3,h263,mjpeg,png,aac,aac_latm,ac3,eac3,dca,truehd,mlp,opus,vorbis,flac,mp3,mp2,alac,wmav2,pcm_s16le,pcm_s24le,pcm_s32le,pcm_f32le,pcm_s16be,pcm_bluray,pcm_dvd,subrip,ass,ssa,webvtt,mov_text,text,wrapped_avframe,rawvideo
  --enable-decoder=h264_mediacodec,hevc_mediacodec,vp9_mediacodec,av1_mediacodec
  --enable-encoder=ac3,aac,mpeg2video,mpeg4,h264_mediacodec,hevc_mediacodec,webvtt,subrip,ass,mov_text,pcm_s16le,wrapped_avframe
  --enable-parser=h264,hevc,vp8,vp9,av1,mpegvideo,mpeg4video,vc1,aac,aac_latm,ac3,dca,mlp,opus,vorbis,flac,mpegaudio,png,mjpeg
  --enable-bsfs
  --enable-indev=lavfi
  --enable-filter=scale,format,aformat,aresample,apad,pan,null,anull,copy,setpts,asetpts,trim,atrim,fps,testsrc2,zscale,tonemap,setparams,colorspace,split,concat,pad,crop,select,anullsrc,volume,amix
)

build_abi() {
  local abi=$1 arch=$2 cpu=$3 triple=$4 extra=$5
  local cc="$tc/bin/${triple}${API}-clang" prefix="$work/prefix-$abi"
  echo "== zimg $abi"
  (cd "$work/zimg" && make distclean >/dev/null 2>&1 || true
   ./configure -q --host="$triple" --prefix="$prefix" --disable-shared --enable-static --with-pic \
     CC="$cc" CXX="${cc}++" AR="$tc/bin/llvm-ar" RANLIB="$tc/bin/llvm-ranlib" CXXFLAGS="-O2 -fPIC"
   make -s -j"$(nproc)" install >/dev/null)
  echo "== ffmpeg $abi"
  (cd "$work/ffmpeg" && make distclean >/dev/null 2>&1 || true
   PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig" ./configure \
     --target-os=android --arch="$arch" --cpu="$cpu" --enable-cross-compile \
     --cc="$cc" --cxx="${cc}++" --ar="$tc/bin/llvm-ar" --nm="$tc/bin/llvm-nm" \
     --ranlib="$tc/bin/llvm-ranlib" --strip="$tc/bin/llvm-strip" --pkg-config=pkg-config \
     --sysroot="$tc/sysroot" --prefix="$prefix" \
     --disable-gpl --disable-nonfree --disable-autodetect --disable-shared --enable-static --enable-pic \
     --disable-doc --disable-debug --disable-ffplay --enable-ffmpeg --enable-ffprobe \
     --enable-jni --enable-mediacodec --enable-libzimg --enable-zlib \
     --extra-cflags="-O2 -I$prefix/include" --extra-ldflags="-L$prefix/lib -Wl,-z,max-page-size=16384" \
     --extra-libs="-lc++_static -lc++abi -lm" $extra "${components[@]}" >/dev/null \
     || { tail -40 ffbuild/config.log; exit 1; }
   grep -q "^CONFIG_LIBZIMG=yes" ffbuild/config.mak && grep -q "^CONFIG_H264_MEDIACODEC_ENCODER=yes" ffbuild/config.mak \
     || { echo "zimg or MediaCodec missing from the $abi build" >&2; exit 1; }
   grep -q "^CONFIG_GPL=yes" ffbuild/config.mak && { echo "GPL crept in" >&2; exit 1; }
   make -s -j"$(nproc)" ffmpeg ffprobe >/dev/null)
  mkdir -p "$out/$abi"
  "$tc/bin/llvm-strip" -o "$out/$abi/libffmpeg.so" "$work/ffmpeg/ffmpeg"
  "$tc/bin/llvm-strip" -o "$out/$abi/libffprobe.so" "$work/ffmpeg/ffprobe"
  ls -l "$out/$abi"
}

build_abi arm64-v8a aarch64 armv8-a aarch64-linux-android ""
build_abi x86_64 x86_64 x86-64 x86_64-linux-android "--disable-x86asm"

# The licence the binaries are under, and how to rebuild them, beside them.
cp "$work/ffmpeg/COPYING.LGPLv2.1" "$out/LICENSE.ffmpeg.txt"
{ echo "ffmpeg $FFMPEG_TAG, zimg $ZIMG_TAG, NDK $ndk_version, API $API"; echo "Rebuild: scripts/ffmpeg-android.sh in https://github.com/brunokinast/stremio-turbo"; } > "$out/BUILD.txt"
(cd "$out" && rm -f ffmpeg-android.zip && zip -qr ffmpeg-android.zip arm64-v8a x86_64 LICENSE.ffmpeg.txt BUILD.txt && sha256sum ffmpeg-android.zip)
