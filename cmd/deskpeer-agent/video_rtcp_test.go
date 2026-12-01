package main

import (
	"testing"
	"time"
)

func TestNextVideoBitrateScale(t *testing.T) {
	cases := []struct {
		current  int
		fraction uint8
		want     int
	}{
		{100, 0, 100},
		{100, 21, 80},
		{80, 21, 60},
		{40, 21, 40},
		{40, 0, 60},
		{98, 0, 100},
		{0, 21, 80},
		{100, 10, 100},
	}
	for _, tc := range cases {
		if got := nextVideoBitrateScale(tc.current, tc.fraction); got != tc.want {
			t.Errorf("nextVideoBitrateScale(%d, %d) = %d, want %d", tc.current, tc.fraction, got, tc.want)
		}
	}
}

func TestBitrateAdaptationWaitsForFirstFrame(t *testing.T) {
	session := &liveSession{videoChanged: make(chan struct{}, 1)}
	session.videoBitrateScale.Store(100)

	session.adjustVideoBitrate(200)
	if got := int(session.videoBitrateScale.Load()); got != 100 {
		t.Fatalf("bitrate scale changed before first frame: %d", got)
	}

	session.videoFrameSent.Store(true)
	session.videoFrameAt.Store(time.Now().Add(-6 * time.Second).UnixNano())
	session.adjustVideoBitrate(200)
	if got := int(session.videoBitrateScale.Load()); got != 80 {
		t.Fatalf("bitrate scale after loss = %d, want 80", got)
	}
	select {
	case <-session.videoChanged:
	default:
		t.Fatal("bitrate adaptation did not request encoder reconfigure")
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
