package main

import (
	"context"
	"image"
	"io"
	"log/slog"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

// Field log (2026-12-04, macOS host, AV1/libsvtav1, P2P 1080p60, 100 Mbps
// cap): every session logged "sustained PLI storm ... restarting video
// encoder" 2.3–2.9 s after "video encoder started" — the controller PLIs
// while it waits for the first keyframe. Each restart emitted another
// keyframe burst and halved the bitrate.
func TestStartupPLIsDoNotTriggerStormRestart(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(100)
	session.videoFrameSent.Store(true)
	session.videoSettings.Store(&protocol.VideoSettings{Width: 1920, Height: 1080, FPS: 60, MaxBitrateKbps: 100_000})
	// The current encoder run delivered its first frame 2.3 s ago.
	session.videoFrameAt.Store(time.Now().Add(-2300 * time.Millisecond).UnixNano())

	for i := 0; i < rtcpPLIStormThreshold+1; i++ {
		session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		session.requestKeyframe()
	}
	select {
	case <-session.videoChanged:
		t.Fatal("PLIs during the first keyframe of an encoder run restarted the encoder")
	default:
	}
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("startup PLIs changed bitrate scale to %d, want 100", got)
	}
}

// After a congestion episode the old controller needed 60 s and 12 clean
// reports per +20 step, so a session crushed to 15% stayed blurry for
// minutes. Three upscale cooldowns of clean reports must restore a usable
// bitrate.
func TestBitrateRecoversWithinThreeCooldowns(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(15)
	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-time.Minute).UnixNano())
	for step := 0; step < 3; step++ {
		session.lastBitrateChange.Store(time.Now().Add(-16 * time.Second).UnixNano())
		for i := 0; i < 12; i++ {
			session.adjustVideoBitrate(0)
		}
		select {
		case <-session.videoChanged:
		default:
		}
	}
	if got := int(session.videoBitrateScale.Load()); got < 30 {
		t.Fatalf("scale after 3 clean cooldowns = %d, want >= 30", got)
	}
}

func newMonitorTestSession(monitors []capture.Monitor) *liveSession {
	s := &liveSession{
		agent:        &agent{log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		videoChanged: make(chan struct{}, 1),
		monitors:     monitors,
		monitorsAt:   time.Now(),
	}
	return s
}

// Two identical 1920x1080@60 monitors normalize to identical VideoSettings.
// applyVideoSettings returned early on equal settings, so selecting the other
// monitor never signalled videoChanged: video stayed on the old monitor while
// input was already mapped to the new one ("切换显示器没有效果").
func TestSelectSameModeMonitorRestartsCapture(t *testing.T) {
	monitors := []capture.Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), RefreshRate: 60, Primary: true},
		{ID: 1, Bounds: image.Rect(1920, 0, 3840, 1080), RefreshRate: 60},
	}
	s := newMonitorTestSession(monitors)
	s.monitorID.Store(0)
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
	default:
	}

	// Same path as handleControl(ControlSelectMonitor).
	s.monitorID.Store(1)
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
	default:
		t.Fatal("switching to a same-mode monitor did not request an encoder restart")
	}
	if monitor, ok := s.currentMonitor(); !ok || monitor.ID != 1 {
		t.Fatalf("current monitor = %+v (ok=%v), want ID 1", monitor, ok)
	}

	// Re-applying identical settings on the same monitor stays a no-op.
	s.applyVideoSettings(&protocol.VideoSettings{FPS: 60})
	select {
	case <-s.videoChanged:
		t.Fatal("identical settings on the same monitor restarted the encoder")
	default:
	}
}

func TestSettleVideoReconfigureCoalescesBursts(t *testing.T) {
	prevQuiet, prevMax := videoReconfigureQuiet, videoReconfigureMaxDelay
	videoReconfigureQuiet, videoReconfigureMaxDelay = 30*time.Millisecond, 400*time.Millisecond
	t.Cleanup(func() { videoReconfigureQuiet, videoReconfigureMaxDelay = prevQuiet, prevMax })

	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	stop := make(chan struct{})
	go func() {
		// A slider drag: five changes 10 ms apart.
		for i := 0; i < 5; i++ {
			time.Sleep(10 * time.Millisecond)
			s.requestVideoReconfigure()
		}
		close(stop)
	}()
	start := time.Now()
	s.settleVideoReconfigure(context.Background(), make(chan error))
	elapsed := time.Since(start)
	<-stop
	if elapsed < 50*time.Millisecond {
		t.Fatalf("settle returned after %s, before the burst ended", elapsed)
	}
	if elapsed > videoReconfigureMaxDelay+100*time.Millisecond {
		t.Fatalf("settle took %s, beyond max delay", elapsed)
	}
	select {
	case <-s.videoChanged:
		t.Fatal("burst left a pending reconfigure token that would cause a second restart")
	default:
	}
}

func TestSettleVideoReconfigureReturnsWhenEncoderExits(t *testing.T) {
	prevQuiet := videoReconfigureQuiet
	videoReconfigureQuiet = time.Second
	t.Cleanup(func() { videoReconfigureQuiet = prevQuiet })
	s := &liveSession{videoChanged: make(chan struct{}, 1)}
	done := make(chan error, 1)
	done <- nil
	start := time.Now()
	s.settleVideoReconfigure(context.Background(), done)
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("settle kept waiting after the encoder exited")
	}
}

func TestRawPipeKeepaliveMatchesNominalRateEncoders(t *testing.T) {
	for _, tc := range []struct {
		encoder string
		fps     int
		want    time.Duration
	}{
		{"libsvtav1", 60, time.Second / 60},
		{"libsvtav1", 30, time.Second / 30},
		{"av1_nvenc", 60, time.Second / 60},
		{"av1_qsv", 120, time.Second / 120},
		{"libvpx-vp9", 60, 500 * time.Millisecond},
		{"libvpx", 30, 500 * time.Millisecond},
	} {
		if got := rawPipeKeepaliveInterval(tc.encoder, tc.fps); got != tc.want {
			t.Errorf("rawPipeKeepaliveInterval(%s, %d) = %s, want %s", tc.encoder, tc.fps, got, tc.want)
		}
	}
	now := time.Now()
	if !keepaliveDue(now.Add(-16500*time.Microsecond), time.Second/60, now) {
		t.Fatal("keepalive slipped a frame interval due to sub-ms timer jitter")
	}
	if keepaliveDue(now.Add(-5*time.Millisecond), time.Second/60, now) {
		t.Fatal("keepalive fired far before the frame interval")
	}
}
