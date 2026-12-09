//go:build windows

package media

import (
	"testing"
	"unsafe"
)

// Compile-time ABI assertions verified during cross-compilation (go vet / go test -c)
// against NVIDIA Video Codec SDK 12.1 nvEncodeAPI.h on 64-bit Windows.
const (
	_ = uint(unsafe.Sizeof(nvEncFunctionList{}) - 2552)
	_ = uint(2552 - unsafe.Sizeof(nvEncFunctionList{}))
	_ = uint(unsafe.Offsetof(nvEncFunctionList{}.NvEncOpenEncodeSessionEx) - 240)
	_ = uint(240 - unsafe.Offsetof(nvEncFunctionList{}.NvEncOpenEncodeSessionEx))
	_ = uint(unsafe.Offsetof(nvEncFunctionList{}.NvEncGetEncodePresetConfigEx) - 320)
	_ = uint(320 - unsafe.Offsetof(nvEncFunctionList{}.NvEncGetEncodePresetConfigEx))

	_ = uint(unsafe.Sizeof(nvEncOpenSessionExParams{}) - 1552)
	_ = uint(1552 - unsafe.Sizeof(nvEncOpenSessionExParams{}))
	_ = uint(unsafe.Offsetof(nvEncOpenSessionExParams{}.Device) - 8)
	_ = uint(8 - unsafe.Offsetof(nvEncOpenSessionExParams{}.Device))
	_ = uint(unsafe.Offsetof(nvEncOpenSessionExParams{}.APIVersion) - 24)
	_ = uint(24 - unsafe.Offsetof(nvEncOpenSessionExParams{}.APIVersion))

	_ = uint(unsafe.Sizeof(nvEncRCParams{}) - 128)
	_ = uint(128 - unsafe.Sizeof(nvEncRCParams{}))
	_ = uint(unsafe.Offsetof(nvEncRCParams{}.AverageBitRate) - 20)
	_ = uint(20 - unsafe.Offsetof(nvEncRCParams{}.AverageBitRate))
	_ = uint(unsafe.Offsetof(nvEncRCParams{}.QpMapMode) - 96)
	_ = uint(96 - unsafe.Offsetof(nvEncRCParams{}.QpMapMode))

	_ = uint(unsafe.Sizeof(nvEncConfigH264{}) - 1792)
	_ = uint(1792 - unsafe.Sizeof(nvEncConfigH264{}))
	_ = uint(unsafe.Offsetof(nvEncConfigH264{}.H264VUIParameters) - 72)
	_ = uint(72 - unsafe.Offsetof(nvEncConfigH264{}.H264VUIParameters))
	_ = uint(unsafe.Offsetof(nvEncConfigH264{}.ChromaFormatIDC) - 192)
	_ = uint(192 - unsafe.Offsetof(nvEncConfigH264{}.ChromaFormatIDC))

	_ = uint(unsafe.Sizeof(nvEncConfigHEVC{}) - 1560)
	_ = uint(1560 - unsafe.Sizeof(nvEncConfigHEVC{}))
	_ = uint(unsafe.Offsetof(nvEncConfigHEVC{}.BitfieldFlags) - 16)
	_ = uint(16 - unsafe.Offsetof(nvEncConfigHEVC{}.BitfieldFlags))
	_ = uint(unsafe.Offsetof(nvEncConfigHEVC{}.IdrPeriod) - 20)
	_ = uint(20 - unsafe.Offsetof(nvEncConfigHEVC{}.IdrPeriod))

	_ = uint(unsafe.Sizeof(nvEncConfig{}) - 3584)
	_ = uint(3584 - unsafe.Sizeof(nvEncConfig{}))
	_ = uint(unsafe.Offsetof(nvEncConfig{}.RCParams) - 40)
	_ = uint(40 - unsafe.Offsetof(nvEncConfig{}.RCParams))
	_ = uint(unsafe.Offsetof(nvEncConfig{}.CodecConfigRaw) - 168)
	_ = uint(168 - unsafe.Offsetof(nvEncConfig{}.CodecConfigRaw))
	_ = uint(unsafe.Offsetof(nvEncConfig{}.Reserved) - 1960)
	_ = uint(1960 - unsafe.Offsetof(nvEncConfig{}.Reserved))
	_ = uint(unsafe.Offsetof(nvEncConfig{}.Reserved2) - 3072)
	_ = uint(3072 - unsafe.Offsetof(nvEncConfig{}.Reserved2))

	_ = uint(unsafe.Sizeof(nvEncPresetConfig{}) - 5128)
	_ = uint(5128 - unsafe.Sizeof(nvEncPresetConfig{}))
	_ = uint(unsafe.Offsetof(nvEncPresetConfig{}.PresetCfg) - 8)
	_ = uint(8 - unsafe.Offsetof(nvEncPresetConfig{}.PresetCfg))

	_ = uint(unsafe.Sizeof(nvEncInitializeParams{}) - 1808)
	_ = uint(1808 - unsafe.Sizeof(nvEncInitializeParams{}))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.EnablePTD) - 64)
	_ = uint(64 - unsafe.Offsetof(nvEncInitializeParams{}.EnablePTD))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.BitfieldFlags) - 68)
	_ = uint(68 - unsafe.Offsetof(nvEncInitializeParams{}.BitfieldFlags))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.PrivDataSize) - 72)
	_ = uint(72 - unsafe.Offsetof(nvEncInitializeParams{}.PrivDataSize))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.PrivData) - 80)
	_ = uint(80 - unsafe.Offsetof(nvEncInitializeParams{}.PrivData))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.EncodeConfig) - 88)
	_ = uint(88 - unsafe.Offsetof(nvEncInitializeParams{}.EncodeConfig))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.MaxEncodeWidth) - 96)
	_ = uint(96 - unsafe.Offsetof(nvEncInitializeParams{}.MaxEncodeWidth))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.TuningInfo) - 136)
	_ = uint(136 - unsafe.Offsetof(nvEncInitializeParams{}.TuningInfo))
	_ = uint(unsafe.Offsetof(nvEncInitializeParams{}.BufferFormat) - 140)
	_ = uint(140 - unsafe.Offsetof(nvEncInitializeParams{}.BufferFormat))

	_ = uint(unsafe.Sizeof(nvEncReconfigureParams{}) - 1824)
	_ = uint(1824 - unsafe.Sizeof(nvEncReconfigureParams{}))
	_ = uint(unsafe.Offsetof(nvEncReconfigureParams{}.ReInitEncodeParams) - 8)
	_ = uint(8 - unsafe.Offsetof(nvEncReconfigureParams{}.ReInitEncodeParams))

	_ = uint(unsafe.Sizeof(nvEncCreateBitstreamBuffer{}) - 776)
	_ = uint(776 - unsafe.Sizeof(nvEncCreateBitstreamBuffer{}))

	_ = uint(unsafe.Sizeof(nvEncRegisterResource{}) - 1536)
	_ = uint(1536 - unsafe.Sizeof(nvEncRegisterResource{}))
	_ = uint(unsafe.Offsetof(nvEncRegisterResource{}.ResourceToRegister) - 24)
	_ = uint(24 - unsafe.Offsetof(nvEncRegisterResource{}.ResourceToRegister))
	_ = uint(unsafe.Offsetof(nvEncRegisterResource{}.RegisteredResource) - 32)
	_ = uint(32 - unsafe.Offsetof(nvEncRegisterResource{}.RegisteredResource))

	_ = uint(unsafe.Sizeof(nvEncMapInputResource{}) - 1544)
	_ = uint(1544 - unsafe.Sizeof(nvEncMapInputResource{}))
	_ = uint(unsafe.Offsetof(nvEncMapInputResource{}.RegisteredResource) - 16)
	_ = uint(16 - unsafe.Offsetof(nvEncMapInputResource{}.RegisteredResource))
	_ = uint(unsafe.Offsetof(nvEncMapInputResource{}.MappedResource) - 24)
	_ = uint(24 - unsafe.Offsetof(nvEncMapInputResource{}.MappedResource))

	_ = uint(unsafe.Sizeof(nvEncPicParams{}) - 3360)
	_ = uint(3360 - unsafe.Sizeof(nvEncPicParams{}))
	_ = uint(unsafe.Offsetof(nvEncPicParams{}.CodecPicParams) - 80)
	_ = uint(80 - unsafe.Offsetof(nvEncPicParams{}.CodecPicParams))
	_ = uint(unsafe.Offsetof(nvEncPicParams{}.MeHintCounts) - 1632)
	_ = uint(1632 - unsafe.Offsetof(nvEncPicParams{}.MeHintCounts))
	_ = uint(unsafe.Offsetof(nvEncPicParams{}.QpDeltaMap) - 1712)
	_ = uint(1712 - unsafe.Offsetof(nvEncPicParams{}.QpDeltaMap))
	_ = uint(unsafe.Offsetof(nvEncPicParams{}.QpDeltaMapSize) - 1720)
	_ = uint(1720 - unsafe.Offsetof(nvEncPicParams{}.QpDeltaMapSize))

	_ = uint(unsafe.Sizeof(nvEncLockBitstream{}) - 1552)
	_ = uint(1552 - unsafe.Sizeof(nvEncLockBitstream{}))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.OutputBitstream) - 8)
	_ = uint(8 - unsafe.Offsetof(nvEncLockBitstream{}.OutputBitstream))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.SliceOffsets) - 16)
	_ = uint(16 - unsafe.Offsetof(nvEncLockBitstream{}.SliceOffsets))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.FrameIdx) - 24)
	_ = uint(24 - unsafe.Offsetof(nvEncLockBitstream{}.FrameIdx))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.BitstreamSizeInBytes) - 36)
	_ = uint(36 - unsafe.Offsetof(nvEncLockBitstream{}.BitstreamSizeInBytes))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.OutputTimeStamp) - 40)
	_ = uint(40 - unsafe.Offsetof(nvEncLockBitstream{}.OutputTimeStamp))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.OutputDuration) - 48)
	_ = uint(48 - unsafe.Offsetof(nvEncLockBitstream{}.OutputDuration))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.BitstreamBufferPtr) - 56)
	_ = uint(56 - unsafe.Offsetof(nvEncLockBitstream{}.BitstreamBufferPtr))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.PictureType) - 64)
	_ = uint(64 - unsafe.Offsetof(nvEncLockBitstream{}.PictureType))
	_ = uint(unsafe.Offsetof(nvEncLockBitstream{}.FrameAvgQP) - 72)
	_ = uint(72 - unsafe.Offsetof(nvEncLockBitstream{}.FrameAvgQP))

	_ = uint(unsafe.Sizeof(dxgiAdapterDesc1{}) - 312)
	_ = uint(312 - unsafe.Sizeof(dxgiAdapterDesc1{}))
	_ = uint(unsafe.Offsetof(dxgiAdapterDesc1{}.VendorID) - 256)
	_ = uint(256 - unsafe.Offsetof(dxgiAdapterDesc1{}.VendorID))
	_ = uint(unsafe.Offsetof(dxgiAdapterDesc1{}.DedicatedVideoMemory) - 272)
	_ = uint(272 - unsafe.Offsetof(dxgiAdapterDesc1{}.DedicatedVideoMemory))
	_ = uint(unsafe.Offsetof(dxgiAdapterDesc1{}.Flags) - 304)
	_ = uint(304 - unsafe.Offsetof(dxgiAdapterDesc1{}.Flags))
)

