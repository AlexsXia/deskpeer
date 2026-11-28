//go:build windows

package audio

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"
)

func TestConvertFloat32ToPCM16(t *testing.T) {
	raw := make([]byte, 12)
	binary.LittleEndian.PutUint32(raw[0:], math.Float32bits(-1))
	binary.LittleEndian.PutUint32(raw[4:], math.Float32bits(0))
	binary.LittleEndian.PutUint32(raw[8:], math.Float32bits(1))
	got := convertToPCM16(raw, 1, 3, formatInfo{float: true, bits: 32})
	if len(got) != 6 {
		t.Fatalf("len = %d", len(got))
	}
	if int16(binary.LittleEndian.Uint16(got[0:])) != -32767 || int16(binary.LittleEndian.Uint16(got[2:])) != 0 || int16(binary.LittleEndian.Uint16(got[4:])) != 32767 {
		t.Fatalf("converted = %v", got)
	}
}

func TestWaveHeaderLayout(t *testing.T) {
	if size := unsafe.Sizeof(waveHdr{}); size != 48 {
		t.Fatalf("WAVEHDR size = %d, want 48", size)
	}
	if size := unsafe.Sizeof(waveFormatEx{}); size != 20 {
		t.Fatalf("WAVEFORMATEX storage size = %d, want 20", size)
	}
}
