//go:build darwin

package main

import (
	"context"
	"errors"
	"image"
	"io"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestVP9CaptureArgsUseLibvpxAndSelectedScreen(t *testing.T) {
	prev := avfoundationScreenIndex
	avfoundationScreenIndex = func(displayIndex int) int {
		if displayIndex == 1 {
			return 2
		}
		return displayIndex
	}
	defer func() { avfoundationScreenIndex = prev }()

	monitor := capture.Monitor{ID: 1, Bounds: image.Rect(0, 0, 2048, 1152), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-f avfoundation",
		"-pixel_format nv12",
		"-i Capture screen 2:none",
		"libvpx-vp9",
		"-deadline realtime",
		"-cpu-used 8",
		"-qmin 8",
		"-qmax 34",
		"-undershoot-pct 95",
		"-overshoot-pct 15",
		"-max-intra-rate 300",
		"-static-thresh 1",
		"-tile-columns 2",
		"-row-mt 1",
		"-tune-content screen",
		"-capture_cursor 1",
		"-framerate 60",
		"-b:v 12000000",
		"-minrate 12000000",
		"-maxrate 12000000",
		"-bufsize 6000000",
		"-threads",
		"-g 1200",
		"scale=1920:1080:flags=bicubic:in_color_matrix=bt709:out_color_matrix=bt709,format=yuv420p",
		"-fps_mode vfr",
		"-f ivf",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("VP9 args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "h264") || strings.Contains(joined, "libx264") {
		t.Fatalf("VP9 args must not use H.264: %s", joined)
	}
	if strings.Contains(joined, "fps=") {
		t.Fatalf("capture arguments must not use the fps filter: %s", joined)
	}
	// FFmpeg 9.0+ rejects muxer option -thread_queue_size when passed before an input.
	if strings.Contains(joined, "-thread_queue_size") {
		t.Fatalf("capture arguments must not pass -thread_queue_size as input option: %s", joined)
	}
}

func TestVP8CaptureArgsUseLibvpx(t *testing.T) {
	prev := avfoundationScreenIndex
	avfoundationScreenIndex = func(displayIndex int) int { return displayIndex }
	defer func() { avfoundationScreenIndex = prev }()

	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 1280, 720), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecVP8, "libvpx", monitor, 1280, 720, 30, false, false, 100)
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "-thread_queue_size") {
		t.Fatalf("VP8 args must not pass -thread_queue_size as input option: %s", joined)
	}
	if !strings.Contains(joined, "-i Capture screen 0:none") || !strings.Contains(joined, "-c:v libvpx") || !strings.Contains(joined, "-cpu-used 10") || !strings.Contains(joined, "-slices 4") || !strings.Contains(joined, "-screen-content-mode 1") || !strings.Contains(joined, "-auto-alt-ref 0") || !strings.Contains(joined, "scale=flags=fast_bilinear:in_color_matrix=bt470bg:out_color_matrix=bt470bg,format=yuv420p") || !strings.Contains(joined, "-fps_mode vfr") || !strings.Contains(joined, "-f ivf") {
		t.Fatalf("VP8 args = %s", joined)
	}
}

func TestDarwinCaptureArgsHonorHideCursor(t *testing.T) {
	prev := avfoundationScreenIndex
	avfoundationScreenIndex = func(displayIndex int) int { return displayIndex }
	defer func() { avfoundationScreenIndex = prev }()

	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60}
	shown := strings.Join(videoCaptureArgsWithOptions(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100, 0, false), " ")
	if !strings.Contains(shown, "-capture_cursor 1") {
		t.Fatalf("hideCursor=false missing -capture_cursor 1: %s", shown)
	}
	hidden := strings.Join(videoCaptureArgsWithOptions(protocol.VideoCodecVP9, "libvpx-vp9", monitor, 1920, 1080, 60, false, false, 100, 0, true), " ")
	if !strings.Contains(hidden, "-capture_cursor 0") {
		t.Fatalf("hideCursor=true missing -capture_cursor 0: %s", hidden)
	}
}

func TestDarwinCaptureBackendEnvOverride(t *testing.T) {
	t.Setenv("DESKPEER_CAPTURE_BACKEND", "")
	if !shouldUseScreenCaptureKitStream() {
		t.Fatal("expected ScreenCaptureKit stream enabled by default")
	}
	t.Setenv("DESKPEER_CAPTURE_BACKEND", "avfoundation")
	if shouldUseScreenCaptureKitStream() {
		t.Fatal("expected DESKPEER_CAPTURE_BACKEND=avfoundation to disable ScreenCaptureKit stream")
	}
}

