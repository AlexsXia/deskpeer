package capture

import (
	"context"
	"os"
	"testing"
)

func TestCaptureCurrentMonitorE2E(t *testing.T) {
	if os.Getenv("DESKPEER_CAPTURE_E2E") != "1" {
		t.Skip("set DESKPEER_CAPTURE_E2E=1 to capture the current desktop")
	}
	backend := New()
	monitors := backend.Monitors()
	if len(monitors) == 0 {
		t.Fatal("no monitors available")
	}
	frame, err := backend.Capture(context.Background(), monitors[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Image == nil || frame.Bounds.Dx() == 0 || frame.Bounds.Dy() == 0 {
		t.Fatalf("bad frame: %#v", frame)
	}
}
