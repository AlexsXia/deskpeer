#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: $0 <arm64|amd64> <output-dir>" >&2
  exit 2
fi

arch="$1"
dest="$2"
host_arch="${DESKPEER_BUILD_HOST_ARCH:-$(uname -m)}"
case "$arch" in
  arm64)
    platform_arch="arm64"
    ffmpeg_arch="aarch64"
    meson_cpu_family="aarch64"
    libvpx_target="arm64-darwin22-gcc"
    ;;
  amd64)
    platform_arch="x86_64"
    ffmpeg_arch="x86_64"
    meson_cpu_family="x86_64"
    libvpx_target="x86_64-darwin22-gcc"
    ;;
  *) echo "unsupported architecture: $arch" >&2; exit 2 ;;
esac

ffmpeg_commit="8524289d26289716f667e3386378a02c69272332"
ffmpeg_url="https://github.com/FFmpeg/FFmpeg/archive/${ffmpeg_commit}.tar.gz"
ffmpeg_sha256="8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357"
libvpx_url="https://github.com/webmproject/libvpx/archive/refs/tags/v1.15.0.tar.gz"
libvpx_sha256="e935eded7d81631a538bfae703fd1e293aad1c7fd3407ba00440c95105d2011e"
svtav1_version="4.3.0"
svtav1_url="https://gitlab.com/AOMediaCodec/SVT-AV1/-/archive/v${svtav1_version}/SVT-AV1-v${svtav1_version}.tar.bz2"
svtav1_sha256="9223ce06e6172ad41357ed23b3b00f036e03794b86b0e20ea9ccb3f648b8955d"
dav1d_version="1.5.5"
dav1d_url="https://code.videolan.org/videolan/dav1d/-/archive/${dav1d_version}/dav1d-${dav1d_version}.tar.bz2"
dav1d_sha256="afc5378daba30eafd11d7b4f0ec863270d7b175f38393a2e1e0ff76f3a45c8b9"
min_macos="13.0"
jobs="$(sysctl -n hw.ncpu)"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
build_root="${DESKPEER_MACOS_FFMPEG_BUILD_ROOT:-$repo_root/build/macos-ffmpeg-$arch}"
source_dir="$build_root/source"
libvpx_build="$build_root/libvpx-$platform_arch"
libvpx_prefix="$libvpx_build/prefix"
svtav1_build="$build_root/svtav1-$platform_arch"
svtav1_prefix="$svtav1_build/prefix"
dav1d_build="$build_root/dav1d-$platform_arch"
dav1d_prefix="$dav1d_build/prefix"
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
svtav1_archive="$source_dir/SVT-AV1-v${svtav1_version}.tar.bz2"
dav1d_archive="$source_dir/dav1d-${dav1d_version}.tar.bz2"
download_verified "$ffmpeg_url" "$ffmpeg_archive" "$ffmpeg_sha256"
download_verified "$libvpx_url" "$libvpx_archive" "$libvpx_sha256"
download_verified "$svtav1_url" "$svtav1_archive" "$svtav1_sha256"
download_verified "$dav1d_url" "$dav1d_archive" "$dav1d_sha256"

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
  make -j"$jobs" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  make install >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$svtav1_build"
