//go:build windows

package capture

import (
	"image"
	"testing"
)

func TestMatchDXGIOutputIndexPrefersExactBounds(t *testing.T) {
	candidates := []dxgiOutputCandidate{
		{index: 0, bounds: image.Rect(0, 0, 1920, 1080)},
		{index: 1, bounds: image.Rect(1920, 0, 4480, 1440)},
	}
	got := matchDXGIOutputIndex(candidates, Monitor{ID: 0, Bounds: image.Rect(1920, 0, 4480, 1440)})
	if got != 1 {
		t.Fatalf("matchDXGIOutputIndex = %d, want 1", got)
	}
	fallback := matchDXGIOutputIndex(candidates, Monitor{ID: 1, Bounds: image.Rect(99, 99, 200, 200)})
	if fallback != 1 {
		t.Fatalf("fallback matchDXGIOutputIndex = %d, want 1", fallback)
	}
}

func TestCompositeDXGIPointerMonochromeAndColor(t *testing.T) {
	// 4x4 white background BGRA
	bgra := make([]byte, 4*4*4)
	for i := 0; i < len(bgra); i += 4 {
		bgra[i], bgra[i+1], bgra[i+2], bgra[i+3] = 200, 200, 200, 255
	}
	// 2x1 monochrome cursor (height reported as 2: AND row + XOR row)
	// pixel (0,0): AND=0, XOR=0 -> black
	// pixel (1,0): AND=1, XOR=1 -> inverted (55, 55, 55)
	monoShape := []byte{
		0x40, // AND: bit0=0, bit1=1 (0100_0000)
		0x40, // XOR: bit0=0, bit1=1
	}
	compositeDXGIPointer(bgra, 4, 4, 1, 1, dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerMonochrome,
		Width:  2,
		Height: 2,
		Pitch:  1,
	}, monoShape)

	p0 := (1*4 + 1) * 4
	if bgra[p0] != 0 || bgra[p0+1] != 0 || bgra[p0+2] != 0 {
		t.Fatalf("monochrome black pixel = %v, want [0 0 0]", bgra[p0:p0+3])
	}
	p1 := (1*4 + 2) * 4
	if bgra[p1] != 55 || bgra[p1+1] != 55 || bgra[p1+2] != 55 {
		t.Fatalf("monochrome xor pixel = %v, want [55 55 55]", bgra[p1:p1+3])
	}

	// Color cursor 1x1 semi-transparent red over (0,0)=200,200,200
	colorShape := []byte{0, 0, 255, 128}
	compositeDXGIPointer(bgra, 4, 4, 0, 0, dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerColor,
		Width:  1,
		Height: 1,
		Pitch:  4,
	}, colorShape)
	if bgra[2] <= 220 || bgra[0] >= 120 {
		t.Fatalf("color alpha blend pixel = %v", bgra[:4])
	}
}

func TestCompositeDXGIPointerBoundsGuards(t *testing.T) {
	// Truncated frame buffer must not panic.
	compositeDXGIPointer(make([]byte, 8), 4, 4, 0, 0, dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerColor,
		Width:  2,
		Height: 2,
		Pitch:  8,
	}, make([]byte, 16))

	// Monochrome cursor with pitch smaller than (width+7)/8 must not panic.
	bgra := make([]byte, 4*4*4)
	compositeDXGIPointer(bgra, 4, 4, 0, 0, dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerMonochrome,
		Width:  16,
		Height: 2,
		Pitch:  1,
	}, []byte{0xFF, 0xFF})
}
