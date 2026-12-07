package main

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/mediaexec"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestHasHardwareAV1Decoder(t *testing.T) {
	if !hasHardwareAV1Decoder(" V....D av1_videotoolbox AV1 (VideoToolbox)") {
		t.Fatal("VideoToolbox AV1 decoder was not detected")
	}
	if !hasHardwareAV1Decoder(" V....D av1_d3d11va AV1 (D3D11VA)") {
		t.Fatal("D3D11VA AV1 decoder was not detected")
	}
	if hasHardwareAV1Decoder(" V..... libdav1d dav1d AV1 decoder\n V....D av1 Alliance for Open Media AV1") {
		t.Fatal("software AV1 decoders were treated as hardware")
	}
}

func TestParseSupportedHardwareDevices(t *testing.T) {
	devices := parseSupportedHardwareDevices("Decoder vp9 [Google VP9]:\n    Supported hardware devices: d3d11va videotoolbox\n")
	if len(devices) != 2 || devices[0] != "d3d11va" || devices[1] != "videotoolbox" {
		t.Fatalf("parseSupportedHardwareDevices = %v", devices)
	}
	if got := selectDesktopHardwareDeviceForOS("windows", devices); got != "d3d11va" {
		t.Fatalf("windows device = %q, want d3d11va", got)
	}
	if got := selectDesktopHardwareDeviceForOS("darwin", devices); got != "videotoolbox" {
		t.Fatalf("darwin device = %q, want videotoolbox", got)
	}
}

func TestSelectDesktopHardwareDeviceForOS(t *testing.T) {
	if got := selectDesktopHardwareDeviceForOS("linux", []string{"vaapi"}); got != "vaapi" {
		t.Fatalf("linux device = %q, want vaapi", got)
	}
	if got := selectDesktopHardwareDeviceForOS("windows", []string{"vaapi"}); got != "" {
		t.Fatalf("windows accepted non-Windows device %q", got)
	}
}

func TestProbeDesktopHardwareDecoderRequiresRuntimeVerification(t *testing.T) {
	prevList := listDecoderHardwareDevicesFn
	prevVerify := verifyDesktopHardwareDecoderFn
	t.Cleanup(func() {
		listDecoderHardwareDevicesFn = prevList
		verifyDesktopHardwareDecoderFn = prevVerify
	})

	listDecoderHardwareDevicesFn = func(_ context.Context, _ string, _ protocol.VideoCodec) []string {
		return []string{"d3d11va", "dxva2"}
	}

	// Unsupported GPU (e.g. GTX/RTX 20xx/older iGPU without AV1 HW decode):
	// FFmpeg still lists d3d11va in -h decoder=av1, but runtime verification fails.
	verifyDesktopHardwareDecoderFn = func(_ context.Context, _ string, _ protocol.VideoCodec, _ string) bool {
		return false
	}
	if got := probeDesktopHardwareDecoderForOS(context.Background(), "windows", "ffmpeg", protocol.VideoCodecAV1); got != "" {
		t.Fatalf("probeDesktopHardwareDecoderForOS returned %q despite failed runtime verification, want empty", got)
	}

	// If primary candidate fails but secondary candidate succeeds, select the verified one.
	verifyDesktopHardwareDecoderFn = func(_ context.Context, _ string, _ protocol.VideoCodec, device string) bool {
		return device == "dxva2"
	}
	if got := probeDesktopHardwareDecoderForOS(context.Background(), "windows", "ffmpeg", protocol.VideoCodecAV1); got != "dxva2" {
		t.Fatalf("probeDesktopHardwareDecoderForOS returned %q, want dxva2", got)
	}
}

