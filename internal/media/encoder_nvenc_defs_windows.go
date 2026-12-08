//go:build windows

package media

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// Pin NVENC Video Codec SDK 12.1 ABI consistently across all structs & versions.
	nvEncAPIMajorVersion uint32 = 12
	nvEncAPIMinorVersion uint32 = 1
	nvEncAPIVersion      uint32 = nvEncAPIMajorVersion | (nvEncAPIMinorVersion << 24)

	nvEncSuccess             uint32 = 0
	nvEncErrInvalidVersion   uint32 = 15
	nvEncDeviceTypeDirectX   uint32 = 0x0
	nvEncInputResDirectX     uint32 = 0x0
	nvEncBufferFormatNV12    uint32 = 0x00000001
	nvEncBufferFormatARGB    uint32 = 0x01000000
	nvEncBufferFormatAYUV    uint32 = 0x04000000
	nvEncTuningUltraLowLat   uint32 = 0x3
	nvEncParamsRC_CBR        uint32 = 0x2
	nvEncPicStructFrame      uint32 = 0x01
	nvEncPicTypeIDR          uint32 = 0x03
	nvEncPicFlagForceIntra   uint32 = 0x1
	nvEncPicFlagForceIDR     uint32 = 0x2
	nvEncPicFlagOutputSPSPPS uint32 = 0x4
	nvEncQPMapDelta          uint32 = 0x2
)

func nvEncStructVersion(apiVer uint32, structVer uint32) uint32 {
	return apiVer | (structVer << 16) | (0x7 << 28)
}

func nvEncStructVersionFlagged(apiVer uint32, structVer uint32) uint32 {
	return nvEncStructVersion(apiVer, structVer) | (1 << 31)
}

var (
	nvEncCodecH264 = windows.GUID{Data1: 0x6bc82762, Data2: 0x4e63, Data3: 0x4ca4, Data4: [8]byte{0xaa, 0x85, 0x1e, 0x50, 0xf3, 0x21, 0xf6, 0xbf}}
	nvEncCodecHEVC = windows.GUID{Data1: 0x790cdc88, Data2: 0x4522, Data3: 0x4d7b, Data4: [8]byte{0x94, 0x25, 0xbd, 0xa9, 0x97, 0x5f, 0x76, 0x03}}
	nvEncCodecAV1  = windows.GUID{Data1: 0x0a352289, Data2: 0x0aa7, Data3: 0x4759, Data4: [8]byte{0x86, 0x2d, 0x5d, 0x15, 0xcd, 0x16, 0xd2, 0x54}}

	nvEncPresetP1 = windows.GUID{Data1: 0xfc0a8d3e, Data2: 0x45f8, Data3: 0x4cf8, Data4: [8]byte{0x80, 0xc7, 0x29, 0x88, 0x71, 0x59, 0x0e, 0xbf}}
	nvEncPresetP4 = windows.GUID{Data1: 0x90a7b826, Data2: 0xdf06, Data3: 0x4862, Data4: [8]byte{0xb9, 0xd2, 0xcd, 0x6d, 0x73, 0xa0, 0x86, 0x81}}

	nvEncProfileH264High    = windows.GUID{Data1: 0xe7cbc309, Data2: 0x4f7a, Data3: 0x4b89, Data4: [8]byte{0xaf, 0x2a, 0xd5, 0x37, 0xc9, 0x2b, 0xe3, 0x10}}
	nvEncProfileH264High444 = windows.GUID{Data1: 0x7ac663cb, Data2: 0xa598, Data3: 0x4960, Data4: [8]byte{0xb8, 0x44, 0x33, 0x9b, 0x26, 0x1a, 0x7d, 0x52}}
	nvEncProfileHEVCMain    = windows.GUID{Data1: 0xb514c39a, Data2: 0xb55b, Data3: 0x40fa, Data4: [8]byte{0x87, 0x8f, 0xf1, 0x25, 0x3b, 0x4d, 0xfd, 0xec}}
	nvEncProfileHEVCMain444 = windows.GUID{Data1: 0x51ec32b5, Data2: 0x1b4c, Data3: 0x453c, Data4: [8]byte{0x9c, 0xbd, 0xb6, 0x16, 0xbd, 0x62, 0x13, 0x41}} // NV_ENC_HEVC_PROFILE_FREXT_GUID
	nvEncProfileAV1Main     = windows.GUID{Data1: 0x5f2a39f5, Data2: 0xf14e, Data3: 0x4f95, Data4: [8]byte{0x9a, 0x9e, 0xb7, 0x6d, 0x56, 0x8f, 0xcf, 0x97}}
)

