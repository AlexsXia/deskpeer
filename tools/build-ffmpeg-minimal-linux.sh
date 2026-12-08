#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: $0 <amd64|arm64> <output-dir>" >&2
  exit 2
fi

arch="$1"
dest="$2"
case "$arch" in
  amd64) libvpx_target="x86_64-linux-gcc" ;;
  arm64) libvpx_target="arm64-linux-gcc" ;;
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
ffnvcodec_version="12.1.14.1"
ffnvcodec_url="https://github.com/FFmpeg/nv-codec-headers/releases/download/n${ffnvcodec_version}/nv-codec-headers-${ffnvcodec_version}.tar.gz"
ffnvcodec_sha256="043e46265517855f13bcb98b3a225b2761b2a83983b1645fa1d05876f1c3a781"
jobs="$(nproc 2>/dev/null || echo 4)"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
build_root="${DESKPEER_LINUX_FFMPEG_BUILD_ROOT:-$repo_root/build/linux-ffmpeg-$arch}"
source_dir="$build_root/source"
libvpx_build="$build_root/libvpx-$arch"
libvpx_prefix="$libvpx_build/prefix"
svtav1_build="$build_root/svtav1-$arch"
svtav1_prefix="$svtav1_build/prefix"
dav1d_build="$build_root/dav1d-$arch"
dav1d_prefix="$dav1d_build/prefix"
ffnvcodec_build="$build_root/ffnvcodec-$arch"
ffnvcodec_prefix="$ffnvcodec_build/prefix"
ffmpeg_build="$build_root/ffmpeg-$arch"