func TestNVENCABIStructLayouts(t *testing.T) {
	if got := unsafe.Sizeof(nvEncConfig{}); got != 3584 {
		t.Fatalf("sizeof(nvEncConfig)=%d, want 3584", got)
	}
	if got := unsafe.Sizeof(nvEncInitializeParams{}); got != 1808 {
		t.Fatalf("sizeof(nvEncInitializeParams)=%d, want 1808", got)
	}
	if got := unsafe.Sizeof(nvEncPicParams{}); got != 3360 {
		t.Fatalf("sizeof(nvEncPicParams)=%d, want 3360", got)
	}
	if got := unsafe.Sizeof(nvEncLockBitstream{}); got != 1552 {
		t.Fatalf("sizeof(nvEncLockBitstream)=%d, want 1552", got)
	}
	if got := unsafe.Offsetof(nvEncPicParams{}.QpDeltaMap); got != 1712 {
		t.Fatalf("offsetof(nvEncPicParams.QpDeltaMap)=%d, want 1712", got)
	}
	if got := unsafe.Offsetof(nvEncLockBitstream{}.BitstreamBufferPtr); got != 56 {
		t.Fatalf("offsetof(nvEncLockBitstream.BitstreamBufferPtr)=%d, want 56", got)
	}
}

func TestNVENCHEVCBitfields(t *testing.T) {
	e := &nvencEncoder{cfg: EncoderConfig{Codec: CodecHEVC, Chroma444: true}}
	e.intraPeriod.Store(60)
	e.applyCodecSpecificConfig()
	hevc := (*nvEncConfigHEVC)(unsafe.Pointer(&e.encConfig.CodecConfigRaw[0]))
	if hevc.BitfieldFlags&(1<<7) == 0 {
		t.Fatalf("expected repeatSPSPPS at bit 7, flags=0x%x", hevc.BitfieldFlags)
	}
	if hevc.BitfieldFlags&(1<<8) == 0 {
		t.Fatalf("expected enableIntraRefresh at bit 8, flags=0x%x", hevc.BitfieldFlags)
	}
	if chroma := (hevc.BitfieldFlags >> 9) & 0x3; chroma != 3 {
		t.Fatalf("expected chromaFormatIDC=3 at bits 9..10, got %d (flags=0x%x)", chroma, hevc.BitfieldFlags)
	}
}
