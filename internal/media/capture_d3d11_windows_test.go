//go:build windows

package media

import "testing"

func TestConvertPointerShapeToBGRAPitchAndMaskedColor(t *testing.T) {
	// Reject pitch < cw*4 without panicking.
	infoBad := dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerColor,
		Width:  8,
		Height: 4,
		Pitch:  16, // < 8*4 = 32
	}
	if _, _, ok := convertPointerShapeToBGRA(infoBad, make([]byte, 128), make([]byte, 128)); ok {
		t.Fatal("expected pitch < cw*4 to be rejected")
	}

	// MaskedColor: alpha 0x00 -> opaque 255; alpha 0xFF with RGB=0 -> transparent 0;
	// alpha 0xFF with non-zero RGB -> visible fallback alpha 255.
	infoMasked := dxgiOutDuplPointerShapeInfo{
		Type:   dxgiOutDuplPointerMaskedColor,
		Width:  3,
		Height: 1,
		Pitch:  12,
	}
	shape := []byte{
		10, 20, 30, 0x00, // opaque color pixel
		0, 0, 0, 0xFF,    // transparent XOR identity pixel
		255, 255, 255, 0xFF, // XOR invert I-beam pixel
	}
	dst := make([]byte, 12)
	cw, ch, ok := convertPointerShapeToBGRA(infoMasked, shape, dst)
	if !ok || cw != 3 || ch != 1 {
		t.Fatalf("convertPointerShapeToBGRA = (%d,%d,%v), want (3,1,true)", cw, ch, ok)
	}
	if dst[0] != 10 || dst[1] != 20 || dst[2] != 30 || dst[3] != 255 {
		t.Fatalf("pixel 0 = %v, want [10 20 30 255]", dst[0:4])
	}
	if dst[4] != 0 || dst[5] != 0 || dst[6] != 0 || dst[7] != 0 {
		t.Fatalf("pixel 1 = %v, want [0 0 0 0]", dst[4:8])
	}
	if dst[8] != 255 || dst[9] != 255 || dst[10] != 255 || dst[11] != 255 {
		t.Fatalf("pixel 2 = %v, want [255 255 255 255]", dst[8:12])
	}
}
