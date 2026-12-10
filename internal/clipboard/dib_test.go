package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestSupportsFilesForOS(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		if !SupportsFilesForOS(goos) {
			t.Fatalf("expected SupportsFilesForOS(%q) == true", goos)
		}
	}
	for _, goos := range []string{"freebsd", "android", "ios", ""} {
		if SupportsFilesForOS(goos) {
			t.Fatalf("expected SupportsFilesForOS(%q) == false", goos)
		}
	}
	wantCurrent := runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"
	if SupportsFiles() != wantCurrent {
		t.Fatalf("SupportsFiles() = %v, want %v", SupportsFiles(), wantCurrent)
	}
}

func makeDIB(headerSize uint32, width, height int32, bitCount uint16, compression uint32, clrUsed uint32, masks [4]uint32, pixelData []byte) []byte {
	buf := make([]byte, headerSize)
	binary.LittleEndian.PutUint32(buf[0:4], headerSize)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(width))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(height))
	binary.LittleEndian.PutUint16(buf[12:14], 1)
	binary.LittleEndian.PutUint16(buf[14:16], bitCount)
	binary.LittleEndian.PutUint32(buf[16:20], compression)
	binary.LittleEndian.PutUint32(buf[32:36], clrUsed)

	if headerSize >= dibHeaderV4Size {
		binary.LittleEndian.PutUint32(buf[40:44], masks[0])
		binary.LittleEndian.PutUint32(buf[44:48], masks[1])
		binary.LittleEndian.PutUint32(buf[48:52], masks[2])
		binary.LittleEndian.PutUint32(buf[52:56], masks[3])
	} else if compression == biBitfields {
		extra := make([]byte, 12)
		binary.LittleEndian.PutUint32(extra[0:4], masks[0])
		binary.LittleEndian.PutUint32(extra[4:8], masks[1])
		binary.LittleEndian.PutUint32(extra[8:12], masks[2])
		buf = append(buf, extra...)
	}

	if clrUsed > 0 {
		buf = append(buf, make([]byte, clrUsed*4)...)
	}
	buf = append(buf, pixelData...)
	return buf
}

func decodePNGNRGBA(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x, y, color.NRGBAModel.Convert(img.At(x, y)))
		}
	}
	return out
}

