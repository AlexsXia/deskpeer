package capture

import (
	"image"
	"math"
	"testing"
)

func TestMapMonitorPointAcrossVirtualDesktop(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), Primary: true},
		{ID: 1, Bounds: image.Rect(1920, 0, 3840, 1080)},
	}
	x, y, err := MapMonitorPoint(monitors, 1, 0.5, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if x != 0.75 || y != 0.5 {
		t.Fatalf("point = %v,%v", x, y)
	}

	left := []Monitor{
		{ID: 0, Bounds: image.Rect(0, 0, 1920, 1080), Primary: true},
		{ID: 2, Bounds: image.Rect(-1280, 0, 0, 720)},
	}
	x, y, err = MapMonitorPoint(left, 2, 0.5, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(x-0.2) > 1e-9 || math.Abs(y-1.0/3.0) > 1e-9 {
		t.Fatalf("left display point = %v,%v", x, y)
	}
	if got := VirtualBounds(monitors); got != image.Rect(0, 0, 3840, 1080) {
		t.Fatalf("bounds = %v", got)
	}
	edgeX, edgeY, err := MapMonitorPoint(monitors, 0, 1.0, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if edgeX >= 0.5 || edgeY >= 1.0 {
		t.Fatalf("edge point on left monitor overflowed into right monitor: (%v, %v)", edgeX, edgeY)
	}
}

func TestFallbackWaylandMonitors(t *testing.T) {
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("DESKPEER_WAYLAND_SCREEN_WIDTH", "2560")
	t.Setenv("DESKPEER_WAYLAND_SCREEN_HEIGHT", "1440")
	monitors := fallbackWaylandMonitors()
	if len(monitors) != 1 || !monitors[0].Primary {
		t.Fatalf("monitors = %#v", monitors)
	}
	if monitors[0].Bounds.Dx() != 2560 || monitors[0].Bounds.Dy() != 1440 {
		t.Fatalf("bounds = %v", monitors[0].Bounds)
	}
	if monitors[0].RefreshRate != 0 {
		t.Fatalf("fallback wayland refresh rate = %d, want 0 (unknown, not fabricated 60)", monitors[0].RefreshRate)
	}
	t.Setenv("DESKPEER_WAYLAND_SCREEN_WIDTH", "")
	t.Setenv("DESKPEER_WAYLAND_SCREEN_HEIGHT", "")
	if monitors := fallbackWaylandMonitors(); len(monitors) != 0 {
		t.Fatalf("fallback without dimensions = %#v", monitors)
	}
}

func TestParseWaylandMonitorSpec(t *testing.T) {
	monitors := parseWaylandMonitorSpec("0,0,2560,1440;2560,0,1920,1080")
	if len(monitors) != 2 {
		t.Fatalf("monitors = %#v", monitors)
	}
	if monitors[0].ID != 0 || !monitors[0].Primary || monitors[0].Bounds.Dx() != 2560 {
		t.Fatalf("primary = %#v", monitors[0])
	}
	if monitors[1].Bounds != image.Rect(2560, 0, 4480, 1080) {
		t.Fatalf("secondary = %v", monitors[1].Bounds)
	}
	if got := parseWaylandMonitorSpec("bad;0,0,0,10"); len(got) != 0 {
		t.Fatalf("invalid spec = %#v", got)
	}
	if got := parseWaylandMonitorSpec("foo,0,1920,1080;-1280,0,1280,720"); len(got) != 1 || got[0].Bounds != image.Rect(-1280, 0, 0, 720) {
		t.Fatalf("negative/non-numeric spec = %#v", got)
	}
}