type nvEncFunctionList struct {
	Version                        uint32
	Reserved                       uint32
	NvEncOpenEncodeSession         uintptr
	NvEncGetEncodeGUIDCount        uintptr
	NvEncGetEncodeProfileGUIDCount uintptr
	NvEncGetEncodeProfileGUIDs     uintptr
	NvEncGetEncodeGUIDs            uintptr
	NvEncGetInputFormatCount       uintptr
	NvEncGetInputFormats           uintptr
	NvEncGetEncodeCaps             uintptr
	NvEncGetEncodePresetCount      uintptr
	NvEncGetEncodePresetGUIDs      uintptr
	NvEncGetEncodePresetConfig     uintptr
	NvEncInitializeEncoder         uintptr
	NvEncCreateInputBuffer         uintptr
	NvEncDestroyInputBuffer        uintptr
	NvEncCreateBitstreamBuffer     uintptr
	NvEncDestroyBitstreamBuffer    uintptr
	NvEncEncodePicture             uintptr
	NvEncLockBitstream             uintptr
	NvEncUnlockBitstream           uintptr
	NvEncLockInputBuffer           uintptr
	NvEncUnlockInputBuffer         uintptr
	NvEncGetEncodeStats            uintptr
	NvEncGetSequenceParams         uintptr
	NvEncRegisterAsyncEvent        uintptr
	NvEncUnregisterAsyncEvent      uintptr
	NvEncMapInputResource          uintptr
	NvEncUnmapInputResource        uintptr
	NvEncDestroyEncoder            uintptr
	NvEncInvalidateRefFrames       uintptr
	NvEncOpenEncodeSessionEx       uintptr
	NvEncRegisterResource          uintptr
	NvEncUnregisterResource        uintptr
	NvEncReconfigureEncoder        uintptr
	Reserved1                      uintptr
	NvEncCreateMVBuffer            uintptr
	NvEncDestroyMVBuffer           uintptr
	NvEncRunMotionEstimationOnly   uintptr
	NvEncGetLastErrorString        uintptr
	NvEncSetIOCudaStreams          uintptr
	NvEncGetEncodePresetConfigEx   uintptr
	NvEncGetSequenceParamEx        uintptr
	Reserved2                      [277]uintptr
}

type nvEncOpenSessionExParams struct {
	Version    uint32
	DeviceType uint32
	Device     uintptr
	Reserved   uintptr
	APIVersion uint32
	Reserved1  [253]uint32
	Reserved2  [64]uintptr
}

type nvEncRCParams struct {
	Version                uint32
	RateControlMode        uint32
	ConstQP                [3]uint32
	AverageBitRate         uint32
	MaxBitRate             uint32
	VbvBufferSize          uint32
	VbvInitialDelay        uint32
	BitfieldFlags          uint32
	MinQP                  [3]uint32
	MaxQP                  [3]uint32
	InitialRCQP            [3]uint32
	TemporallayerIdxMask   uint32
	TemporalLayerQP        [8]byte
	TargetQuality          uint8
	TargetQualityLSB       uint8
	LookaheadDepth         uint16
	LowDelayKeyFrameMult   uint8
	YDcQPIndexOffset       int8
	UDcQPIndexOffset       int8
	VDcQPIndexOffset       int8
	QpMapMode              uint32
	MultiPass              uint32
	AlphaLayerBitrateRatio uint32
	CbQPIndexOffset        int8
	CrQPIndexOffset        int8
	Reserved2              uint16
	Reserved               [4]uint32
}

