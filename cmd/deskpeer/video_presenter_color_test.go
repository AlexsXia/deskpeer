package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/media"
)

type colorMetadataTestSurface struct {
	fullRange bool
	bt601     bool
}

func (s colorMetadataTestSurface) Size() (int, int)              { return 2, 2 }
func (s colorMetadataTestSurface) Format() media.PixelFormat     { return media.PixelFormatNV12 }
func (s colorMetadataTestSurface) Timestamp() time.Duration      { return 0 }
func (s colorMetadataTestSurface) DirtyRects() []media.DirtyRect { return nil }
func (s colorMetadataTestSurface) NativeHandle() uintptr         { return 0 }
func (s colorMetadataTestSurface) Release()                      {}
func (s colorMetadataTestSurface) TextureHandle() uintptr        { return 0 }
func (s colorMetadataTestSurface) ColorMetadata() (bool, bool)   { return s.fullRange, s.bt601 }

func (s colorMetadataTestSurface) CPUPlanes() ([][]byte, []int, bool) {
	return [][]byte{make([]byte, 4), make([]byte, 2)}, []int{2, 2}, true
}

// The CPU fallback used when a popover hides the native presenter must use the
// same YCbCr range/matrix as the VideoToolbox surface; otherwise opening the
// Display popover visibly changes brightness (full-range streams were expanded
// a second time as limited-range BT.709).
func TestPopulateFrameFromDecodedSurfaceUsesColorMetadata(t *testing.T) {
	df := &decodedVideoFrame{}
	if !populateFrameFromDecodedSurface(df, colorMetadataTestSurface{fullRange: true, bt601: true}) {
		t.Fatal("populateFrameFromDecodedSurface returned false")
	}
	if df.image == nil {
		t.Fatal("expected a YUV image")
	}
	if !df.image.FullRange {
		t.Error("FullRange = false, want true from the decoded surface metadata")
	}
	if df.image.Matrix != ui.BT601 {
		t.Errorf("Matrix = %v, want BT601 from the decoded surface metadata", df.image.Matrix)
	}
}
