//go:build darwin && cgo

package input

import (
	"math"
	"os"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/capture"
)

func TestDarwinInputInjectionE2E(t *testing.T) {
	if os.Getenv("DESKPEER_INPUT_E2E") != "1" {
		t.Skip("set DESKPEER_INPUT_E2E=1 to move the cursor on the current desktop")
	}
	virtual := capture.VirtualBounds(capture.New().Monitors())
	if virtual.Dx() <= 0 || virtual.Dy() <= 0 {
		t.Fatal("no virtual desktop bounds")
	}
	originalX, originalY := currentCursorPosition()
	t.Cleanup(func() {
		_ = New().Inject(Event{
			Type:   "mouse",
			Action: "move",
			X:      (originalX - float64(virtual.Min.X)) / float64(virtual.Dx()),
			Y:      (originalY - float64(virtual.Min.Y)) / float64(virtual.Dy()),
		})
	})

	const x, y = 0.25, 0.25
	if err := New().Inject(Event{Type: "mouse", Action: "move", X: x, Y: y}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	gotX, gotY := currentCursorPosition()
	wantX := float64(virtual.Min.X) + x*float64(virtual.Dx())
	wantY := float64(virtual.Min.Y) + y*float64(virtual.Dy())
	if math.Abs(gotX-wantX) > 3 || math.Abs(gotY-wantY) > 3 {
		t.Fatalf("cursor = (%.1f, %.1f), want (%.1f, %.1f)", gotX, gotY, wantX, wantY)
	}
}