func TestAV1CaptureArgsUsePassthroughAndExplicitSVTAV1Rate(t *testing.T) {
	prev := avfoundationScreenIndex
	avfoundationScreenIndex = func(displayIndex int) int { return displayIndex }
	defer func() { avfoundationScreenIndex = prev }()

	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 2048, 1152), RefreshRate: 60}
	args := videoCaptureArgs(protocol.VideoCodecAV1, "libsvtav1", monitor, 2048, 1152, 30, false, false, 100)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-fps_mode passthrough",
		"-c:v libsvtav1",
		"-preset 9",
		"-svtav1-params rtc=1:rc=2:scm=2:pred-struct=1:fast-decode=1:tile-columns=1:tile-rows=1:lookahead=0:sharpness=2:buf-sz=1000:buf-initial-sz=500:buf-optimal-sz=650:undershoot-pct=95:overshoot-pct=15:max-qp=46:max-intra-bitrate-pct=800:color-primaries=1:transfer-characteristics=1:matrix-coefficients=1:color-range=0:fps-num=30:fps-denom=1",
		"-f ivf",
		"pipe:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("AV1 args missing %q: %s", want, joined)
		}
	}
	for _, unwanted := range []string{"-fps_mode cfr", "-r 30", "-fps_mode vfr", "fps=", "-thread_queue_size"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("AV1 args must not contain %q: %s", unwanted, joined)
		}
	}
}

func TestStartVideoCaptureRetriesScreenCaptureKitOnceBeforeAvfoundation(t *testing.T) {
	t.Setenv("DESKPEER_CAPTURE_BACKEND", "")
	prevStream := startDarwinDisplayStream
	prevDelay := darwinSCKRetryDelay
	prevIndex := avfoundationScreenIndex
	darwinSCKRetryDelay = time.Millisecond
	avfoundationScreenIndex = func(displayIndex int) int { return displayIndex }
	defer func() {
		startDarwinDisplayStream = prevStream
		darwinSCKRetryDelay = prevDelay
		avfoundationScreenIndex = prevIndex
	}()

	attempts := 0
	startDarwinDisplayStream = func(ctx context.Context, displayIndex, width, height, fps int, hideCursor bool) (*capture.DisplayStream, error) {
		attempts++
		return nil, errors.New("transient SCK error")
	}

	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 1280, 720), RefreshRate: 60}
	_, _, err := startVideoCapture(
		context.Background(),
		nil,
		"/nonexistent/deskpeer-missing-ffmpeg",
		protocol.VideoCodecAV1,
		"libsvtav1",
		"",
		monitor,
		1280,
		720,
		60,
		false,
		false,
		100,
		0,
		false,
		false,
		true,
		io.Discard,
	)
	if err == nil {
		t.Fatal("expected error from missing ffmpeg after SCK fallback")
	}
	if attempts != 2 {
		t.Fatalf("SCK startup attempts = %d, want 2", attempts)
	}
}

