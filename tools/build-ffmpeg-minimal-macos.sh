#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: $0 <arm64|amd64> <output-dir>" >&2
  exit 2
fi

arch="$1"
dest="$2"
case "$arch" in
  arm64) platform_arch="arm64"; libvpx_target="arm64-darwin22-gcc" ;;
  amd64) platform_arch="x86_64"; libvpx_target="x86_64-darwin22-gcc" ;;
  *) echo "unsupported architecture: $arch" >&2; exit 2 ;;
esac

ffmpeg_commit="8524289d26289716f667e3386378a02c69272332"
ffmpeg_url="https://github.com/FFmpeg/FFmpeg/archive/${ffmpeg_commit}.tar.gz"
ffmpeg_sha256="8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357"
libvpx_url="https://github.com/webmproject/libvpx/archive/refs/tags/v1.15.0.tar.gz"
libvpx_sha256="e935eded7d81631a538bfae703fd1e293aad1c7fd3407ba00440c95105d2011e"
min_macos="13.0"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
build_root="${DESKPEER_MACOS_FFMPEG_BUILD_ROOT:-$repo_root/build/macos-ffmpeg-$arch}"
source_dir="$build_root/source"
libvpx_build="$build_root/libvpx-$platform_arch"
libvpx_prefix="$libvpx_build/prefix"
ffmpeg_build="$build_root/ffmpeg-$platform_arch"

download_verified() {
  local url="$1" target="$2" expected="$3"
  if [[ -f "$target" ]]; then
    local actual
    actual="$(shasum -a 256 "$target" | awk '{print $1}')"
    if [[ "$actual" == "$expected" ]]; then
      return
    fi
    rm -f "$target"
  fi
  curl -L --fail --retry 3 --output "$target" "$url"
  local actual
  actual="$(shasum -a 256 "$target" | awk '{print $1}')"
  if [[ "$actual" != "$expected" ]]; then
    echo "SHA-256 mismatch for $target: $actual, want $expected" >&2
    exit 1
  fi
}

