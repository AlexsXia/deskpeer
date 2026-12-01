package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestVideoFrameSizeCapsRelayTo720p(t *testing.T) {
	width, height := videoFrameSize(protocol.VideoSettings{Width: 2560, Height: 1440}, true)
	if width != 1280 || height != 720 {
		t.Fatalf("relay native size = %dx%d, want 1280x720", width, height)
	}

	width, height = videoFrameSize(protocol.VideoSettings{Width: 1920, Height: 1080}, false)
	if width != 1920 || height != 1080 {
		t.Fatalf("p2p size = %dx%d, want 1920x1080", width, height)
	}

	width, height = videoFrameSize(protocol.VideoSettings{Width: 1024, Height: 600}, true)
	if width != 1024 || height != 600 {
		t.Fatalf("small relay size = %dx%d, want 1024x600", width, height)
	}
}
