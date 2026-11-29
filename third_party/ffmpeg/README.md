# Minimal FFmpeg runtime

DeskPeer ships a purpose-built Windows FFmpeg runtime instead of the full
FFmpeg-Builds runtime. The full shared build was about 160 MiB uncompressed;
the checked-in minimal archive is about 2.4 MiB and extracts to about 6.2 MiB.

## Source and license

- Source: <https://github.com/FFmpeg/FFmpeg/tree/8524289d26289716f667e3386378a02c69272332>
- Source archive SHA-256: `8ccad4278bdf771b8de0449fbcb01b00f4a9efa68a23badb83ae5f4ddda54357`
- Checked-in runtime archive SHA-256: `4ef49dd0835b228794bb892a58c35302e940a35e2cbff1549cd00c3e8453d91d`
- License: LGPL-2.1-or-later. See `LICENSE.txt` and `FFMPEG-LICENSE.md`.
- `libwinpthread-1.dll` comes from MSYS2 UCRT64. Its license is included as
  `libwinpthread-COPYING.txt`.

## Components

The runtime contains only the components used by DeskPeer:

- `gdigrab` for Windows desktop capture
- Media Foundation `h264_mf` hardware encoder
- Native H.264 decoder
- `scale` and `format` filters
- Raw H.264 demuxer and muxer
- `yuv4mpegpipe` muxer and `wrapped_avframe` encoder
- Pipe and file protocols
- `h264_mp4toannexb` bitstream filter and H.264 parser

JPEG fallback is implemented with Go's standard `image/jpeg` package and does
not require an FFmpeg MJPEG codec.

## Regenerate

Install the MSYS2 UCRT64 toolchain packages:

```powershell
C:\msys64\usr\bin\pacman.exe -S --needed make diffutils `
  mingw-w64-ucrt-x86_64-gcc `
  mingw-w64-ucrt-x86_64-nasm `
  mingw-w64-ucrt-x86_64-pkgconf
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

## Verification

The runtime must retain the exact H.264 path. A JPEG fallback can make the app
look healthy even when FFmpeg is incomplete, so verify the log or
`video.status.transport` says `video-h264`, not only that a picture appears.

The current archive was verified with a real Windows pipeline:

```text
gdigrab -> h264_mf -> raw H.264 pipe -> h264 decoder -> yuv4mpegpipe
```

The decoded Y4M output was byte-identical to the output from the previous full
FFmpeg 8.1 runtime for the same encoded capture.

## Adding future codecs

Keep this build extensible. For example, H.265 playback needs the `hevc`
decoder and HEVC parser; session recording may need MP4 muxing and audio
encoders. Add only the required configure components, regenerate the archive,
update the SHA-256, and rerun the H.264 and feature-specific tests. Do not
return to the full 160 MiB runtime by default.
