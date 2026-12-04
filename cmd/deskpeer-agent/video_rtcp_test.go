package main

import (
	"testing"
	"time"

	"github.com/pion/rtcp"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestNextVideoBitrateScale(t *testing.T) {
	cases := []struct {
		current  int
		fraction uint8
		want     int
	}{
		{100, 0, 100},
		{100, 39, 80},
		{80, 39, 60},
		{35, 39, 15},
		{15, 39, 2},
		{100, 64, 65},
		{65, 72, 30},
		{30, 72, 2},
		{100, 38, 100},
		{80, 10, 80},
		{80, 6, 80},
		{80, 3, 100},
		{15, 0, 35},
		{98, 0, 100},
		{0, 39, 80},
	}
	for _, tc := range cases {
		if got := nextVideoBitrateScale(tc.current, tc.fraction); got != tc.want {
			t.Errorf("nextVideoBitrateScale(%d, %d) = %d, want %d", tc.current, tc.fraction, got, tc.want)
		}
	}
}

func TestBitrateAdaptationWaitsForFirstFrameAndSustainedLoss(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(100)

	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("bitrate scale changed before first frame: %d", got)
	}

	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-6 * time.Second).UnixNano())

	// Fewer than 3 consecutive moderate-loss reports (~17%) must not trigger an FFmpeg restart.
	for i := 0; i < 2; i++ {
		session.adjustVideoBitrate(45)
	}
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("bitrate scale changed before 3 sustained moderate-loss reports: %d", got)
	}
	select {
	case <-session.videoChanged:
		t.Fatal("transient loss spike triggered encoder reconfigure")
	default:
	}

	// Third consecutive moderate-loss report reduces scale to 80 and reconfigures.
	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("bitrate scale after sustained moderate loss = %d, want 80", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("bitrate adaptation did not request encoder reconfigure")
	}

	// Severe loss (>= 25%, e.g. fraction 72 -> 28%) steps down by 35 after 2 reports once the 5s severe cooldown elapses.
	session.lastBitrateChange.Store(time.Now().Add(-6 * time.Second).UnixNano())
	session.adjustVideoBitrate(72)
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("bitrate scale changed after only 1 severe-loss report: %d", got)
	}
	session.adjustVideoBitrate(72)
	if got := int(session.videoBitrateScale.Load()); got != 45 {
		t.Fatalf("bitrate scale after sustained severe loss = %d, want 45", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("severe loss adaptation did not request encoder reconfigure")
	}
}

func TestBitrateAdaptationResetsStreakAndEnforcesCooldown(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(100)
	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-90 * time.Second).UnixNano())

	// Deadband report resets high-loss streak.
	session.adjustVideoBitrate(45)
	session.adjustVideoBitrate(10)
	for i := 0; i < 2; i++ {
		session.adjustVideoBitrate(45)
	}
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("deadband failed to reset streak: scale=%d", got)
	}

	// 3rd consecutive moderate-loss report drops scale to 80.
	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("scale = %d, want 80", got)
	}
	<-session.videoChanged

	// Immediate further loss reports are suppressed during the 12s moderate / 5s severe cooldowns.
	for i := 0; i < 4; i++ {
		session.adjustVideoBitrate(45)
	}
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("downscale bypassed moderate cooldown: scale=%d", got)
	}
	for i := 0; i < 4; i++ {
		session.adjustVideoBitrate(200)
	}
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("downscale bypassed severe cooldown: scale=%d", got)
	}

	// After the 60s upscale cooldown, recovery requires 12 low-loss reports.
	session.lastBitrateChange.Store(time.Now().Add(-61 * time.Second).UnixNano())
	for i := 0; i < 11; i++ {
		session.adjustVideoBitrate(0)
	}
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("upscale happened before 12 low-loss reports: scale=%d", got)
	}
	session.adjustVideoBitrate(0)
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("scale after 12 low-loss reports = %d, want 100", got)
	}
}

