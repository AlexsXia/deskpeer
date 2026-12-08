package display

import (
	"context"
	"math"
	"sync"
	"testing"
)

func TestMockAndPlatformPresenterConcurrentRace(t *testing.T) {
	ctx := context.Background()
	bgra := make([]byte, 64*64*4)
	gpuSurf := &fakeDecodedSurface{w: 64, h: 64, texHandle: 0xCAFE}

	t.Run("MockPresenter", func(t *testing.T) {
		m := NewMockPresenter()
		if err := m.Init(0x1234, 640, 360, true); err != nil {
			t.Fatalf("Init: %v", err)
		}
		var wg sync.WaitGroup
		for g := 0; g < 6; g++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for i := 0; i < 100; i++ {
					_ = m.SetViewport(id, i, 640+(i%10), 360+(i%10), ScaleMode(i%3), float64(i%5)*0.25, math.NaN())
					m.SetVisible(i%2 == 0)
					_ = m.PresentBGRA(ctx, bgra, 64*4, 64, 64)
					_ = m.PresentSurface(ctx, gpuSurf)
					_ = m.Stats()
					if id == 0 && i == 80 {
						_ = m.Close()
					}
				}
			}(g)
		}
		wg.Wait()
		if err := m.Close(); err != nil {
			t.Fatalf("idempotent Close: %v", err)
		}
	})

	t.Run("PlatformPresenter", func(t *testing.T) {
		p := NewVideoPresenter()
		// Headless handle=0 must fail Init cleanly without corrupting state.
		_ = p.Init(0, 640, 360, true)

		var wg sync.WaitGroup
		for g := 0; g < 6; g++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for i := 0; i < 100; i++ {
					_ = p.SetViewport(id, i, 640, 360, ScaleModeFit, 0.5, 0.5)
					p.SetVisible(i%2 == 0)
					_ = p.PresentBGRA(ctx, bgra, 64*4, 64, 64)
					_ = p.Stats()
					if id == 0 && i == 80 {
						_ = p.Close()
					}
				}
			}(g)
		}
		wg.Wait()
		if err := p.Close(); err != nil {
			t.Fatalf("idempotent Close: %v", err)
		}
	})
}

func TestDisplayBoundaryValidationAndBlitEdgeCases(t *testing.T) {
	if err := validateBGRAFrame(make([]byte, 10*16+16), 16, 4, 11); err != nil {
		t.Fatalf("exact stride*(h-1)+w*4 buffer failed: %v", err)
	}
	if err := validateBGRAFrame(make([]byte, 10*16+15), 16, 4, 11); err == nil {
		t.Fatal("1-byte short BGRA buffer accepted")
	}
	if err := validateBGRAFrame(make([]byte, 100), 12, 4, 2); err == nil {
		t.Fatal("stride < w*4 accepted")
	}

	// NaN panX/panY must clamp to 0 without producing negative/out-of-bounds crop coords.
	src, dst := computeBlitRects(1920, 1080, 800, 600, ScaleModeActual, math.NaN(), math.Inf(1))
	if src != (rectI{0, 480, 800, 600}) || dst != (rectI{0, 0, 800, 600}) {
		t.Fatalf("Actual with NaN/Inf pan = src:%+v dst:%+v", src, dst)
	}
}