tar -xjf "$svtav1_archive" --strip-components=1 -C "$svtav1_build"
(
  cd "$svtav1_build"
  cmake_cross_args=()
  if [[ "$host_arch" != "$platform_arch" ]]; then
    cmake_cross_args=(
      -DCMAKE_SYSTEM_NAME=Darwin
      -DCMAKE_SYSTEM_PROCESSOR="$platform_arch"
    )
  fi
  cmake -S . -B build \
    -DCMAKE_BUILD_TYPE=Release \
    -DBUILD_SHARED_LIBS=OFF \
    -DBUILD_APPS=OFF \
    -DBUILD_TESTING=OFF \
    -DCMAKE_INSTALL_LIBDIR=lib \
    -DCMAKE_OSX_ARCHITECTURES="$platform_arch" \
    -DCMAKE_OSX_DEPLOYMENT_TARGET="$min_macos" \
    -DCMAKE_INSTALL_PREFIX="$svtav1_prefix" \
    ${cmake_cross_args[@]+"${cmake_cross_args[@]}"} \
    >configure.log 2>&1 || { tail -n 120 configure.log; exit 1; }
  cmake --build build -j"$jobs" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  cmake --install build >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$dav1d_build"
tar -xjf "$dav1d_archive" --strip-components=1 -C "$dav1d_build"
(
  cd "$dav1d_build"
  if [[ "$host_arch" != "$platform_arch" ]]; then
    cat >"$dav1d_build/cross.ini" <<EOF
[binaries]
c = 'clang'
ar = 'ar'
strip = 'strip'
pkgconfig = 'pkg-config'

[built-in options]
c_args = ['-arch', '$platform_arch', '-mmacosx-version-min=$min_macos']
c_link_args = ['-arch', '$platform_arch', '-mmacosx-version-min=$min_macos']

[host_machine]
system = 'darwin'
cpu_family = '$meson_cpu_family'
cpu = '$platform_arch'
endian = 'little'
EOF
    meson setup build \
      --cross-file "$dav1d_build/cross.ini" \
      --prefix="$dav1d_prefix" \
      --libdir=lib \
      --default-library=static \
      --buildtype=release \
      -Denable_tools=false \
      -Denable_tests=false \
      -Denable_examples=false \
      -Denable_docs=false \
      >configure.log 2>&1 || { tail -n 120 configure.log; exit 1; }
  else
    CC=clang \
    CFLAGS="-arch $platform_arch -mmacosx-version-min=$min_macos" \
    LDFLAGS="-arch $platform_arch -mmacosx-version-min=$min_macos" \
    meson setup build \
      --prefix="$dav1d_prefix" \
      --libdir=lib \
      --default-library=static \
      --buildtype=release \
      -Denable_tools=false \
      -Denable_tests=false \
      -Denable_examples=false \
      -Denable_docs=false \
      >configure.log 2>&1 || { tail -n 120 configure.log; exit 1; }
  fi
  ninja -C build >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  ninja -C build install >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$ffmpeg_build"
tar -xzf "$ffmpeg_archive" --strip-components=1 -C "$ffmpeg_build"
(
  cd "$ffmpeg_build"
  ffmpeg_cross_args=()
  if [[ "$host_arch" != "$platform_arch" ]]; then
    ffmpeg_cross_args=(
      --enable-cross-compile
      --arch="$ffmpeg_arch"
      --target-os=darwin
      --cc=clang
      --cxx=clang++
    )
  fi
  PKG_CONFIG_PATH="$libvpx_prefix/lib/pkgconfig:$svtav1_prefix/lib/pkgconfig:$dav1d_prefix/lib/pkgconfig" \
  PKG_CONFIG_LIBDIR="$libvpx_prefix/lib/pkgconfig:$svtav1_prefix/lib/pkgconfig:$dav1d_prefix/lib/pkgconfig" \
  ./configure \
    --prefix="$ffmpeg_build/out" \
    ${ffmpeg_cross_args[@]+"${ffmpeg_cross_args[@]}"} \
    --disable-everything \
    --disable-doc \
    --disable-debug \
    --disable-network \
    --disable-autodetect \
    --enable-static \
    --disable-shared \
    --pkg-config-flags=--static \
    --enable-libvpx \
    --enable-libsvtav1 \
    --enable-libdav1d \
    --enable-avfoundation \
    --enable-videotoolbox \
    --enable-appkit \
    --enable-coreimage \
    --enable-indev=avfoundation \
    --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le \
    --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le,pcm_s32le,pcm_f32le \
    --enable-demuxer=rawvideo,ivf,obu,pcm_s16le \
    --enable-muxer=ivf,yuv4mpegpipe,rawvideo,pcm_s16le \
    --enable-parser=vp8,vp9,av1 \
    --enable-bsf=av1_frame_split,vp9_superframe_split \
    --enable-hwaccel=vp9_videotoolbox,av1_videotoolbox \
    --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload,fps,setpts \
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
  make -j"$jobs" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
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
if [[ -f "$svtav1_build/LICENSE.md" ]]; then
  cp "$svtav1_build/LICENSE.md" "$dest/SVT-AV1-LICENSE.md"
fi
if [[ -f "$dav1d_build/COPYING" ]]; then
  cp "$dav1d_build/COPYING" "$dest/DAV1D-LICENSE.txt"
fi
cat >"$dest/BUILD.txt" <<EOF
DeskPeer minimal macOS FFmpeg runtime
Architecture: $platform_arch
Minimum macOS: $min_macos
FFmpeg source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpeg_commit
FFmpeg source archive SHA-256: $ffmpeg_sha256
libvpx source: https://github.com/webmproject/libvpx/tree/v1.15.0
libvpx source archive SHA-256: $libvpx_sha256
SVT-AV1 source: https://gitlab.com/AOMediaCodec/SVT-AV1/-/tags/v${svtav1_version}
SVT-AV1 source archive SHA-256: $svtav1_sha256
dav1d source: https://code.videolan.org/videolan/dav1d/-/tags/${dav1d_version}
dav1d source archive SHA-256: $dav1d_sha256
Build: static FFmpeg linked with static libvpx, SVT-AV1, and dav1d; AVFoundation video/audio input, VideoToolbox VP9/AV1 hardware decode (hwdownload), rawvideo & PCM decoders/encoders, libsvtav1 AV1 and libvpx VP8/VP9 encoders, libdav1d & native VP8/VP9/AV1 decoders, IVF, Y4M, rawvideo, and s16le PCM muxers & demuxers, AV1/VP9 bitstream filters, and fps/setpts filters
License: FFmpeg LGPL-2.1-or-later; libvpx BSD; SVT-AV1 BSD-3-Clause-Clear/AOM-Patent; dav1d BSD-2-Clause
EOF

actual_arch="$(lipo -archs "$dest/ffmpeg")"
if [[ " $actual_arch " != *" $platform_arch "* ]]; then
  echo "FFmpeg architecture is '$actual_arch', want $platform_arch" >&2
  exit 1
fi
otool_deps="$(otool -L "$dest/ffmpeg" | awk 'NR > 1 {print $1}')"
if printf '%s\n' "$otool_deps" | grep -Ev '^(/usr/lib/|/System/Library/)'; then
  echo "FFmpeg has a non-system dynamic dependency" >&2
  exit 1
fi
if printf '%s\n' "$otool_deps" | grep '^/System/Library/' | grep -Ev '^/System/Library/Frameworks/(VideoToolbox|CoreMedia|CoreVideo|AudioToolbox|AVFoundation|AppKit|CoreImage|CoreFoundation|CoreGraphics|Metal|CoreAudio|CoreServices|Foundation|QuartzCore|Security|IOKit)\.framework/'; then
  echo "FFmpeg links an unexpected macOS framework" >&2
  exit 1
fi
for fw in VideoToolbox CoreMedia CoreVideo AVFoundation CoreFoundation; do
  printf '%s\n' "$otool_deps" | grep -Fq "/System/Library/Frameworks/${fw}.framework/"
done
if [[ "$(uname -m)" == "$platform_arch" ]]; then
  "$dest/ffmpeg" -hide_banner -devices | grep -F avfoundation
  "$dest/ffmpeg" -hide_banner -encoders | grep -F libsvtav1
  "$dest/ffmpeg" -hide_banner -encoders | grep -F libvpx-vp9
  "$dest/ffmpeg" -hide_banner -encoders | grep -F 'libvpx VP8'
  "$dest/ffmpeg" -hide_banner -encoders | grep -E ' rawvideo '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' libdav1d '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' rawvideo '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' pcm_f32le '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' vp8 '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' vp9 '
  "$dest/ffmpeg" -hide_banner -decoders | grep -E ' av1 '
  "$dest/ffmpeg" -hide_banner -hwaccels | grep -Fi videotoolbox
  "$dest/ffmpeg" -hide_banner -h decoder=vp9 | grep -Fi videotoolbox
  "$dest/ffmpeg" -hide_banner -h decoder=av1 | grep -Fi videotoolbox
  "$dest/ffmpeg" -hide_banner -filters | grep -E ' hwdownload '
  "$dest/ffmpeg" -hide_banner -filters | grep -E ' fps '
  "$dest/ffmpeg" -hide_banner -filters | grep -E ' setpts '
  "$dest/ffmpeg" -hide_banner -muxers | grep -E ' ivf '
  "$dest/ffmpeg" -hide_banner -muxers | grep -E ' yuv4mpegpipe '
  "$dest/ffmpeg" -hide_banner -muxers | grep -E ' rawvideo '
  "$dest/ffmpeg" -hide_banner -muxers | grep -E ' s16le '
  "$dest/ffmpeg" -hide_banner -bsfs | grep -Eq '(^|[[:space:]])av1_frame_split($|[[:space:]])'
  "$dest/ffmpeg" -hide_banner -bsfs | grep -Eq '(^|[[:space:]])vp9_superframe_split($|[[:space:]])'
  smoke_ivf="$(mktemp)"
  smoke_y4m="$(mktemp)"
  smoke_nv12="$(mktemp)"
  smoke_rgba="$(mktemp)"
  trap 'rm -f "$smoke_ivf" "$smoke_y4m" "$smoke_nv12" "$smoke_rgba"' EXIT
  "$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format nv12 -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx -pix_fmt yuv420p -deadline realtime -cpu-used 8 -b:v 1000000 -f ivf "$smoke_ivf"
  dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
  "$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format nv12 -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx-vp9 -profile:v 0 -pix_fmt yuv420p -deadline realtime -cpu-used 7 -b:v 1000000 -f ivf "$smoke_ivf"
  dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
  "$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format nv12 -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p" -fps_mode passthrough -c:v libsvtav1 -pix_fmt yuv420p -preset 9 -svtav1-params rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:fps-num=30:fps-denom=1 -b:v 1000000 -f ivf "$smoke_ivf"
  dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
  "$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -f yuv4mpegpipe -pix_fmt yuv420p "$smoke_y4m"
  head -c 9 "$smoke_y4m" | grep -Fq YUV4MPEG2
  "$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -vf "scale=320:180:flags=fast_bilinear,format=nv12" -f rawvideo -pix_fmt nv12 "$smoke_nv12"
  test "$(wc -c < "$smoke_nv12")" -eq $((320 * 180 * 3 / 2 * 2))
  "$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709,format=rgba" -f rawvideo -pix_fmt rgba "$smoke_rgba"
  test "$(wc -c < "$smoke_rgba")" -eq $((320 * 180 * 4 * 2))
  rm -f "$smoke_ivf" "$smoke_y4m" "$smoke_nv12" "$smoke_rgba"
else
  nm_syms="$(nm "$dest/ffmpeg")"
  for sym in \
    _ff_avfoundation_demuxer \
    _ff_libsvtav1_encoder \
    _ff_libvpx_vp9_encoder \
    _ff_libvpx_vp8_encoder \
    _ff_libdav1d_decoder \
    _ff_av1_videotoolbox_hwaccel \
    _ff_vp9_videotoolbox_hwaccel \
    _ff_rawvideo_encoder \
    _ff_rawvideo_decoder \
    _ff_rawvideo_muxer \
    _ff_av1_frame_split_bsf \
    _ff_vp9_superframe_split_bsf; do
    printf '%s\n' "$nm_syms" | grep -Fq "$sym" || {
      echo "cross-compiled FFmpeg missing symbol: $sym" >&2
      exit 1
    }
  done
fi

echo "macOS $arch FFmpeg runtime ready: $dest"
shasum -a 256 "$dest/ffmpeg"
