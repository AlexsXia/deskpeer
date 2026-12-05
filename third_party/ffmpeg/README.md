# Minimal FFmpeg runtime with libvpx, SVT-AV1 and dav1d

DeskPeer ships purpose-built FFmpeg runtimes instead of the full
FFmpeg-Builds runtime. Windows uses the checked-in shared archive; macOS
Release CI builds an architecture-specific static binary and embeds it in
`DeskPeerAgent.app`.

## Source and license

- FFmpeg source: <https://github.com/FFmpeg/FFmpeg/tree/8524289d26289716f667e3386378a02c69272332>
- FFmpeg source archive SHA-256: `8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357`
- Checked-in runtime archive SHA-256: `92247cfbecb85d0f5a38276a9b84eadfb2f1aedea324465f077b4f47301a8b0e`
- libvpx source: <https://github.com/webmproject/libvpx/tree/v1.17.0>
- SVT-AV1 source: <https://gitlab.com/AOMediaCodec/SVT-AV1/-/tree/v4.3.1>
- dav1d source: <https://code.videolan.org/videolan/dav1d/-/tree/1.5.5>
- FFmpeg license: LGPL-2.1-or-later. See `LICENSE.txt` and `FFMPEG-LICENSE.md`.
- libvpx license: BSD-3-Clause. See `LIBVPX-LICENSE.txt`.
- SVT-AV1 license: BSD-3-Clause-Clear. See `SVT-AV1-LICENSE.md`.
- dav1d license: BSD-2-Clause. See `DAV1D-LICENSE.txt`.
- `libwinpthread-1.dll` comes from the mingw-w64 UCRT toolchain used for the
  build. Its license is included as `libwinpthread-COPYING.txt`.

## Components

The runtime contains only the components used by DeskPeer:

- `gdigrab` for Windows desktop capture and `avfoundation` for macOS capture
- libvpx VP9/VP8 software encoders
- libsvtav1 AV1 software encoder
- Native VP9/VP8 decoders, libdav1d AV1 decoder, and the generic AV1 decoder
- D3D11VA hardware decoders for AV1 and VP9, with `hwdownload`
- `scale`, `format`, and `hwdownload` filters
- IVF/OBU demuxers and IVF muxer
- `yuv4mpegpipe` muxer and `wrapped_avframe` encoder
- Pipe and file protocols

Screen video has no JPEG fallback; both runtimes must provide the RTP codecs.
Hardware decoding is optional at runtime: DeskPeer exposes the hardware option
only when FFmpeg reports a real D3D11VA device for the active codec.

## Toolchains

The checked-in Windows archive was built with MSYS2 UCRT64:

- GCC 16.1.0
- NASM 3.01
- pkgconf 2.5.1
- libvpx 1.17.0
- SVT-AV1 4.3.1
- dav1d 1.5.5

The PowerShell script below reproduces the shared runtime. Use the matching
UCRT64 packages so `pkg-config` resolves the same external libraries.

## Regenerate

Install the MSYS2 UCRT64 toolchain packages:

```powershell
C:\msys64\usr\bin\pacman.exe -S --needed make diffutils `
  mingw-w64-ucrt-x86_64-gcc `
  mingw-w64-ucrt-x86_64-nasm `
  mingw-w64-ucrt-x86_64-pkgconf `
  mingw-w64-ucrt-x86_64-libvpx `
  mingw-w64-ucrt-x86_64-svt-av1 `
  mingw-w64-ucrt-x86_64-dav1d
```

Then run:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\build-ffmpeg-minimal.ps1
```

The script writes:

```text
third_party/ffmpeg/deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip
third_party/ffmpeg/deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip.sha256
```

Update `defaultArchiveSHA256` in `cmd/deskpeer-mediaprep/main.go` after changing
the archive, then run:

```powershell
go test ./cmd/deskpeer-mediaprep
go run ./cmd/deskpeer-mediaprep -dest build\ffmpeg-minimal-prepared
go test ./...
go vet ./...
```

## macOS runtime

macOS does not use a checked-in zip. Release CI runs:

```sh
bash tools/build-ffmpeg-minimal-macos.sh arm64 /path/to/ffmpeg-arm64
bash tools/build-ffmpeg-minimal-macos.sh amd64 /path/to/ffmpeg-amd64
```

Each output directory contains a static `ffmpeg`, its licenses, and build
metadata. Pass the parent directory to buildprep:

```sh
go run ./cmd/deskpeer-buildprep \
  -targets darwin/arm64,darwin/amd64 \
  -macos-ffmpeg-root /path/to/ffmpeg-runtime-root
```

The runtime is copied to
`DeskPeerAgent.app/Contents/Resources/ffmpeg/` and signed with the app.

## Verification

Check the software RTP path first: `video.status.transport` must say
`vp9-rtp` or `vp8-rtp`, not only that a picture appears.

For Windows hardware decode, verify the bundled runtime on a machine with a
D3D11VA-capable GPU:

```powershell
.\ffmpeg.exe -hwaccels
.\ffmpeg.exe -h decoder=vp9
.\ffmpeg.exe -h decoder=av1
```

`vp9` and `av1` should report `Supported hardware devices: d3d11va`; VP8 must
not report a hardware device. The release smoke test still covers the
libvpx/libsvtav1 software encode and IVF decode paths.

## Adding future codecs

Keep this build extensible. AV1 encoding is included through libsvtav1, while
hardware decoding is exposed only when the bundled FFmpeg reports a usable
device. Add only the required configure components, regenerate the archive,
update the SHA-256 and source notice, and rerun the VP9/VP8/AV1 plus
feature-specific tests. Do not return to the full 160 MiB runtime by default.