func TestDecodeDIBToPNGVariants(t *testing.T) {
	t.Run("24bit_bottom_up_with_stride_padding", func(t *testing.T) {
		// 3x2 image -> row size 9 bytes padded to 12 bytes per row.
		// Bottom-up: row 0 in DIB is y=1 (bottom), row 1 in DIB is y=0 (top).
		pixels := []byte{
			// y=1 (bottom): B,G,R for x=0,1,2 + 3 pad bytes
			0x01, 0x02, 0x03, 0x11, 0x12, 0x13, 0x21, 0x22, 0x23, 0xaa, 0xbb, 0xcc,
			// y=0 (top): B,G,R for x=0,1,2 + 3 pad bytes
			0x31, 0x32, 0x33, 0x41, 0x42, 0x43, 0x51, 0x52, 0x53, 0xdd, 0xee, 0xff,
		}
		dib := makeDIB(dibHeaderInfoSize, 3, 2, 24, biRGB, 0, [4]uint32{}, pixels)
		out, err := decodeDIBToPNG(dib)
		if err != nil {
			t.Fatalf("decodeDIBToPNG: %v", err)
		}
		got := decodePNGNRGBA(t, out)
		if got.Bounds().Dx() != 3 || got.Bounds().Dy() != 2 {
			t.Fatalf("bounds = %v, want 3x2", got.Bounds())
		}
		if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x33, G: 0x32, B: 0x31, A: 0xff}) {
			t.Fatalf("(0,0) = %+v", px)
		}
		if px := got.NRGBAAt(2, 1); px != (color.NRGBA{R: 0x23, G: 0x22, B: 0x21, A: 0xff}) {
			t.Fatalf("(2,1) = %+v", px)
		}
	})

	t.Run("24bit_top_down", func(t *testing.T) {
		// 1x2 image -> stride 4 bytes (3 + 1 pad). Negative height => top-down.
		pixels := []byte{
			0x10, 0x20, 0x30, 0x00, // y=0
			0x40, 0x50, 0x60, 0x00, // y=1
		}
		dib := makeDIB(dibHeaderInfoSize, 1, -2, 24, biRGB, 0, [4]uint32{}, pixels)
		out, err := decodeDIBToPNG(dib)
		if err != nil {
			t.Fatalf("decodeDIBToPNG: %v", err)
		}
		got := decodePNGNRGBA(t, out)
		if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x30, G: 0x20, B: 0x10, A: 0xff}) {
			t.Fatalf("(0,0) = %+v", px)
		}
		if px := got.NRGBAAt(0, 1); px != (color.NRGBA{R: 0x60, G: 0x50, B: 0x40, A: 0xff}) {
			t.Fatalf("(0,1) = %+v", px)
		}
	})

	t.Run("32bit_BGRX_all_zero_alpha_promoted_to_opaque", func(t *testing.T) {
		pixels := []byte{
			0x00, 0x80, 0xff, 0x00, // x=0: R=255, G=128, B=0, A=0 -> promoted to 255
			0xaa, 0xbb, 0xcc, 0x00, // x=1: R=0xcc, G=0xbb, B=0xaa, A=0 -> promoted to 255
		}
		dib := makeDIB(dibHeaderInfoSize, 2, -1, 32, biRGB, 0, [4]uint32{}, pixels)
		out, err := decodeDIBToPNG(dib)
		if err != nil {
			t.Fatalf("decodeDIBToPNG: %v", err)
		}
		got := decodePNGNRGBA(t, out)
		if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0xff, G: 0x80, B: 0x00, A: 0xff}) {
			t.Fatalf("(0,0) = %+v, want opaque promoted", px)
		}
		if px := got.NRGBAAt(1, 0); px != (color.NRGBA{R: 0xcc, G: 0xbb, B: 0xaa, A: 0xff}) {
			t.Fatalf("(1,0) = %+v, want opaque promoted", px)
		}
	})

	t.Run("32bit_BGRA_preserves_nonzero_alpha", func(t *testing.T) {
		pixels := []byte{
			0x10, 0x20, 0x30, 0x80,
			0x40, 0x50, 0x60, 0x00,
		}
		dib := makeDIB(dibHeaderInfoSize, 2, -1, 32, biRGB, 0, [4]uint32{}, pixels)
		out, err := decodeDIBToPNG(dib)
		if err != nil {
			t.Fatalf("decodeDIBToPNG: %v", err)
		}
		got := decodePNGNRGBA(t, out)
		if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x30, G: 0x20, B: 0x10, A: 0x80}) {
			t.Fatalf("(0,0) = %+v", px)
		}
		if px := got.NRGBAAt(1, 0); px.A != 0x00 {
			t.Fatalf("(1,0) alpha = %d, want 0", px.A)
		}
	})

	t.Run("BITMAPINFOHEADER_32bit_BI_BITFIELDS_custom_RGBA", func(t *testing.T) {
		// RGBA little-endian masks (R in low byte, G in byte 1, B in byte 2).
		masks := [4]uint32{0x000000ff, 0x0000ff00, 0x00ff0000, 0}
		pixels := []byte{0xde, 0xad, 0xbe, 0x00}
		dib := makeDIB(dibHeaderInfoSize, 1, -1, 32, biBitfields, 0, masks, pixels)
		out, err := decodeDIBToPNG(dib)
		if err != nil {
			t.Fatalf("decodeDIBToPNG: %v", err)
		}
		got := decodePNGNRGBA(t, out)
		if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0xde, G: 0xad, B: 0xbe, A: 0xff}) {
			t.Fatalf("(0,0) = %+v", px)
		}
	})

	t.Run("BITMAPV4HEADER_and_BITMAPV5HEADER_BI_BITFIELDS_with_slack", func(t *testing.T) {
		masks := [4]uint32{0x00ff0000, 0x0000ff00, 0x000000ff, 0xff000000}
		pixels := []byte{
			0x05, 0x06, 0x07, 0x7f,
			0x01, 0x02, 0x03, 0xff,
		}
		for _, hdrSize := range []uint32{dibHeaderV4Size, dibHeaderV5Size} {
			dib := makeDIB(hdrSize, 2, -1, 32, biBitfields, 2, masks, pixels)
			// Append Win32 GlobalSize allocator slack.
			dib = append(dib, 0x00, 0x00, 0x00, 0x00)
			out, err := decodeDIBToPNG(dib)
			if err != nil {
				t.Fatalf("hdrSize=%d decodeDIBToPNG: %v", hdrSize, err)
			}
			got := decodePNGNRGBA(t, out)
			if px := got.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x07, G: 0x06, B: 0x05, A: 0x7f}) {
				t.Fatalf("hdrSize=%d (0,0) = %+v", hdrSize, px)
			}
			if px := got.NRGBAAt(1, 0); px != (color.NRGBA{R: 0x03, G: 0x02, B: 0x01, A: 0xff}) {
				t.Fatalf("hdrSize=%d (1,0) = %+v", hdrSize, px)
			}
		}
	})
}

