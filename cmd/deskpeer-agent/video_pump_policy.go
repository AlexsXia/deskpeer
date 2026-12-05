package main

import (
	"strings"
	"time"
)

// shouldUseDXGICaptureForEnv decides whether Windows DXGI Desktop Duplication
// should be attempted first (for both user-mode and LocalSystem service agents)
// unless DESKPEER_CAPTURE_BACKEND explicitly forces "gdigrab".
func shouldUseDXGICaptureForEnv(backendEnv string) bool {
	return !strings.EqualFold(strings.TrimSpace(backendEnv), "gdigrab")
}

// encoderRateControlUsesWallclock reports whether the encoder's rate control
// follows real frame timestamps. libvpx (VP8/VP9) receives
// -use_wallclock_as_timestamps and budgets bits per elapsed time, so feeding it
// only changed frames is fine.
//
// SVT-AV1 (and the hardware AV1 encoders) budget bits per frame from the
// nominal frame rate (fps-num / -framerate). ScreenCaptureKit and DXGI only
// deliver frames when the desktop changes, so with change-driven feeding a
// 1080p60 CBR 12 Mbps stream that actually received 15 frames/s spent only
// ~3 Mbps and looked blurry; the controller's FPS counter also jumped between
// ~10 and 60.
func encoderRateControlUsesWallclock(encoder string) bool {
	switch encoder {
	case "libvpx", "libvpx-vp9":
		return true
	default:
		return false
	}
}

// rawPipeKeepaliveInterval is the longest gap between two frames written to
// the encoder's raw stdin pipe. For nominal-rate encoders the last frame is
// repeated every frame interval so the encoder sees a constant frame rate that
// matches its configuration; repeated frames cost almost no bits and let the
// encoder refine static text to full quality.
func rawPipeKeepaliveInterval(encoder string, fps int) time.Duration {
	if encoderRateControlUsesWallclock(encoder) {
		return 500 * time.Millisecond
	}
	if fps <= 0 {
		fps = 60
	}
	return time.Second / time.Duration(fps)
}

// keepaliveDue reports whether the last frame must be repeated now. A small
// slack absorbs timer jitter so frame-interval keepalives do not slip a whole
// interval when the wake-up lands a few microseconds early.
func keepaliveDue(lastWrite time.Time, interval time.Duration, now time.Time) bool {
	slack := min(2*time.Millisecond, interval/8)
	return now.Sub(lastWrite) >= interval-slack
}
