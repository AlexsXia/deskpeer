package capture

import (
	"errors"
	"image"
	"testing"
)

func TestDefaultMonitorPrefersPrimaryOverFirst(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Name: "Display 1", Bounds: image.Rect(-1920, 0, 0, 1080), Primary: false},
		{ID: 1, Name: "Display 2", Bounds: image.Rect(0, 0, 2560, 1440), Primary: true},
	}
	got, ok := DefaultMonitor(monitors)
	if !ok || got.ID != 1 || !got.Primary {
		t.Fatalf("DefaultMonitor = (%#v, %v), want Display 2 (ID=1, Primary=true)", got, ok)
	}

	noPrimary := []Monitor{
		{ID: 0, Name: "Display 1"},
		{ID: 1, Name: "Display 2"},
	}
	fallback, ok := DefaultMonitor(noPrimary)
	if !ok || fallback.ID != 0 {
		t.Fatalf("DefaultMonitor fallback = (%#v, %v), want ID=0", fallback, ok)
	}

	if _, ok := DefaultMonitor(nil); ok {
		t.Fatal("DefaultMonitor(nil) returned ok=true, want false")
	}
}

func TestClassifyDXGIHRESULTMarksDesktopSwitchErrorsTransient(t *testing.T) {
	for _, hr := range []uint32{
		dxgiHResultAccessLost,
		dxgiHResultAccessDenied,
		dxgiHResultSessionDisconnected,
		dxgiHResultNotCurrentlyAvailable,
	} {
		err := classifyDXGIHRESULT("IDXGIOutput1.DuplicateOutput", hr)
		if !errors.Is(err, ErrDXGIAccessLost) {
			t.Fatalf("classifyDXGIHRESULT(0x%08x) = %v, want wrapping ErrDXGIAccessLost", hr, err)
		}
	}
	unsupported := classifyDXGIHRESULT("IDXGIOutput1.DuplicateOutput", 0x887A0004)
	if errors.Is(unsupported, ErrDXGIAccessLost) {
		t.Fatalf("DXGI_ERROR_UNSUPPORTED must not be classified as transient: %v", unsupported)
	}
}

func TestSelectMonitorByID(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Name: "Primary", Primary: true},
		{ID: 1, Name: "Secondary"},
	}
	monitor, err := SelectMonitor(monitors, 1)
	if err != nil || monitor.Name != "Secondary" {
		t.Fatalf("monitor=%#v err=%v", monitor, err)
	}
	if _, err := SelectMonitor(monitors, 9); err == nil {
		t.Fatal("invalid monitor ID was accepted")
	}
}

func TestMonitorCaptureDimensionsPreferPhysicalPixels(t *testing.T) {
	logicalOnly := Monitor{
		ID:     0,
		Bounds: image.Rect(0, 0, 1920, 1080),
	}
	if logicalOnly.CaptureWidth() != 1920 || logicalOnly.CaptureHeight() != 1080 {
		t.Fatalf("fallback capture size = %dx%d, want 1920x1080", logicalOnly.CaptureWidth(), logicalOnly.CaptureHeight())
	}

	retina := Monitor{
		ID:          0,
		Bounds:      image.Rect(0, 0, 1512, 982),
		PixelWidth:  3024,
		PixelHeight: 1964,
	}
	if retina.CaptureWidth() != 3024 || retina.CaptureHeight() != 1964 {
		t.Fatalf("retina capture size = %dx%d, want 3024x1964", retina.CaptureWidth(), retina.CaptureHeight())
	}
	if retina.Bounds.Dx() != 1512 || retina.Bounds.Dy() != 982 {
		t.Fatalf("retina logical bounds changed = %v, want 1512x982", retina.Bounds)
	}
}
