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

func TestConvert24BitDownmixAndPCMSilentMinInt16(t *testing.T) {
	raw24 := []byte{0x00, 0x00, 0x80, 0xff, 0xff, 0x7f}
	pcm24 := convertToPCM16(raw24, 1, 2, formatInfo{bits: 24})
	if len(pcm24) != 4 {
		t.Fatalf("pcm24 len = %d", len(pcm24))
	}
	if got := int16(binary.LittleEndian.Uint16(pcm24[0:])); got != -32768 {
		t.Fatalf("sample 0 = %d, want -32768", got)
	}
	if got := int16(binary.LittleEndian.Uint16(pcm24[2:])); got != 32767 {
		t.Fatalf("sample 1 = %d, want 32767", got)
	}

	// Regression: two MinInt16 samples must NOT overflow uint64 energy calculation to silent.
	minPCM := make([]byte, 4)
	binary.LittleEndian.PutUint16(minPCM[0:], uint16(0x8000))
	binary.LittleEndian.PutUint16(minPCM[2:], uint16(0x8000))
	if pcmSilent(minPCM) {
		t.Fatal("pcmSilent misclassified MinInt16 frame as silence")
	}

	// 6 channels downmixed to stereo.
	surround := make([]byte, 12)
	for c := 0; c < 6; c++ {
		binary.LittleEndian.PutUint16(surround[c*2:], uint16(int16(2000)))
	}
	stereo, outCh := downmixToStereo(surround, 6)
	if outCh != 2 || len(stereo) != 4 {
		t.Fatalf("downmix = ch=%d len=%d", outCh, len(stereo))
	}
}