type nvEncConfigH264 struct {
	BitfieldFlags       uint32
	Level               uint32
	IdrPeriod           uint32
	SeparateColourPlane uint32
	DisableDeblocking   uint32
	NumTemporalLayers   uint32
	SpsId               uint32
	PpsId               uint32
	AdaptiveTransform   uint32
	FmoMode             uint32
	BdirectMode         uint32
	EntropyCodingMode   uint32
	StereoMode          uint32
	IntraRefreshPeriod  uint32
	IntraRefreshCnt     uint32
	MaxNumRefFrames     uint32
	SliceMode           uint32
	SliceModeData       uint32
	H264VUIParameters   [28]uint32 // NV_ENC_CONFIG_H264_VUI_PARAMETERS: 16 fields + reserved[12] = 112 bytes
	LtrNumFrames        uint32
	LtrTrustMode        uint32
	ChromaFormatIDC     uint32
	MaxTemporalLayers   uint32
	UseBFramesAsRef     uint32
	NumRefL0            uint32
	NumRefL1            uint32
	Reserved1           [267]uint32
	Reserved2           [64]uintptr
}

type nvEncConfigHEVC struct {
	Level                     uint32
	Tier                      uint32
	MinCUSize                 uint32
	MaxCUSize                 uint32
	BitfieldFlags             uint32
	IdrPeriod                 uint32
	IntraRefreshPeriod        uint32
	IntraRefreshCnt           uint32
	MaxNumRefFramesInDPB      uint32
	LtrNumFrames              uint32
	VpsId                     uint32
	SpsId                     uint32
	PpsId                     uint32
	SliceMode                 uint32
	SliceModeData             uint32
	MaxTemporalLayersMinus1   uint32
	HevcVUIParameters         [28]uint32 // typedef NV_ENC_CONFIG_H264_VUI_PARAMETERS = 112 bytes
	LtrTrustMode              uint32
	UseBFramesAsRef           uint32
	NumRefL0                  uint32
	NumRefL1                  uint32
	Reserved1                 [214]uint32
	Reserved2                 [64]uintptr
}

type nvEncConfig struct {
	Version            uint32
	ProfileGUID        windows.GUID
	GopLength          uint32
	FrameIntervalP     int32
	MonoChromeEncoding uint32
	FrameFieldMode     uint32
	MvPrecision        uint32
	RCParams           nvEncRCParams
	CodecConfigRaw     [224]uint64 // union NV_ENC_CODEC_CONFIG: 1792 bytes, 8-byte aligned
	Reserved           [278]uint32
	Reserved2          [64]uintptr
}

type nvEncPresetConfig struct {
	Version   uint32
	PresetCfg nvEncConfig
	Reserved1 [255]uint32
	Reserved2 [64]uintptr
}

type nvEncInitializeParams struct {
	Version                 uint32
	EncodeGUID              windows.GUID
	PresetGUID              windows.GUID
	EncodeWidth             uint32
	EncodeHeight            uint32
	DarWidth                uint32
	DarHeight               uint32
	FrameRateNum            uint32
	FrameRateDen            uint32
	EnableEncodeAsync       uint32
	EnablePTD               uint32
	BitfieldFlags           uint32 // reportSliceOffsets..reservedBitFields packed into one uint32
	PrivDataSize            uint32
	PrivData                uintptr // 4B implicit padding before pointer -> offset 80
	EncodeConfig            *nvEncConfig
	MaxEncodeWidth          uint32
	MaxEncodeHeight         uint32
	MaxMEHintCountsPerBlock [8]uint32 // 2 * sizeof(NVENC_EXTERNAL_ME_HINT_COUNTS_PER_BLOCKTYPE) = 32 bytes
	TuningInfo              uint32
	BufferFormat            uint32
	NumStateBuffers         uint32
	OutputStatsLevel        uint32
	Reserved1               [285]uint32
	Reserved2               [64]uintptr
}