download_verified() {
  local url="$1" target="$2" expected="$3"
  if [[ -f "$target" ]]; then
    local actual
    actual="$(sha256sum "$target" | awk '{print $1}')"
    if [[ "$actual" == "$expected" ]]; then
      return
    fi
    rm -f "$target"
  fi
  curl -L --fail --retry 3 --output "$target" "$url"
  local actual
  actual="$(sha256sum "$target" | awk '{print $1}')"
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
ffnvcodec_archive="$source_dir/nv-codec-headers-${ffnvcodec_version}.tar.gz"
download_verified "$ffmpeg_url" "$ffmpeg_archive" "$ffmpeg_sha256"
download_verified "$libvpx_url" "$libvpx_archive" "$libvpx_sha256"
download_verified "$svtav1_url" "$svtav1_archive" "$svtav1_sha256"
download_verified "$dav1d_url" "$dav1d_archive" "$dav1d_sha256"
download_verified "$ffnvcodec_url" "$ffnvcodec_archive" "$ffnvcodec_sha256"

reset_under_root "$libvpx_build"
tar -xzf "$libvpx_archive" --strip-components=1 -C "$libvpx_build"
(
  cd "$libvpx_build"
  CFLAGS="-fPIC" CXXFLAGS="-fPIC" \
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
  cmake -S . -B build \
    -DCMAKE_BUILD_TYPE=Release \
    -DBUILD_SHARED_LIBS=OFF \
    -DBUILD_APPS=OFF \
    -DBUILD_TESTING=OFF \
    -DCMAKE_INSTALL_LIBDIR=lib \
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
    -DCMAKE_INSTALL_PREFIX="$svtav1_prefix" \
    >configure.log 2>&1 || { tail -n 120 configure.log; echo "--- CMakeError.log ---"; tail -n 80 build/CMakeFiles/CMakeError.log 2>/dev/null || true; exit 1; }
  cmake --build build -j"$jobs" >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  cmake --install build >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$dav1d_build"
tar -xjf "$dav1d_archive" --strip-components=1 -C "$dav1d_build"
(
  cd "$dav1d_build"
  meson setup build \
    --prefix="$dav1d_prefix" \
    --libdir=lib \
    --default-library=static \
    --buildtype=release \
    -Denable_tools=false \
    -Denable_tests=false \
    -Denable_examples=false \
    -Denable_docs=false \
    >configure.log 2>&1 || { tail -n 120 configure.log; echo "--- meson-log.txt ---"; tail -n 80 build/meson-logs/meson-log.txt 2>/dev/null || true; exit 1; }
  ninja -C build >make.log 2>&1 || { tail -n 160 make.log; exit 1; }
  ninja -C build install >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

reset_under_root "$ffnvcodec_build"
tar -xzf "$ffnvcodec_archive" --strip-components=1 -C "$ffnvcodec_build"
(
  cd "$ffnvcodec_build"
  make PREFIX="$ffnvcodec_prefix" install >install.log 2>&1 || { tail -n 100 install.log; exit 1; }
)

for pkg in libva libva-drm; do
  if ! pkg-config --exists "$pkg"; then
    echo "missing required pkg-config package: $pkg" >&2
    exit 1
  fi
done
va_include_dirs="$(pkg-config --cflags-only-I libva libva-drm | sed 's/-I//g')"
for hdr in va/va.h va/va_drm.h; do
  found=0
  for dir in $va_include_dirs /usr/include; do
    if [[ -f "$dir/$hdr" ]]; then
      found=1
      break
    fi
  done
  if [[ "$found" -ne 1 ]]; then
    echo "missing required VA-API header: $hdr" >&2
    exit 1
  fi
done

xcb_static_pc="$build_root/xcb-static-pc"
reset_under_root "$xcb_static_pc"
cc_bin="${CC:-gcc}"
for pkg in xcb xcb-shm xcb-xfixes xcb-shape; do
  if ! pkg-config --exists "$pkg"; then
    echo "missing required pkg-config package: $pkg" >&2
    exit 1
  fi
  ver="$(pkg-config --modversion "$pkg")"
  cflags="$(pkg-config --cflags "$pkg")"
  static_libs=""
  for tok in $(pkg-config --static --libs "$pkg"); do
    case "$tok" in
      -lxcb|-lxcb-*|-lXau|-lXdmcp)
        libname="lib${tok#-l}.a"
        archive="$("$cc_bin" -print-file-name="$libname")"
        if [[ -z "$archive" || "$archive" == "$libname" || ! -f "$archive" ]]; then
          echo "missing static archive for $tok ($libname)" >&2
          exit 1
        fi
        static_libs="$static_libs -l:$libname"
        ;;
      -lbsd|-lmd)
        libname="lib${tok#-l}.a"
        archive="$("$cc_bin" -print-file-name="$libname")"
        if [[ -n "$archive" && "$archive" != "$libname" && -f "$archive" ]]; then
          static_libs="$static_libs -l:$libname"
        else
          static_libs="$static_libs $tok"
        fi
        ;;
      *)
        static_libs="$static_libs $tok"
        ;;
    esac
  done
  cat >"$xcb_static_pc/${pkg}.pc" <<EOF
Name: $pkg
Description: Static XCB wrapper for $pkg
Version: $ver
Cflags: $cflags
Libs:$static_libs
EOF
done