func TestKeyframeRequestDoesNotRestartEncoderAfterFirstFrame(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoFrameSent.Store(true)
	session.requestKeyframe()
	select {
	case <-session.videoChanged:
		t.Fatal("post-first-frame PLI restarted the encoder")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestKeyframeRequestDoesNotRestartEncoderBeforeFirstFrame(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.requestKeyframe()
	select {
	case <-session.videoChanged:
		t.Fatal("pre-first-frame PLI restarted the encoder")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSustainedPLIStormTriggersEncoderRecovery(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoFrameSent.Store(true)

	// Space requests >1s apart via lastKeyframeRequest override so we don't sleep 3 seconds.
	for i := 0; i < rtcpPLIStormThreshold-1; i++ {
		session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		session.requestKeyframe()
		select {
		case <-session.videoChanged:
			t.Fatalf("PLI burst #%d triggered recovery early", i+1)
		default:
		}
	}

	session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
	session.requestKeyframe()
	select {
	case <-session.videoChanged:
	case <-time.After(50 * time.Millisecond):
		t.Fatal("sustained PLI storm did not trigger encoder recovery")
	}

	// Second storm immediately after recovery must respect backoff.
	for i := 0; i < rtcpPLIStormThreshold; i++ {
		session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		session.requestKeyframe()
	}
	select {
	case <-session.videoChanged:
		t.Fatal("PLI recovery bypassed backoff window")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestReceiverReportFractionLostFiltersByActiveSSRC(t *testing.T) {
	packets := []rtcp.Packet{
		&rtcp.ReceiverReport{
			Reports: []rtcp.ReceptionReport{
				{SSRC: 1111, FractionLost: 254},
				{SSRC: 2222, FractionLost: 4},
			},
		},
		&rtcp.PictureLossIndication{MediaSSRC: 1111},
	}

	lost, hasLoss, hasPLI := receiverReportFractionLost(packets, 2222)
	if !hasLoss || lost != 4 {
		t.Fatalf("filtered report = (%d, %v), want (4, true)", lost, hasLoss)
	}
	if hasPLI {
		t.Fatal("expected PLI for inactive SSRC 1111 to be ignored")
	}

	// Unknown active SSRC falls back to aggregating all reception reports.
	allLost, allHasLoss, allHasPLI := receiverReportFractionLost(packets, 0)
	if !allHasLoss || allLost != (254+4)/2 || !allHasPLI {
		t.Fatalf("unfiltered report = (%d, %v, %v), want (129, true, true)", allLost, allHasLoss, allHasPLI)
	}

	// Matching none produces hasLoss=false.
	_, noneHasLoss, _ := receiverReportFractionLost(packets, 3333)
	if noneHasLoss {
		t.Fatal("expected hasLoss=false when no report matches expectedSSRC")
	}
}

func TestHighBitrateFastBackoffAndPLIStormStepDown(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 2)}
	session.videoBitrateScale.Store(100)
	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-10 * time.Second).UnixNano())
	session.videoSettings.Store(&protocol.VideoSettings{
		Width:          1920,
		Height:         1080,
		FPS:            60,
		MaxBitrateKbps: 100_000,
	})

	// High-bitrate (> 32 Mbps) halves after 2 moderate-loss reports (~17%).
	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("high-bitrate scale changed after 1 moderate report: %d", got)
	}
	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 50 {
		t.Fatalf("high-bitrate scale after 2 moderate reports = %d, want 50", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("high-bitrate fast backoff did not trigger encoder reconfigure")
	}

	// Second wave after 5s fast cooldown halves 50 -> 25 (25 Mbps effective).
	session.lastBitrateChange.Store(time.Now().Add(-6 * time.Second).UnixNano())
	session.adjustVideoBitrate(45)
	session.adjustVideoBitrate(45)
	if got := int(session.videoBitrateScale.Load()); got != 25 {
		t.Fatalf("high-bitrate second wave scale = %d, want 25", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("high-bitrate second backoff did not trigger encoder reconfigure")
	}

	// Sustained PLI storm at 100 Mbps (> 24 Mbps threshold) halves scale 100 -> 50.
	session.videoBitrateScale.Store(100)
	for i := 0; i < rtcpPLIStormThreshold; i++ {
		session.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		session.requestKeyframe()
	}
	if got := int(session.videoBitrateScale.Load()); got != 50 {
		t.Fatalf("high-bitrate PLI storm scale = %d, want 50", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("high-bitrate PLI storm did not trigger reconfigure")
	}

	// Standard 16 Mbps (<= 24 Mbps threshold) PLI storm restarts without reducing scale.
	normalSession := &liveSession{videoChanged: make(chan struct{}, 2)}
	normalSession.videoBitrateScale.Store(100)
	normalSession.videoFrameSent.Store(true)
	normalSession.videoSettings.Store(&protocol.VideoSettings{
		Width:          1920,
		Height:         1080,
		FPS:            60,
		MaxBitrateKbps: 16_000,
	})
	for i := 0; i < rtcpPLIStormThreshold; i++ {
		normalSession.lastKeyframeRequest.Store(time.Now().Add(-2 * time.Second).UnixNano())
		normalSession.requestKeyframe()
	}
	if got := int(normalSession.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("standard-bitrate PLI storm altered scale = %d, want 100", got)
	}
	select {
	case <-normalSession.videoChanged:
	default:
		t.Fatal("standard-bitrate PLI storm did not trigger reconfigure")
	}
}