func TestHasValidY4MFrame(t *testing.T) {
	if hasValidY4MFrame(nil) {
		t.Fatal("empty output must not be treated as valid Y4M frame")
	}
	if hasValidY4MFrame([]byte("YUV4MPEG2 W320 H180 F30:1 Ip A0:0 C420jpeg\n")) {
		t.Fatal("header-only Y4M without FRAME payload must fail verification")
	}
	if hasValidY4MFrame([]byte("YUV4MPEG2 W320 H180 F30:1 Ip A0:0 C420jpeg\nFRAME\n")) {
		t.Fatal("empty FRAME payload must fail verification")
	}
	if !hasValidY4MFrame([]byte("YUV4MPEG2 W320 H180 F30:1 Ip A0:0 C420jpeg\nFRAME\n\x80")) {
		t.Fatal("valid Y4M header + FRAME + pixel byte should pass verification")
	}
}

func TestEmbeddedHardwareProbeBitstreamsDecodeAndRejectUnsupportedHW(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Unsupported hardware device must fail strict runtime verification.
	if verifyDesktopHardwareDecoder(ctx, ffmpeg, protocol.VideoCodecAV1, "nonexistent_hwaccel") {
		t.Fatal("nonexistent hardware device unexpectedly passed verification")
	}

	// Embedded 320x180 AV1 and VP9 probe frames must decode cleanly via software decoders.
	for _, tc := range []struct {
		codec   protocol.VideoCodec
		decoder string
	}{
		{protocol.VideoCodecAV1, "libdav1d"},
		{protocol.VideoCodecVP9, "vp9"},
	} {
		cmd := exec.CommandContext(ctx, ffmpeg,
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-c:v", tc.decoder, "-f", "ivf", "-i", "pipe:0",
			"-frames:v", "1", "-strict", "-1", "-f", "yuv4mpegpipe", "pipe:1",
		)
		cmd.Stdin = bytes.NewReader(hardwareProbeIVF(tc.codec))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("software decode of embedded %s probe failed: %v", tc.codec, err)
		}
		if !hasValidY4MFrame(out) {
			t.Fatalf("software decode of embedded %s probe did not emit valid Y4M frame (len=%d)", tc.codec, len(out))
		}
	}
}

func TestHasRawVideoMuxerAndProbeArgsSync(t *testing.T) {
	muxers := "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n  E  ivf             On2 IVF\n  E  rawvideo        raw video\n  E  yuv4mpegpipe    YUV4MPEG pipe\n"
	if !hasRawVideoMuxer(muxers) {
		t.Fatal("expected rawvideo muxer to be detected")
	}
	if hasRawVideoMuxer("File formats:\n  D  rawvideo        raw video\n  E  yuv4mpegpipe    YUV4MPEG pipe\n") {
		t.Fatal("demux-only rawvideo must not be treated as rawvideo muxer")
	}
	if hasRawVideoMuxer("File formats:\n  E  yuv4mpegpipe    YUV4MPEG pipe\n") {
		t.Fatal("missing rawvideo muxer must return false")
	}
	encoders := "Encoders:\n V..... = Video\n ------\n VF...D rawvideo             raw video\n V....D wrapped_avframe      AVFrame to AVPacket passthrough\n"
	if !hasRawVideoEncoder(encoders) {
		t.Fatal("expected rawvideo encoder to be detected")
	}
	if hasRawVideoEncoder("Encoders:\n V....D wrapped_avframe      AVFrame to AVPacket passthrough\n") {
		t.Fatal("missing rawvideo encoder must return false")
	}

	rawArgs := strings.Join(videoHardwareProbeArgsForRawVideo(protocol.VideoCodecAV1, "d3d11va", true), " ")
	for _, want := range []string{
		"-hwaccel d3d11va",
		"-hwaccel_output_format d3d11",
		"-vf hwdownload,format=nv12,scale=64:64:flags=fast_bilinear",
		"-frames:v 1",
		"-threads 1 -flush_packets 1 -f rawvideo -pix_fmt nv12 pipe:1",
	} {
		if !strings.Contains(rawArgs, want) {
			t.Fatalf("rawvideo HW probe args missing %q: %s", want, rawArgs)
		}
	}
	if strings.Contains(rawArgs, "yuv4mpegpipe") {
		t.Fatalf("rawvideo HW probe args unexpectedly contain yuv4mpegpipe: %s", rawArgs)
	}

	y4mArgs := strings.Join(videoHardwareProbeArgsForRawVideo(protocol.VideoCodecVP9, "videotoolbox", false), " ")
	for _, want := range []string{
		"-hwaccel videotoolbox",
		"-hwaccel_output_format videotoolbox_vld",
		"-vf hwdownload,format=nv12,format=yuv420p",
		"-frames:v 1",
		"-strict -1 -f yuv4mpegpipe pipe:1",
	} {
		if !strings.Contains(y4mArgs, want) {
			t.Fatalf("Y4M fallback HW probe args missing %q: %s", want, y4mArgs)
		}
	}
	if strings.Contains(y4mArgs, "rawvideo") {
		t.Fatalf("Y4M fallback HW probe args unexpectedly contain rawvideo: %s", y4mArgs)
	}
}