reset_under_root "$ffmpeg_build"
tar -xzf "$ffmpeg_archive" --strip-components=1 -C "$ffmpeg_build"
(
  cd "$ffmpeg_build"
  PKG_CONFIG_PATH="$xcb_static_pc:$libvpx_prefix/lib/pkgconfig:$svtav1_prefix/lib/pkgconfig:$dav1d_prefix/lib/pkgconfig:$ffnvcodec_prefix/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}" \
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
    --enable-libxcb \
    --enable-libxcb-shm \
    --enable-libxcb-xfixes \
    --enable-libxcb-shape \
    --enable-indev=xcbgrab \
    --enable-libvpx \
    --enable-libsvtav1 \
    --enable-libdav1d \
    --enable-vaapi \
    --enable-ffnvcodec \
    --enable-nvenc \
    --enable-encoder=libsvtav1,libvpx_vp8,libvpx_vp9,rawvideo,wrapped_avframe,pcm_s16le,av1_vaapi,av1_nvenc \
    --enable-decoder=rawvideo,libdav1d,vp8,vp9,av1,bmp,pcm_s16le,pcm_s32le,pcm_f32le \
    --enable-demuxer=rawvideo,ivf,obu,yuv4mpegpipe,pcm_s16le \
    --enable-muxer=ivf,yuv4mpegpipe,rawvideo,pcm_s16le \
    --enable-parser=vp8,vp9,av1 \
    --enable-bsf=av1_frame_split,vp9_superframe_split \
    --enable-hwaccel=av1_vaapi,vp9_vaapi \
    --enable-filter=scale,format,buffer,buffersink,aresample,hwdownload,hwupload,fps,setpts,scale_vaapi \
    --enable-protocol=pipe,file \
    --disable-iconv \
    --disable-zlib \
    --disable-bzlib \
    --disable-lzma \
    --disable-sdl2 \
    >configure.log 2>&1 || { tail -n 120 configure.log; echo "--- ffbuild/config.log ---"; tail -n 80 ffbuild/config.log 2>/dev/null || true; exit 1; }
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
echo "Dynamic dependencies of $dest/ffmpeg:"
ldd "$dest/ffmpeg"
unexpected_libs="$(ldd "$dest/ffmpeg" | awk '{print $1}' | sed 's|.*/||' | grep '\.so' | grep -Ev '^(linux-vdso\.so\.|ld-linux|libc\.so\.|libm\.so\.|libpthread\.so\.|libdl\.so\.|librt\.so\.|libgcc_s\.so\.|libva\.so\.|libva-drm\.so\.|libdrm\.so\.)' || true)"
if [[ -n "$unexpected_libs" ]]; then
  echo "ERROR: $dest/ffmpeg links unexpected shared libraries: $unexpected_libs" >&2
  exit 1
fi
cp "$ffmpeg_build/COPYING.LGPLv2.1" "$dest/LICENSE.txt"
cp "$ffmpeg_build/LICENSE.md" "$dest/FFMPEG-LICENSE.md"
cp "$libvpx_build/LICENSE" "$dest/LIBVPX-LICENSE.txt"
if [[ -f "$svtav1_build/LICENSE.md" ]]; then
  cp "$svtav1_build/LICENSE.md" "$dest/SVT-AV1-LICENSE.md"
fi
if [[ -f "$dav1d_build/COPYING" ]]; then
  cp "$dav1d_build/COPYING" "$dest/DAV1D-LICENSE.txt"
fi
sed -n '1,/\*\//p' "$ffnvcodec_build/include/ffnvcodec/nvEncodeAPI.h" > "$dest/FFNVCODEC-LICENSE.txt"
test -s "$dest/FFNVCODEC-LICENSE.txt"
cat >"$dest/BUILD.txt" <<EOF
DeskPeer minimal Linux FFmpeg runtime
Architecture: $arch
FFmpeg source: https://github.com/FFmpeg/FFmpeg/tree/$ffmpeg_commit
FFmpeg source archive SHA-256: $ffmpeg_sha256
libvpx source: https://github.com/webmproject/libvpx/tree/v1.15.0
libvpx source archive SHA-256: $libvpx_sha256
SVT-AV1 source: https://gitlab.com/AOMediaCodec/SVT-AV1/-/tags/v${svtav1_version}
SVT-AV1 source archive SHA-256: $svtav1_sha256
dav1d source: https://code.videolan.org/videolan/dav1d/-/tags/${dav1d_version}
dav1d source archive SHA-256: $dav1d_sha256
ffnvcodec source: https://github.com/FFmpeg/nv-codec-headers/releases/tag/n${ffnvcodec_version}
ffnvcodec source archive SHA-256: $ffnvcodec_sha256
Build: FFmpeg with static libvpx, SVT-AV1, and dav1d, pinned ffnvcodec headers, and system libva/libva-drm; xcbgrab (SHM/xfixes/shape) screen capture, VA-API & NVENC AV1 encoders, libsvtav1 AV1 and libvpx VP8/VP9 encoders, rawvideo encoder/muxer, hwdownload/hwupload/scale_vaapi/fps/setpts filters, VA-API AV1/VP9 hardware decode, libdav1d & native VP8/VP9/AV1 decoders, IVF/Y4M/rawvideo/PCM muxers & demuxers, and AV1/VP9 bitstream filters
License: FFmpeg LGPL-2.1-or-later; libvpx BSD; SVT-AV1 BSD-3-Clause-Clear/AOM-Patent; dav1d BSD-2-Clause; ffnvcodec MIT; libva MIT
EOF

"$dest/ffmpeg" -hide_banner -devices | grep -E 'x11grab|xcbgrab'
"$dest/ffmpeg" -hide_banner -encoders | grep -F libsvtav1
"$dest/ffmpeg" -hide_banner -encoders | grep -F libvpx-vp9
"$dest/ffmpeg" -hide_banner -encoders | grep -F 'libvpx VP8'
"$dest/ffmpeg" -hide_banner -encoders | grep -E ' av1_vaapi '
"$dest/ffmpeg" -hide_banner -encoders | grep -E ' av1_nvenc '
"$dest/ffmpeg" -hide_banner -encoders | grep -E ' rawvideo '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' libdav1d '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' vp8 '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' vp9 '
"$dest/ffmpeg" -hide_banner -decoders | grep -E ' av1 '
"$dest/ffmpeg" -hide_banner -hwaccels | grep -Fi vaapi
"$dest/ffmpeg" -hide_banner -h decoder=vp9 | grep -Fi vaapi
"$dest/ffmpeg" -hide_banner -h decoder=av1 | grep -Fi vaapi
"$dest/ffmpeg" -hide_banner -filters | grep -E ' hwdownload '
"$dest/ffmpeg" -hide_banner -filters | grep -E ' hwupload '
"$dest/ffmpeg" -hide_banner -filters | grep -E ' scale_vaapi '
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
"$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx -pix_fmt yuv420p -deadline realtime -cpu-used 10 -slices 4 -b:v 1000000 -minrate 1000000 -maxrate 1000000 -bufsize 1000000 -f ivf "$smoke_ivf"
dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
"$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode vfr -c:v libvpx-vp9 -profile:v 0 -pix_fmt yuv420p -deadline realtime -cpu-used 8 -b:v 1000000 -minrate 1000000 -maxrate 1000000 -bufsize 1000000 -f ivf "$smoke_ivf"
dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
"$dest/ffmpeg" -y -hide_banner -loglevel error -f rawvideo -pixel_format yuv420p -video_size 320x180 -framerate 30 -i /dev/zero -frames:v 2 -an -vf "scale=320:180:flags=bilinear:out_color_matrix=bt709,format=yuv420p" -fps_mode passthrough -c:v libsvtav1 -pix_fmt yuv420p -preset 9 -svtav1-params rc=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:fps-num=30:fps-denom=1 -b:v 1000000 -f ivf "$smoke_ivf"
dd if="$smoke_ivf" bs=4 count=1 2>/dev/null | grep -Fq DKIF
"$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -f yuv4mpegpipe -pix_fmt yuv420p "$smoke_y4m"
head -c 9 "$smoke_y4m" | grep -Fq YUV4MPEG2
"$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -vf "scale=320:180:flags=fast_bilinear,format=nv12" -f rawvideo -pix_fmt nv12 "$smoke_nv12"
test "$(wc -c < "$smoke_nv12")" -eq $((320 * 180 * 3 / 2 * 2))
"$dest/ffmpeg" -y -hide_banner -loglevel error -c:v libdav1d -f ivf -i "$smoke_ivf" -vf "scale=320:180:flags=bilinear:in_color_matrix=bt709,format=rgba" -f rawvideo -pix_fmt rgba "$smoke_rgba"
test "$(wc -c < "$smoke_rgba")" -eq $((320 * 180 * 4 * 2))
rm -f "$smoke_ivf" "$smoke_y4m" "$smoke_nv12" "$smoke_rgba"

echo "Linux $arch FFmpeg runtime ready: $dest"
sha256sum "$dest/ffmpeg"