reset_under_root() {
  local target="$1"
  case "$target" in
    "$build_root"/*) ;;
    *) echo "refusing to modify path outside $build_root: $target" >&2; exit 1 ;;
  esac
  rm -rf "$target"
  mkdir -p "$target"
}

mkdir -p "$source_dir"
ffmpeg_archive="$source_dir/ffmpeg-$ffmpeg_commit.tar.gz"
libvpx_archive="$source_dir/libvpx-v1.15.0.tar.gz"
download_verified "$ffmpeg_url" "$ffmpeg_archive" "$ffmpeg_sha256"
download_verified "$libvpx_url" "$libvpx_archive" "$libvpx_sha256"

reset_under_root "$libvpx_build"
tar -xzf "$libvpx_archive" --strip-components=1 -C "$libvpx_build"
(
  cd "$libvpx_build"
  CC=clang CXX=clang++ \
  CFLAGS="-arch $platform_arch -mmacosx-version-min=$min_macos" \
  CXXFLAGS="-arch $platform_arch -mmacosx-version-min=$min_macos" \
  LDFLAGS="-arch $platform_arch -mmacosx-version-min=$min_macos" \
  ./configure \
    --target="$libvpx_target" \
    --prefix="$libvpx_prefix" \
    --disable-shared \
    --enable-static \
    --enable-pic \
    --disable-examples \
    --disable-tools \
    --disable-docs \
    --disable-unit-tests \
    --disable-decode-perf-tests \
    --disable-encode-perf-tests \
    --enable-vp8 \
    --enable-vp9 \
    >configure.log 2>&1 || { tail -n 100 configure.log; exit 1; }
  make -j"$(sysctl -n hw.ncpu)" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  make install >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$ffmpeg_build"
tar -xzf "$ffmpeg_archive" --strip-components=1 -C "$ffmpeg_build"
(
  cd "$ffmpeg_build"
  PKG_CONFIG_PATH="$libvpx_prefix/lib/pkgconfig" \
  PKG_CONFIG_LIBDIR="$libvpx_prefix/lib/pkgconfig" \
  ./configure \
    --prefix="$ffmpeg_build/out" \
    --disable-everything \
    --disable-doc \
    --disable-debug \
    --disable-network \
    --disable-autodetect \
    --enable-static \
    --disable-shared \
    --pkg-config-flags=--static \
    --enable-libvpx \
    --enable-avfoundation \
    --enable-indev=avfoundation \
    --enable-encoder=libvpx_vp8,libvpx_vp9,wrapped_avframe,pcm_s16le \
    --enable-decoder=rawvideo,vp8,vp9,av1,bmp,pcm_s16le,pcm_s32le,pcm_f32le \
    --enable-demuxer=rawvideo,ivf,obu,pcm_s16le \
    --enable-muxer=ivf,yuv4mpegpipe,pcm_s16le \
    --enable-parser=vp8,vp9,av1 \
    --enable-filter=scale,format,buffer,buffersink,aresample \
    --enable-protocol=pipe,file \
    --disable-iconv \
    --disable-zlib \
    --disable-bzlib \
    --disable-lzma \
    --disable-sdl2 \
    --disable-xlib \
    --disable-libxcb \
    --extra-cflags="-arch $platform_arch -mmacosx-version-min=$min_macos" \
    --extra-ldflags="-arch $platform_arch -mmacosx-version-min=$min_macos" \
    >configure.log 2>&1 || { tail -n 120 configure.log; exit 1; }
  make -j"$(sysctl -n hw.ncpu)" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  test -x ffmpeg
)

if [[ -e "$dest" && -n "$(ls -A "$dest" 2>/dev/null)" ]]; then
  echo "output directory is not empty: $dest" >&2
  exit 1
fi
mkdir -p "$dest"
cp "$ffmpeg_build/ffmpeg" "$dest/ffmpeg"
chmod 755 "$dest/ffmpeg"
cp "$ffmpeg_build/COPYING.LGPLv2.1" "$dest/LICENSE.txt"
cp "$ffmpeg_build/LICENSE.md" "$dest/FFMPEG-LICENSE.md"
cp "$libvpx_build/LICENSE" "$dest/LIBVPX-LICENSE.txt"
cat >"$dest/BUILD.txt" <<EOF
DeskPeer minimal macOS FFmpeg runtime
Architecture: $platform_arch
Minimum macOS: $min_macos
FFmpeg source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpeg_commit
FFmpeg source archive SHA-256: $ffmpeg_sha256
libvpx source: https://github.com/webmproject/libvpx/tree/v1.15.0
libvpx source archive SHA-256: $libvpx_sha256
Build: static FFmpeg linked with static libvpx; AVFoundation video/audio input, rawvideo & PCM decoders, libvpx VP8/VP9 encoders, native VP8/VP9/AV1 decoders, IVF, Y4M, and s16le PCM
License: FFmpeg LGPL-2.1-or-later; libvpx BSD
EOF

actual_arch="$(lipo -archs "$dest/ffmpeg")"
if [[ " $actual_arch " != *" $platform_arch "* ]]; then
  echo "FFmpeg architecture is '$actual_arch', want $platform_arch" >&2
  exit 1
fi
if otool -L "$dest/ffmpeg" | awk 'NR > 1 {print $1}' | grep -Ev '^(/usr/lib/|/System/Library/)'; then
  echo "FFmpeg has a non-system dynamic dependency" >&2
  exit 1
fi
"$dest/ffmpeg" -hide_banner -devices | grep -F avfoundation
"$dest/ffmpeg" -hide_banner -encoders | grep -F libvpx-vp9
"$dest/ffmpeg" -hide_banner -encoders | grep -F 'libvpx VP8'
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' rawvideo '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' pcm_f32le '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' (vp8|vp9|av1) '
"$dest/ffmpeg" -hide_banner -muxers | grep -E ' (ivf|yuv4mpegpipe|s16le) '
smoke_ivf="$(mktemp)"
trap 'rm -f "$smoke_ivf"' EXIT
"$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format nv12 -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bicubic:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx -pix_fmt yuv420p -deadline realtime -cpu-used 6 -b:v 1000000 -f ivf "$smoke_ivf"
dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
"$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format nv12 -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bicubic:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx-vp9 -profile:v 0 -pix_fmt yuv420p -deadline realtime -cpu-used 6 -b:v 1000000 -f ivf "$smoke_ivf"
dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
rm -f "$smoke_ivf"

echo "macOS $arch FFmpeg runtime ready: $dest"
shasum -a 256 "$dest/ffmpeg"