func TestStartVideoCaptureSkipsSCKRetryOnTimeoutAndPermanentErrors(t *testing.T) {
	t.Setenv("DESKPEER_CAPTURE_BACKEND", "")
	prevStream := startDarwinDisplayStream
	prevDelay := darwinSCKRetryDelay
	prevIndex := avfoundationScreenIndex
	darwinSCKRetryDelay = time.Millisecond
	avfoundationScreenIndex = func(displayIndex int) int { return displayIndex }
	defer func() {
		startDarwinDisplayStream = prevStream
		darwinSCKRetryDelay = prevDelay
		avfoundationScreenIndex = prevIndex
	}()

	permanentErrs := []struct {
		name string
		err  error
	}{
		{"startup_timeout", errors.New("ScreenCaptureKit stream: startup timed out")},
		{"unsupported_macos", errors.New("ScreenCaptureKit stream requires macOS 13 or newer")},
		{"cgo_disabled", errors.New("ScreenCaptureKit stream requires CGO")},
		{"tcc_declined", errors.New("ScreenCaptureKit stream: The user declined TCCs for application, window, display capture")},
		{"permission_denied", errors.New("ScreenCaptureKit stream: Screen Recording permission denied")},
	}
	monitor := capture.Monitor{ID: 0, Bounds: image.Rect(0, 0, 1280, 720), RefreshRate: 60}
	for _, tc := range permanentErrs {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			startDarwinDisplayStream = func(ctx context.Context, displayIndex, width, height, fps int, hideCursor bool) (*capture.DisplayStream, error) {
				attempts++
				return nil, tc.err
			}
			_, _, err := startVideoCapture(
				context.Background(),
				nil,
				"/nonexistent/deskpeer-missing-ffmpeg",
				protocol.VideoCodecAV1,
				"libsvtav1",
				"",
				monitor,
				1280,
				720,
				60,
				false,
				false,
				100,
				0,
				false,
				false,
				true,
				io.Discard,
			)
			if err == nil {
				t.Fatal("expected error from missing ffmpeg after SCK fallback")
			}
			if attempts != 1 {
				t.Fatalf("SCK attempts for %s = %d, want 1 (no retry)", tc.name, attempts)
			}
		})
	}

	t.Run("context_canceled", func(t *testing.T) {
		attempts := 0
		ctx, cancel := context.WithCancel(context.Background())
		startDarwinDisplayStream = func(ctx context.Context, displayIndex, width, height, fps int, hideCursor bool) (*capture.DisplayStream, error) {
			attempts++
			cancel()
			return nil, context.Canceled
		}
		_, _, err := startVideoCapture(
			ctx,
			nil,
			"/nonexistent/deskpeer-missing-ffmpeg",
			protocol.VideoCodecAV1,
			"libsvtav1",
			"",
			monitor,
			1280,
			720,
			60,
			false,
			false,
			100,
			0,
			false,
			false,
			true,
			io.Discard,
		)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if attempts != 1 {
			t.Fatalf("SCK attempts for canceled ctx = %d, want 1", attempts)
		}
	})
}

func TestDarwinSCKKeepaliveInterval(t *testing.T) {
	// All raw-pipe encoders receive a steady nominal frame cadence so ScreenCaptureKit
	// never collapses the reported FPS to 2 fps on idle desktops.
	if got := sckKeepaliveInterval("libsvtav1", 60); got != time.Second/60 {
		t.Fatalf("sckKeepaliveInterval(libsvtav1, 60) = %s, want %s", got, time.Second/60)
	}
	if got := sckKeepaliveInterval("libvpx-vp9", 60); got != time.Second/60 {
		t.Fatalf("sckKeepaliveInterval(libvpx-vp9, 60) = %s, want %s", got, time.Second/60)
	}
	if got := sckKeepaliveInterval("libvpx", 30); got != time.Second/30 {
		t.Fatalf("sckKeepaliveInterval(libvpx, 30) = %s, want %s", got, time.Second/30)
	}
}

type fakeDarwinFrameStream struct {
	frameSize int
	delay     time.Duration
	frames    int
}

func (f *fakeDarwinFrameStream) ReadFrame(dst []byte, timeoutMs int) (bool, error) {
	wait := f.delay
	if timeout := time.Duration(timeoutMs) * time.Millisecond; timeout > 0 && timeout < wait {
		wait = timeout
	}
	if wait > 0 {
		time.Sleep(wait)
	}
	f.frames++
	if len(dst) > 0 {
		dst[0] = byte(f.frames)
	}
	return true, nil
}

func (f *fakeDarwinFrameStream) FrameSize() int { return f.frameSize }

type slowPipeWriter struct {
	writeDelay time.Duration
	writes     int
}

func (w *slowPipeWriter) Write(p []byte) (int, error) {
	if w.writeDelay > 0 {
		time.Sleep(w.writeDelay)
	}
	w.writes++
	return len(p), nil
}

func (w *slowPipeWriter) Close() error { return nil }

func TestPumpDarwinFramesDecouplesSlowPipeWrites(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 220*time.Millisecond)
	defer cancel()

	// Capture emits every ~8ms while the encoder pipe stalls 30ms per write.
	// Triple-buffered asyncRawPipeWriter must absorb backpressure without
	// blocking capture or racing on the shared frame buffers.
	stream := &fakeDarwinFrameStream{frameSize: 64, delay: 8 * time.Millisecond}
	sink := &slowPipeWriter{writeDelay: 30 * time.Millisecond}

	if err := pumpDarwinFrames(ctx, stream, time.Second/30, sink, capture.ScreenLocked()); err != nil {
		t.Fatalf("pumpDarwinFrames returned error: %v", err)
	}
	if stream.frames < 10 {
		t.Fatalf("capture stalled behind slow pipe writer: read only %d frames in 220ms", stream.frames)
	}
	if sink.writes < 3 {
		t.Fatalf("encoder pipe received too few frames: %d", sink.writes)
	}
}