func TestDecodeDIBToPNGRejectsMalformedInputs(t *testing.T) {
	validMasks := [4]uint32{0x00ff0000, 0x0000ff00, 0x000000ff, 0xff000000}
	cases := []struct {
		name string
		dib  []byte
	}{
		{name: "empty", dib: nil},
		{name: "short_header", dib: make([]byte, 20)},
		{name: "bad_header_size", dib: makeDIB(44, 1, 1, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "v5_truncated_header", dib: func() []byte {
			b := make([]byte, 60)
			binary.LittleEndian.PutUint32(b[0:4], dibHeaderV5Size)
			return b
		}()},
		{name: "bad_planes", dib: func() []byte {
			b := makeDIB(dibHeaderInfoSize, 1, 1, 32, biRGB, 0, validMasks, make([]byte, 4))
			binary.LittleEndian.PutUint16(b[12:14], 2)
			return b
		}()},
		{name: "bad_bitcount", dib: makeDIB(dibHeaderInfoSize, 1, 1, 16, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "bad_compression", dib: makeDIB(dibHeaderInfoSize, 1, 1, 32, 1, 0, validMasks, make([]byte, 4))},
		{name: "bitfields_24bit", dib: makeDIB(dibHeaderInfoSize, 1, 1, 24, biBitfields, 0, validMasks, make([]byte, 4))},
		{name: "zero_width", dib: makeDIB(dibHeaderInfoSize, 0, 1, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "negative_width", dib: makeDIB(dibHeaderInfoSize, -4, 1, 32, biRGB, 0, validMasks, make([]byte, 16))},
		{name: "zero_height", dib: makeDIB(dibHeaderInfoSize, 1, 0, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "min_int32_height", dib: makeDIB(dibHeaderInfoSize, 1, math.MinInt32, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "width_over_limit", dib: makeDIB(dibHeaderInfoSize, maxDIBDimension+1, 1, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "pixels_over_limit", dib: makeDIB(dibHeaderInfoSize, 8000, 5000, 32, biRGB, 0, validMasks, make([]byte, 4))},
		{name: "overlapping_masks", dib: makeDIB(dibHeaderV5Size, 1, 1, 32, biBitfields, 0, [4]uint32{0x00ff0000, 0x00ff0000, 0x000000ff, 0}, make([]byte, 4))},
		{name: "noncontiguous_mask", dib: makeDIB(dibHeaderV5Size, 1, 1, 32, biBitfields, 0, [4]uint32{0x00ff0100, 0x000000f0, 0x0000000f, 0}, make([]byte, 4))},
		{name: "truncated_pixels", dib: makeDIB(dibHeaderInfoSize, 2, 2, 32, biRGB, 0, validMasks, make([]byte, 12))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeDIBToPNG(tc.dib); err == nil {
				t.Fatalf("decodeDIBToPNG(%s) succeeded, want error", tc.name)
			}
		})
	}
}

type fakeWindowsClipboard struct {
	hasPNG     bool
	pngData    []byte
	pngErr     error
	hasDIBV5   bool
	dibV5Data  []byte
	dibV5Err   error
	hasDIB     bool
	dibData    []byte
	dibErr     error
	hasHDrop   bool
	hdropPaths []string
	hdropErr   error
	hdropRead  bool
	hasText    bool
	textData   []byte
	textErr    error
}

func (f *fakeWindowsClipboard) HasPNG() bool               { return f.hasPNG }
func (f *fakeWindowsClipboard) ReadPNG() ([]byte, error)   { return f.pngData, f.pngErr }
func (f *fakeWindowsClipboard) HasDIBV5() bool             { return f.hasDIBV5 }
func (f *fakeWindowsClipboard) ReadDIBV5() ([]byte, error) { return f.dibV5Data, f.dibV5Err }
func (f *fakeWindowsClipboard) HasDIB() bool               { return f.hasDIB }
func (f *fakeWindowsClipboard) ReadDIB() ([]byte, error)   { return f.dibData, f.dibErr }
func (f *fakeWindowsClipboard) HasHDrop() bool             { return f.hasHDrop }
func (f *fakeWindowsClipboard) ReadHDrop() ([]string, error) {
	f.hdropRead = true
	return f.hdropPaths, f.hdropErr
}
func (f *fakeWindowsClipboard) HasUnicodeText() bool             { return f.hasText }
func (f *fakeWindowsClipboard) ReadUnicodeText() ([]byte, error) { return f.textData, f.textErr }

func makeSamplePNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, c)
	img.SetNRGBA(1, 0, c)
	img.SetNRGBA(0, 1, c)
	img.SetNRGBA(1, 1, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWindowsClipboardReadPrecedence(t *testing.T) {
	dir := t.TempDir()
	tempShot := filepath.Join(dir, "PixPin_temp.png")
	samplePNG := makeSamplePNG(t, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	sampleDIB := makeDIB(dibHeaderInfoSize, 1, -1, 32, biRGB, 0, [4]uint32{}, []byte{0x01, 0x02, 0x03, 0x00})
	sampleDIBV5 := makeDIB(dibHeaderV5Size, 1, -1, 32, biBitfields, 0, [4]uint32{0x00ff0000, 0x0000ff00, 0x000000ff, 0xff000000}, []byte{0x44, 0x55, 0x66, 0xff})

	t.Run("PNG_beats_HDROP_and_trims_IEND", func(t *testing.T) {
		padded := append(append([]byte(nil), samplePNG...), 0xde, 0xad, 0xbe, 0xef)
		src := &fakeWindowsClipboard{
			hasPNG:     true,
			pngData:    padded,
			hasDIB:     true,
			dibData:    sampleDIB,
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
		}
		kind, got, err := readWindowsClipboard(src)
		if err != nil {
			t.Fatalf("readWindowsClipboard: %v", err)
		}
		if kind != KindPNG {
			t.Fatalf("kind = %d, want KindPNG", kind)
		}
		if !bytes.Equal(got, samplePNG) {
			t.Fatalf("PNG output length = %d, want trimmed %d", len(got), len(samplePNG))
		}
		if src.hdropRead {
			t.Fatal("HDROP must not be read when PNG is present")
		}
	})

	t.Run("DIBV5_beats_DIB_and_HDROP", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasDIBV5:   true,
			dibV5Data:  sampleDIBV5,
			hasDIB:     true,
			dibData:    sampleDIB,
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
		}
		kind, got, err := readWindowsClipboard(src)
		if err != nil || kind != KindPNG {
			t.Fatalf("got (%d, err=%v), want KindPNG", kind, err)
		}
		img := decodePNGNRGBA(t, got)
		if px := img.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x66, G: 0x55, B: 0x44, A: 0xff}) {
			t.Fatalf("pixel = %+v, want DIBV5 color", px)
		}
		if src.hdropRead {
			t.Fatal("HDROP must not be read when DIBV5 is present")
		}
	})

	t.Run("DIB_beats_HDROP_for_PixPin_screenshots", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasDIB:     true,
			dibData:    sampleDIB,
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
		}
		kind, got, err := readWindowsClipboard(src)
		if err != nil || kind != KindPNG {
			t.Fatalf("got (%d, err=%v), want KindPNG", kind, err)
		}
		img := decodePNGNRGBA(t, got)
		if px := img.NRGBAAt(0, 0); px != (color.NRGBA{R: 0x03, G: 0x02, B: 0x01, A: 0xff}) {
			t.Fatalf("pixel = %+v, want DIB color", px)
		}
		if src.hdropRead {
			t.Fatal("HDROP must not be read when DIB is present")
		}
	})

	t.Run("badPNG_falls_back_to_valid_DIB_not_HDROP", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasPNG:     true,
			pngData:    []byte("corrupt-png"),
			hasDIB:     true,
			dibData:    sampleDIB,
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
		}
		kind, _, err := readWindowsClipboard(src)
		if err != nil || kind != KindPNG {
			t.Fatalf("got (%d, err=%v), want KindPNG from DIB fallback", kind, err)
		}
		if src.hdropRead {
			t.Fatal("HDROP must not be read when image formats are present")
		}
	})

	t.Run("badPNG_with_HDROP_never_falls_through_to_KindFiles", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasPNG:     true,
			pngData:    []byte("corrupt-png"),
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
			hasText:    true,
			textData:   []byte(tempShot),
		}
		kind, _, err := readWindowsClipboard(src)
		if err == nil {
			t.Fatalf("expected error for corrupt PNG, got kind=%d", kind)
		}
		if kind == KindFiles {
			t.Fatal("corrupt PNG must NEVER fall through to KindFiles")
		}
		if src.hdropRead {
			t.Fatal("HDROP must NEVER be read when an image format is available")
		}
	})

	t.Run("oversized_PNG_read_error_with_HDROP_never_falls_through_to_KindFiles", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasPNG:     true,
			pngErr:     errors.New("clipboard data has invalid size"),
			hasHDrop:   true,
			hdropPaths: []string{tempShot},
		}
		kind, _, err := readWindowsClipboard(src)
		if err == nil || kind == KindFiles || src.hdropRead {
			t.Fatalf("oversized PNG must fail closed without touching HDROP: kind=%d err=%v hdropRead=%v", kind, err, src.hdropRead)
		}
	})

	t.Run("HDROP_only_returns_KindFiles", func(t *testing.T) {
		wantPaths := []string{filepath.Join(dir, "doc.txt")}
		src := &fakeWindowsClipboard{
			hasHDrop:   true,
			hdropPaths: wantPaths,
		}
		kind, data, err := readWindowsClipboard(src)
		if err != nil || kind != KindFiles {
			t.Fatalf("got (%d, err=%v), want KindFiles", kind, err)
		}
		gotPaths, err := DecodeFiles(data)
		if err != nil || !slices.Equal(gotPaths, wantPaths) {
			t.Fatalf("decoded paths = %#v err=%v, want %#v", gotPaths, err, wantPaths)
		}
	})

	t.Run("text_only_returns_KindText", func(t *testing.T) {
		src := &fakeWindowsClipboard{
			hasText:  true,
			textData: []byte("hello clipboard"),
		}
		kind, data, err := readWindowsClipboard(src)
		if err != nil || kind != KindText || string(data) != "hello clipboard" {
			t.Fatalf("got (%d, %q, %v), want KindText", kind, data, err)
		}
	})
}
