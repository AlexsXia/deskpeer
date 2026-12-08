//go:build windows

package media

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type mftD3D11Encoder struct {
	mu           sync.Mutex
	cfg          EncoderConfig
	device       *comObject
	devCtx       *comObject
	devMgr       *comObject
	resetToken   uint32
	mft          *comObject
	asyncDrv     mfAsyncDriver
	codecAPI     *comObject
	uploadTex    *comObject
	uploadW      int
	uploadH      int
	uploadFmt    uint32
	uploadBuf    []byte
	outAllocated bool
	outBufSize   uint32
	forceIDR     atomic.Bool
	closed       bool
}

func newMFTD3D11Encoder(cfg EncoderConfig) (VideoEncoder, error) {
	subtype, ok := mfCodecSubtype(cfg.Codec)
	if !ok {
		return nil, ErrNativeUnavailable
	}
	inSub := mfVideoFormatNV12
	if cfg.Chroma444 {
		inSub = mfVideoFormatAYUV
	}
	inInfo := mftRegisterTypeInfo{MajorType: mfMediaTypeVideo, Subtype: inSub}
	outInfo := mftRegisterTypeInfo{MajorType: mfMediaTypeVideo, Subtype: subtype}
	mft, err := activateFirstHardwareMFT(mftCatVideoEncoder, &inInfo, &outInfo)
	if err != nil {
		return nil, err
	}

	asyncDrv, err := initAsyncMFT(mft)
	if err != nil {
		comRelease(mft)
		return nil, err
	}

	device, devCtx, err := acquireOrCreateD3D11Device(cfg.DeviceHandle)
	if err != nil {
		asyncDrv.Close()
		comRelease(mft)
		return nil, err
	}

	var resetToken uint32
	var devMgr *comObject
	hr, _, _ := procMFCreateDXGIDevMgr.Call(uintptr(unsafe.Pointer(&resetToken)), uintptr(unsafe.Pointer(&devMgr)))
	if !hresultOK(hr) || devMgr == nil {
		asyncDrv.Close()
		comRelease(mft)
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("%w: MFCreateDXGIDeviceManager failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	// IMFDXGIDeviceManager::ResetDevice is slot 7.
	hr, _, _ = syscall.SyscallN(devMgr.vtbl[7], uintptr(unsafe.Pointer(devMgr)), uintptr(unsafe.Pointer(device)), uintptr(resetToken))
	if !hresultOK(hr) {
		comRelease(devMgr)
		asyncDrv.Close()
		comRelease(mft)
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("%w: IMFDXGIDeviceManager.ResetDevice failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	// IMFTransform::ProcessMessage(MFT_MESSAGE_SET_D3D_MANAGER)
	hr, _, _ = syscall.SyscallN(mft.vtbl[23], uintptr(unsafe.Pointer(mft)), mftMsgSetD3DManager, uintptr(unsafe.Pointer(devMgr)))
	if !hresultOK(hr) {
		comRelease(devMgr)
		asyncDrv.Close()
		comRelease(mft)
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("%w: MFT SET_D3D_MANAGER failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}

	enc := &mftD3D11Encoder{
		cfg:        cfg,
		device:     device,
		devCtx:     devCtx,
		devMgr:     devMgr,
		resetToken: resetToken,
		mft:        mft,
		asyncDrv:   asyncDrv,
	}
	if api, qhr := comQueryInterface(mft, &iidICodecAPI); hresultOK(qhr) && api != nil {
		enc.codecAPI = api
	}
	if err := enc.configureTypesAndParams(inSub, subtype); err != nil {
		enc.Close()
		return nil, err
	}
	return enc, nil
}

func (e *mftD3D11Encoder) configureTypesAndParams(inSub, outSub windows.GUID) error {
	var outType *comObject
	hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&outType)))
	if !hresultOK(hr) || outType == nil {
		return fmt.Errorf("%w: MFCreateMediaType(out) failed", ErrNativeUnavailable)
	}
	defer comRelease(outType)

	_ = mfSetAttributeGUID(outType, &mfMTMajorType, &mfMediaTypeVideo)
	_ = mfSetAttributeGUID(outType, &mfMTSubtype, &outSub)
	_ = mfSetAttributeUINT32(outType, &mfMTAvgBitrate, uint32(e.cfg.BitrateBps))
	_ = mfSetAttributeUINT64(outType, &mfMTFrameSize, uint32(e.cfg.Width), uint32(e.cfg.Height))
	_ = mfSetAttributeUINT64(outType, &mfMTFrameRate, uint32(e.cfg.FPS), 1)
	_ = mfSetAttributeUINT32(outType, &mfMTInterlaceMode, 2) // MFVideoInterlace_Progressive

	// IMFTransform::SetOutputType is slot 16.
	hr, _, _ = syscall.SyscallN(e.mft.vtbl[16], uintptr(unsafe.Pointer(e.mft)), 0, uintptr(unsafe.Pointer(outType)), 0)
	if !hresultOK(hr) {
		return fmt.Errorf("%w: MFT SetOutputType failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}

	var inType *comObject
	hr, _, _ = procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&inType)))
	if !hresultOK(hr) || inType == nil {
		return fmt.Errorf("%w: MFCreateMediaType(in) failed", ErrNativeUnavailable)
	}
	defer comRelease(inType)

	_ = mfSetAttributeGUID(inType, &mfMTMajorType, &mfMediaTypeVideo)
	_ = mfSetAttributeGUID(inType, &mfMTSubtype, &inSub)
	_ = mfSetAttributeUINT64(inType, &mfMTFrameSize, uint32(e.cfg.Width), uint32(e.cfg.Height))
	_ = mfSetAttributeUINT64(inType, &mfMTFrameRate, uint32(e.cfg.FPS), 1)
	_ = mfSetAttributeUINT32(inType, &mfMTInterlaceMode, 2)

	// IMFTransform::SetInputType is slot 15.
	hr, _, _ = syscall.SyscallN(e.mft.vtbl[15], uintptr(unsafe.Pointer(e.mft)), 0, uintptr(unsafe.Pointer(inType)), 0)
	if !hresultOK(hr) {
		return fmt.Errorf("%w: MFT SetInputType failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}

	if e.codecAPI != nil {
		_ = codecAPISetUI4(e.codecAPI, &codecAPIRateControlMode, 0)
		_ = codecAPISetUI4(e.codecAPI, &codecAPIMeanBitRate, uint32(e.cfg.BitrateBps))
		_ = codecAPISetUI4(e.codecAPI, &codecAPIMaxBitRate, uint32(e.cfg.MaxBitrateBps))
		if e.cfg.LowLatency {
			_ = codecAPISetBool(e.codecAPI, &codecAPILowLatencyMode, true)
		}
		if e.cfg.IntraRefreshFrames > 0 {
			_ = codecAPISetUI4(e.codecAPI, &codecAPIGOPSize, uint32(e.cfg.IntraRefreshFrames))
		}
	}

	var outInfo mftOutputStreamInfo
	// IMFTransform::GetOutputStreamInfo is slot 7.
	hr, _, _ = syscall.SyscallN(e.mft.vtbl[7], uintptr(unsafe.Pointer(e.mft)), 0, uintptr(unsafe.Pointer(&outInfo)))
	if hresultOK(hr) {
		e.outAllocated = (outInfo.Flags & 0x100) != 0 // MFT_OUTPUT_STREAM_PROVIDES_SAMPLES
		e.outBufSize = outInfo.Size
		if e.outBufSize == 0 {
			e.outBufSize = 1 << 20
		}
	} else {
		e.outBufSize = 1 << 20
	}

	_, _, _ = syscall.SyscallN(e.mft.vtbl[23], uintptr(unsafe.Pointer(e.mft)), mftMsgNotifyBeginStream, 0)
	_, _, _ = syscall.SyscallN(e.mft.vtbl[23], uintptr(unsafe.Pointer(e.mft)), mftMsgNotifyStartOfStrm, 0)
	return nil
}

func (e *mftD3D11Encoder) Backend() string { return "mft-d3d11" }

func (e *mftD3D11Encoder) SetBitrate(bps int64) error {
	if bps <= 0 {
		return fmt.Errorf("invalid bitrate %d", bps)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.mft == nil {
		return errEncoderClosed
	}
	if e.codecAPI == nil {
		return fmt.Errorf("MFT does not expose ICodecAPI")
	}
	if err := codecAPISetUI4(e.codecAPI, &codecAPIMeanBitRate, uint32(bps)); err != nil {
		return err
	}
	_ = codecAPISetUI4(e.codecAPI, &codecAPIMaxBitRate, uint32(bps*3/2))
	e.cfg.BitrateBps = bps
	e.cfg.MaxBitrateBps = bps * 3 / 2
	return nil
}

func (e *mftD3D11Encoder) ForceIDR() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.mft == nil {
		return errEncoderClosed
	}
	if e.codecAPI != nil {
		_ = codecAPISetUI4(e.codecAPI, &codecAPIForceKeyFrame, 1)
	}
	e.forceIDR.Store(true)
	return nil
}

func (e *mftD3D11Encoder) SetIntraRefresh(periodFrames int) error {
	if periodFrames < 0 {
		return fmt.Errorf("invalid intra-refresh period %d", periodFrames)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.mft == nil {
		return errEncoderClosed
	}
	if e.codecAPI == nil {
		return fmt.Errorf("MFT does not expose ICodecAPI")
	}
	gop := uint32(periodFrames)
	if gop == 0 {
		gop = uint32(max(e.cfg.FPS, 60) * 10)
	}
	return codecAPISetUI4(e.codecAPI, &codecAPIGOPSize, gop)
}

func (e *mftD3D11Encoder) Encode(ctx context.Context, frame FrameSurface) (EncodedPacket, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return EncodedPacket{}, err
		}
	}
	if frame == nil {
		return EncodedPacket{}, fmt.Errorf("nil frame surface")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.mft == nil {
		return EncodedPacket{}, errEncoderClosed
	}

	if e.forceIDR.Swap(false) && e.codecAPI != nil {
		_ = codecAPISetUI4(e.codecAPI, &codecAPIForceKeyFrame, 1)
	}

	texPtr := frame.NativeHandle()
	if texPtr == 0 {
		uploaded, err := e.uploadCPUFrameLocked(frame)
		if err != nil {
			return EncodedPacket{}, err
		}
		texPtr = uintptr(unsafe.Pointer(uploaded))
	}

	var buf *comObject
	hr, _, _ := procMFCreateDXGISurfBuffer.Call(uintptr(unsafe.Pointer(&iidID3D11Texture2D)), texPtr, 0, 0, uintptr(unsafe.Pointer(&buf)))
	if !hresultOK(hr) || buf == nil {
		return EncodedPacket{}, fmt.Errorf("MFCreateDXGISurfaceBuffer failed: 0x%08x", uint32(hr))
	}
	defer comRelease(buf)

	var sample *comObject
	hr, _, _ = procMFCreateSample.Call(uintptr(unsafe.Pointer(&sample)))
	if !hresultOK(hr) || sample == nil {
		return EncodedPacket{}, fmt.Errorf("MFCreateSample failed: 0x%08x", uint32(hr))
	}
	defer comRelease(sample)

	// IMFSample::AddBuffer (42), SetSampleTime (36), SetSampleDuration (38)
	_, _, _ = syscall.SyscallN(sample.vtbl[42], uintptr(unsafe.Pointer(sample)), uintptr(unsafe.Pointer(buf)))
	pts100ns := frame.Timestamp().Nanoseconds() / 100
	dur100ns := int64(10_000_000 / max(e.cfg.FPS, 1))
	_, _, _ = syscall.SyscallN(sample.vtbl[36], uintptr(unsafe.Pointer(sample)), uintptr(pts100ns))
	_, _, _ = syscall.SyscallN(sample.vtbl[38], uintptr(unsafe.Pointer(sample)), uintptr(dur100ns))

	start := time.Now()
	var preDrained []byte
	var preKey bool
	if err := e.asyncDrv.waitNeedInput(ctx, 100*time.Millisecond, func() error {
		b, k, derr := e.drainOutputLocked()
		if derr != nil {
			return derr
		}
		if len(b) > 0 {
			preDrained = b
			preKey = k
		}
		return nil
	}, nil); err != nil {
		return EncodedPacket{}, err
	}

	// IMFTransform::ProcessInput is slot 24.
	hr, _, _ = syscall.SyscallN(e.mft.vtbl[24], uintptr(unsafe.Pointer(e.mft)), 0, uintptr(unsafe.Pointer(sample)), 0)
	if !hresultOK(hr) {
		return EncodedPacket{}, fmt.Errorf("MFT ProcessInput failed: 0x%08x", uint32(hr))
	}

	haveOut, err := e.asyncDrv.waitHaveOutput(ctx, 50*time.Millisecond, nil)
	if err != nil {
		return EncodedPacket{}, err
	}
	var data []byte
	var isKey bool
	if haveOut {
		data, isKey, err = e.drainOutputLocked()
		if err != nil {
			return EncodedPacket{}, err
		}
	}
	if len(data) == 0 && len(preDrained) > 0 {
		data, isKey = preDrained, preKey
	}
	return EncodedPacket{
		Data:           data,
		PTS:            frame.Timestamp(),
		IsKeyframe:     isKey,
		EncodeDuration: time.Since(start),
		Release:        func() {},
	}, nil
}

func (e *mftD3D11Encoder) drainOutputLocked() ([]byte, bool, error) {
	var outSample *comObject
	if !e.outAllocated {
		hr, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&outSample)))
		if !hresultOK(hr) || outSample == nil {
			return nil, false, fmt.Errorf("MFCreateSample(out) failed")
		}
		var outBuf *comObject
		hr, _, _ = procMFCreateMemoryBuffer.Call(uintptr(max(e.outBufSize, 1<<20)), uintptr(unsafe.Pointer(&outBuf)))
		if !hresultOK(hr) || outBuf == nil {
			comRelease(outSample)
			return nil, false, fmt.Errorf("MFCreateMemoryBuffer failed")
		}
		_, _, _ = syscall.SyscallN(outSample.vtbl[42], uintptr(unsafe.Pointer(outSample)), uintptr(unsafe.Pointer(outBuf)))
		comRelease(outBuf)
	}
	outData := mftOutputDataBuffer{Sample: outSample}
	var status uint32
	// IMFTransform::ProcessOutput is slot 25.
	hr, _, _ := syscall.SyscallN(e.mft.vtbl[25], uintptr(unsafe.Pointer(e.mft)), 0, 1, uintptr(unsafe.Pointer(&outData)), uintptr(unsafe.Pointer(&status)))
	comRelease(outData.Events)
	if uint32(hr) == mfErrTransformNeedMore {
		comRelease(outSample)
		return nil, false, nil
	}
	if !hresultOK(hr) {
		comRelease(outSample)
		return nil, false, fmt.Errorf("MFT ProcessOutput failed: 0x%08x", uint32(hr))
	}
	usedSample := outData.Sample
	if usedSample == nil {
		return nil, false, nil
	}
	defer comRelease(usedSample)

	var cleanPoint uint32
	// IMFAttributes::GetUINT32 is slot 7.
	keyClean := windows.GUID{Data1: 0x9cdf01d8, Data2: 0xa0f0, Data3: 0x43ba, Data4: [8]byte{0xb0, 0x77, 0xea, 0xa0, 0x6c, 0xbd, 0x72, 0x8a}}
	_, _, _ = syscall.SyscallN(usedSample.vtbl[7], uintptr(unsafe.Pointer(usedSample)), uintptr(unsafe.Pointer(&keyClean)), uintptr(unsafe.Pointer(&cleanPoint)))

	var contig *comObject
	// IMFSample::ConvertToContiguousBuffer is slot 41.
	hr, _, _ = syscall.SyscallN(usedSample.vtbl[41], uintptr(unsafe.Pointer(usedSample)), uintptr(unsafe.Pointer(&contig)))
	if !hresultOK(hr) || contig == nil {
		return nil, false, fmt.Errorf("ConvertToContiguousBuffer failed: 0x%08x", uint32(hr))
	}
	defer comRelease(contig)

	var ptr unsafe.Pointer
	var maxLen, curLen uint32
	// IMFMediaBuffer::Lock is slot 3, Unlock is slot 4.
	hr, _, _ = syscall.SyscallN(contig.vtbl[3], uintptr(unsafe.Pointer(contig)), uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&curLen)))
	if !hresultOK(hr) {
		return nil, false, nil
	}
	defer syscall.SyscallN(contig.vtbl[4], uintptr(unsafe.Pointer(contig)))
	if ptr == nil || curLen == 0 {
		return nil, false, nil
	}
	outBytes := make([]byte, curLen)
	copy(outBytes, unsafe.Slice((*byte)(ptr), curLen))
	return outBytes, cleanPoint != 0, nil
}

func (e *mftD3D11Encoder) uploadCPUFrameLocked(frame FrameSurface) (*comObject, error) {
	return uploadCPUToD3D11Texture(
		e.device, e.devCtx, frame,
		&e.uploadTex, &e.uploadW, &e.uploadH, &e.uploadFmt, &e.uploadBuf,
	)
}

func (e *mftD3D11Encoder) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	e.asyncDrv.Close()
	comRelease(e.uploadTex)
	e.uploadTex = nil
	comRelease(e.codecAPI)
	e.codecAPI = nil
	comRelease(e.mft)
	e.mft = nil
	comRelease(e.devMgr)
	e.devMgr = nil
	comRelease(e.devCtx)
	e.devCtx = nil
	comRelease(e.device)
	e.device = nil
	return nil
}