func TestVerifyDesktopHardwareDecoderRawVideoAndY4MFallback(t *testing.T) {
	ffmpeg, err := mediaexec.FindFFmpeg()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if !probeDesktopRawVideoMuxer(ctx, ffmpeg) {
		t.Skip("local ffmpeg lacks rawvideo muxer/encoder")
	}
	if dev, ok := desktopHardwareDecodeDevice(protocol.VideoCodecVP9); ok && dev != "" {
		if !verifyDesktopHardwareDecoderWithRawVideo(ctx, ffmpeg, protocol.VideoCodecVP9, dev, true) {
			t.Fatalf("rawvideo NV12 HW probe failed for verified VP9 device %q", dev)
		}
		if !verifyDesktopHardwareDecoderWithRawVideo(ctx, ffmpeg, protocol.VideoCodecVP9, dev, false) {
			t.Fatalf("Y4M fallback HW probe failed for verified VP9 device %q", dev)
		}
	}
}

func TestResolveDesktopDecoderBackendSkipsDarwinVP9InAutoMode(t *testing.T) {
	// macOS Auto + VP9 skips VideoToolbox (VTDecoderXPCService) in favor of lower-latency SW decode.
	if dev, ok := resolveDesktopDecoderBackendForCodec("darwin", desktopDecoderModeAuto, protocol.VideoCodecVP9, false, "videotoolbox", true); !ok || dev != "" {
		t.Fatalf("darwin Auto VP9 = (%q, %v), want (\"\", true)", dev, ok)
	}
	// Explicit Hardware mode on macOS VP9 still honors VideoToolbox.
	if dev, ok := resolveDesktopDecoderBackendForCodec("darwin", desktopDecoderModeHardware, protocol.VideoCodecVP9, false, "videotoolbox", true); !ok || dev != "videotoolbox" {
		t.Fatalf("darwin Hardware VP9 = (%q, %v), want (\"videotoolbox\", true)", dev, ok)
	}
	// macOS Auto + AV1 keeps real Apple Silicon VideoToolbox HW decode.
	if dev, ok := resolveDesktopDecoderBackendForCodec("darwin", desktopDecoderModeAuto, protocol.VideoCodecAV1, false, "videotoolbox", true); !ok || dev != "videotoolbox" {
		t.Fatalf("darwin Auto AV1 = (%q, %v), want (\"videotoolbox\", true)", dev, ok)
	}
	// Windows Auto + VP9 keeps D3D11VA HW decode.
	if dev, ok := resolveDesktopDecoderBackendForCodec("windows", desktopDecoderModeAuto, protocol.VideoCodecVP9, false, "d3d11va", true); !ok || dev != "d3d11va" {
		t.Fatalf("windows Auto VP9 = (%q, %v), want (\"d3d11va\", true)", dev, ok)
	}
}
