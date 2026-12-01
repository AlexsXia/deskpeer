# Minimal FFmpeg runtime with libvpx

DeskPeer ships purpose-built FFmpeg runtimes instead of the full
FFmpeg-Builds runtime. Windows uses the checked-in shared archive; macOS
Release CI builds an architecture-specific static binary and embeds it in
`DeskPeerAgent.app`.

## Source and license

- Source: <https://github.com/FFmpeg/FFmpeg/tree/8524289d26289716f667e3386378a02c69272332>
- Source archive SHA-256: `8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357`
- Checked-in runtime archive SHA-256: `e0bcb4418de81144aac96b1327901f1032dee176c4f90cbbe4c6b7182349f3c3`
- License: LGPL-2.1-or-later. See `LICENSE.txt` and `FFMPEG-LICENSE.md`.
- `libwinpthread-1.dll` comes from the mingw-w64 UCRT toolchain used for the
  build. Its license is included as `libwinpthread-COPYING.txt`.

## Components

The runtime contains only the components used by DeskPeer:

- `gdigrab` for Windows desktop capture and `avfoundation` for macOS capture
- libvpx VP9/VP8 software encoders
- Native VP9/VP8/AV1 decoders
- `scale` and `format` filters
- IVF/OBU demuxers and IVF muxer
- `yuv4mpegpipe` muxer and `wrapped_avframe` encoder
- Pipe and file protocols

Screen video has no JPEG fallback; both runtimes must provide the RTP codecs.

## Toolchains

The checked-in archive was cross-built with Homebrew mingw-w64 12.0.0_3
(`x86_64-w64-mingw32-gcc` 15.1.0) and NASM 2.16.03. The PowerShell script
below uses MSYS2 UCRT64 for reproducible Windows builds and may produce a
different but equivalent archive.

## Regenerate

Install the MSYS2 UCRT64 toolchain packages:

```powershell
C:\msys64\usr\bin\pacman.exe -S --needed make diffutils `
  mingw-w64-ucrt-x86_64-gcc `
  mingw-w64-ucrt-x86_64-nasm `
  mingw-w64-ucrt-x86_64-pkgconf `
  mingw-w64-ucrt-x86_64-libvpx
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

The runtime must retain the exact VP9/VP8 path. Verify the log or
`video.status.transport` says `vp9-rtp`/`vp8-rtp`, not only that a picture
appears.

The current archive was built with the Homebrew mingw-w64 cross toolchain and
verified for these components:

```text
libvpx-vp9/libvpx -> IVF pipe
IVF pipe -> libvpx/vp9/av1 decoder -> yuv4mpegpipe
```

The VP9 encoder/IVF path and the VP9 RTP round-trip were tested on macOS with
the same FFmpeg codec configuration; the Windows archive is self-contained and
does not require a separate libvpx DLL.

## Adding future codecs

Keep this build extensible. AV1 encoding is intentionally optional: the runtime
includes an AV1 decoder, while an AV1 encoder is advertised only when the
platform FFmpeg exposes one (for example `libsvtav1` on macOS). Add only the
required configure components, regenerate the archive, update the SHA-256, and
rerun the VP9/VP8 and feature-specific tests. Do not return to the full 160 MiB
runtime by default.
