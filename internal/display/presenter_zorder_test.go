package display

import (
	"os"
	"strings"
	"testing"
)

func TestPlatformPresenterZOrderContracts(t *testing.T) {
	darwinSrc, err := os.ReadFile("presenter_darwin_cgo.m")
	if err != nil {
		t.Fatalf("read presenter_darwin_cgo.m: %v", err)
	}
	if !strings.Contains(string(darwinSrc), "layer.zPosition = DESKPEER_METAL_LAYER_ZPOSITION") {
		t.Fatal("presenter_darwin_cgo.m must elevate CAMetalLayer.zPosition above MyGoSurfaceView")
	}

	winSrc, err := os.ReadFile("presenter_hwnd_windows.go")
	if err != nil {
		t.Fatalf("read presenter_hwnd_windows.go: %v", err)
	}
	for _, want := range []string{
		`resolvePresenterHostHWND(parent)`,
		`"MyGoSurface"`,
		`presenterSetPosParams()`,
		`presenterSetVisibleParams(visible)`,
	} {
		if !strings.Contains(string(winSrc), want) {
			t.Fatalf("presenter_hwnd_windows.go missing required Z-order/host guard %s", want)
		}
	}
}