type nvEncReconfigureParams struct {
	Version            uint32
	ReInitEncodeParams nvEncInitializeParams
	Flags              uint32 // bit0=resetEncoder, bit1=forceIDR, bits2..31=reserved
}

type nvEncCreateBitstreamBuffer struct {
	Version            uint32
	Size               uint32
	MemoryHeap         uint32
	Reserved           uint32
	BitstreamBuffer    uintptr
	BitstreamBufferPtr uintptr
	Reserved1          [58]uint32
	Reserved2          [64]uintptr
}

type nvEncRegisterResource struct {
	Version            uint32
	ResourceType       uint32
	Width              uint32
	Height             uint32
	Pitch              uint32
	SubResourceIndex   uint32
	ResourceToRegister uintptr
	RegisteredResource uintptr
	BufferFormat       uint32
	BufferUsage        uint32
	InputFencePoint    uintptr
	ChromaOffset       [2]uint32
	Reserved1          [245]uint32
	Reserved2          [61]uintptr
}

type nvEncMapInputResource struct {
	Version            uint32
	SubResourceIndex   uint32
	InputResource      uintptr
	RegisteredResource uintptr
	MappedResource     uintptr
	MappedBufferFmt    uint32
	Reserved1          [251]uint32
	Reserved2          [63]uintptr
}

type nvEncPicParams struct {
	Version           uint32
	InputWidth        uint32
	InputHeight       uint32
	InputPitch        uint32
	EncodePicFlags    uint32
	FrameIdx          uint32
	InputTimeStamp    uint64
	InputDuration     uint64
	InputBuffer       uintptr
	OutputBitstream   uintptr
	CompletionEvent   uintptr
	BufferFmt         uint32
	PictureStruct     uint32
	PictureType       uint32
	CodecPicParams    [194]uint64 // union NV_ENC_CODEC_PIC_PARAMS (SDK 12.1): 1552 bytes, 8-byte aligned at offset 80
	MeHintCounts      [8]uint32   // 2 * 16 bytes = 32 bytes
	MeExternalHints   uintptr
	Reserved1         [6]uint32
	Reserved2         [2]uintptr
	QpDeltaMap        uintptr
	QpDeltaMapSize    uint32
	ReservedBitFields uint32
	MeHintRefPicDist  [2]uint16
	AlphaBuffer       uintptr
	MeExternalSbHints uintptr
	MeSbHintsCount    uint32
	StateBufferIdx    uint32
	OutputReconBuffer uintptr
	Reserved3         [284]uint32
	Reserved4         [57]uintptr
}

type nvEncLockBitstream struct {
	Version               uint32
	BitFields             uint32 // doNotWait:1, ltrFrame:1, getRCStats:1, reservedBitFields:29
	OutputBitstream       uintptr
	SliceOffsets          uintptr
	FrameIdx              uint32
	HwEncodeStatus        uint32
	NumSlices             uint32
	BitstreamSizeInBytes  uint32
	OutputTimeStamp       uint64
	OutputDuration        uint64
	BitstreamBufferPtr    unsafe.Pointer
	PictureType           uint32
	PictureStruct         uint32
	FrameAvgQP            uint32
	FrameSatd             uint32
	LTRFrameIdx           uint32
	LTRFrameBitmap        uint32
	TemporalId            uint32
	IntraMBCount          uint32
	InterMBCount          uint32
	AverageMVX            int32
	AverageMVY            int32
	AlphaLayerSizeInBytes uint32
	OutputStatsPtrSize    uint32
	OutputStatsPtr        uintptr
	FrameIdxDisplay       uint32
	Reserved1             [220]uint32
	Reserved2             [63]uintptr
	ReservedInternal      [8]uint32
}
