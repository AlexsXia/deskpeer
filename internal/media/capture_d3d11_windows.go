//go:build windows

package media

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// D3D11CaptureStream duplicates a Windows desktop output via DXGI and converts
// BGRA frames into GPU-resident NV12 or AYUV ID3D11Texture2D surfaces via
// ID3D11VideoContext::VideoProcessorBlt without CPU pixel readback.
type D3D11CaptureStream struct {
	Width   int
	Height  int
	Format  PixelFormat
	Desktop string

	mu         sync.Mutex
	device     *comObject
	devCtx     *comObject
	dupl       *comObject
	videoDev   *comObject
	videoCtx   *comObject
	vpEnum     *comObject
	vp         *comObject
	bgraTex    *comObject
	bgraInView *comObject
	cursorTex  *comObject
	cursorView *comObject

	hideCursor bool
	chroma444  bool
	hasFrame   bool
	metaBuf    []byte
	pointerBuf []byte
	cursorBGRA []byte
	ptrInfo    dxgiOutDuplPointerShapeInfo
	ptrX, ptrY int
	ptrW, ptrH int
	ptrVisible bool
	hasPointer bool

	reqCh        chan *d3d11ReadReq
	closeCh      chan struct{}
	workerDone   chan struct{}
	closed       atomic.Bool
	deviceHandle atomic.Uintptr
}

type d3d11ReadReq struct {
	timeoutMs uint32
	surface   FrameSurface
	err       error
	done      chan struct{}
}

type d3d11FrameSurface struct {
	mu     sync.Mutex
	tex    *comObject
	width  int
	height int
	format PixelFormat
	pts    time.Duration
	rects  []DirtyRect
}

func (s *d3d11FrameSurface) Size() (int, int)         { return s.width, s.height }
func (s *d3d11FrameSurface) Format() PixelFormat      { return s.format }
func (s *d3d11FrameSurface) Timestamp() time.Duration { return s.pts }
func (s *d3d11FrameSurface) DirtyRects() []DirtyRect  { return s.rects }
func (s *d3d11FrameSurface) NativeHandle() uintptr {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tex == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(s.tex))
}
func (s *d3d11FrameSurface) CPUPlanes() ([][]byte, []int, bool) { return nil, nil, false }
func (s *d3d11FrameSurface) Release() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	comRelease(s.tex)
	s.tex = nil
}

// StartD3D11CaptureStream initializes zero-copy DXGI + VideoProcessorBlt
// capture for displayIndex on a LockOSThread worker attached to the active
// input desktop (supporting LocalSystem Default/Winlogon/UAC switching per L-037).
func StartD3D11CaptureStream(displayIndex int, hideCursor, chroma444 bool) (*D3D11CaptureStream, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, fmt.Errorf("%w: d3d11.dll unavailable: %v", ErrNativeUnavailable, err)
	}
	outFmt := PixelFormatNV12
	if chroma444 {
		outFmt = PixelFormatAYUV
	}
	s := &D3D11CaptureStream{
		Format:     outFmt,
		hideCursor: hideCursor,
		chroma444:  chroma444,
		reqCh:      make(chan *d3d11ReadReq),
		closeCh:    make(chan struct{}),
		workerDone: make(chan struct{}),
	}
	initDone := make(chan error, 1)
	go s.runWorker(displayIndex, initDone)
	if err := <-initDone; err != nil {
		<-s.workerDone
		return nil, err
	}
	return s, nil
}

// DeviceHandle returns the underlying *ID3D11Device pointer so encoders can
// share the same D3D11 device for zero-copy texture registration.
func (s *D3D11CaptureStream) DeviceHandle() uintptr {
	if s == nil {
		return 0
	}
	return s.deviceHandle.Load()
}

func (s *D3D11CaptureStream) ReadSurface(ctx context.Context, timeoutMs uint32) (FrameSurface, error) {
	if s == nil || s.closed.Load() {
		return nil, errors.New("D3D11 capture stream closed")
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return nil, errors.New("D3D11 capture stream closed")
	}
	req := &d3d11ReadReq{timeoutMs: timeoutMs, done: make(chan struct{})}
	select {
	case s.reqCh <- req:
	case <-s.closeCh:
		return nil, errors.New("D3D11 capture stream closed")
	}
	// Once handed to the worker, always wait for completion so any produced COM
	// surface is either returned to the caller or cleanly released on close.
	<-req.done
	if s.closed.Load() {
		if req.surface != nil {
			req.surface.Release()
		}
		return nil, errors.New("D3D11 capture stream closed")
	}
	return req.surface, req.err
}

func (s *D3D11CaptureStream) Close() error {
	if s == nil || !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	close(s.closeCh)
	<-s.workerDone
	return nil
}

func attachCaptureInputDesktop() (uintptr, string, error) {
	hDesk, _, callErr := procOpenInputDesktop.Call(0, 0, uintptr(windows.MAXIMUM_ALLOWED))
	if hDesk == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno == windows.ERROR_ACCESS_DENIED {
			return 0, "", fmt.Errorf("%w: OpenInputDesktop access denied", ErrScreenLocked)
		}
		return 0, "", nil
	}
	var buf [128]uint16
	var needed uint32
	name := ""
	if ok, _, _ := procGetUserObjInfoW.Call(hDesk, dxgiUOIDesktopName, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&needed))); ok != 0 {
		name = windows.UTF16ToString(buf[:])
	}
	if ok, _, setErr := procSetThreadDesktop.Call(hDesk); ok == 0 {
		_, _, _ = procCloseDesktop.Call(hDesk)
		if errno, ok := setErr.(syscall.Errno); ok && errno == windows.ERROR_ACCESS_DENIED {
			return 0, "", fmt.Errorf("%w: SetThreadDesktop access denied", ErrScreenLocked)
		}
		if strings.EqualFold(name, "Winlogon") {
			return 0, "", fmt.Errorf("%w: SetThreadDesktop(Winlogon): %v", ErrScreenLocked, setErr)
		}
		return 0, "", nil
	}
	return hDesk, name, nil
}

func (s *D3D11CaptureStream) runWorker(displayIndex int, initDone chan<- error) {
	runtime.LockOSThread()
	desktopAttached := false
	defer func() {
		if !desktopAttached {
			runtime.UnlockOSThread()
		}
		close(s.workerDone)
	}()

	origDesk, _, _ := procGetThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	hDesk, deskName, attachErr := attachCaptureInputDesktop()
	if attachErr != nil {
		initDone <- attachErr
		return
	}
	if hDesk != 0 {
		desktopAttached = true
		defer func() {
			if origDesk != 0 && origDesk != hDesk {
				_, _, _ = procSetThreadDesktop.Call(origDesk)
			}
			_, _, _ = procCloseDesktop.Call(hDesk)
		}()
		s.Desktop = deskName
	}

	if err := s.initCOMOnWorker(displayIndex); err != nil {
		s.releaseCOMOnWorker()
		initDone <- err
		return
	}
	defer s.releaseCOMOnWorker()
	initDone <- nil

	for {
		if s.closed.Load() {
			return
		}
		select {
		case <-s.closeCh:
			return
		case req := <-s.reqCh:
			if s.closed.Load() {
				req.err = errors.New("D3D11 capture stream closed")
				close(req.done)
				return
			}
			req.surface, req.err = s.captureFrameOnWorker(req.timeoutMs)
			close(req.done)
		}
	}
}

func (s *D3D11CaptureStream) initCOMOnWorker(displayIndex int) error {
	if err := procCreateDXGIFactory1.Find(); err != nil {
		return fmt.Errorf("%w: dxgi.dll unavailable: %v", ErrNativeUnavailable, err)
	}
	var factory *comObject
	hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidIDXGIFactory1)), uintptr(unsafe.Pointer(&factory)))
	if !hresultOK(hr) || factory == nil {
		return fmt.Errorf("%w: CreateDXGIFactory1 failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	defer comRelease(factory)

	var selAdapter, selOutput *comObject
	var selDesc dxgiOutputDesc
	count := 0
	for aIdx := uint32(0); aIdx < 8 && selOutput == nil; aIdx++ {
		var adapter *comObject
		hr, _, _ = syscall.SyscallN(factory.vtbl[7], uintptr(unsafe.Pointer(factory)), uintptr(aIdx), uintptr(unsafe.Pointer(&adapter)))
		if !hresultOK(hr) || adapter == nil {
			break
		}
		for oIdx := uint32(0); oIdx < 16; oIdx++ {
			var out *comObject
			hr, _, _ = syscall.SyscallN(adapter.vtbl[7], uintptr(unsafe.Pointer(adapter)), uintptr(oIdx), uintptr(unsafe.Pointer(&out)))
			if !hresultOK(hr) || out == nil {
				break
			}
			var desc dxgiOutputDesc
			hr, _, _ = syscall.SyscallN(out.vtbl[7], uintptr(unsafe.Pointer(out)), uintptr(unsafe.Pointer(&desc)))
			if !hresultOK(hr) || desc.AttachedToDesktop == 0 {
				comRelease(out)
				continue
			}
			if count == displayIndex || (displayIndex <= 0 && count == 0) {
				selAdapter = adapter
				selOutput = out
				selDesc = desc
				break
			}
			comRelease(out)
			count++
		}
		if selOutput == nil {
			comRelease(adapter)
		}
	}
	if selOutput == nil || selAdapter == nil {
		return fmt.Errorf("%w: no attached DXGI output %d", ErrNativeUnavailable, displayIndex)
	}
	defer comRelease(selAdapter)
	defer comRelease(selOutput)

	device, devCtx, err := createD3D11Device(selAdapter)
	if err != nil {
		return err
	}
	s.device = device
	s.devCtx = devCtx
	s.deviceHandle.Store(uintptr(unsafe.Pointer(device)))

	output1, hr := comQueryInterface(selOutput, &iidIDXGIOutput1)
	if !hresultOK(hr) || output1 == nil {
		return fmt.Errorf("%w: QueryInterface(IDXGIOutput1) failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	defer comRelease(output1)

	var dupl *comObject
	hr, _, _ = syscall.SyscallN(output1.vtbl[22], uintptr(unsafe.Pointer(output1)), uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(&dupl)))
	if !hresultOK(hr) || dupl == nil {
		if uint32(hr) == winErrAccessDenied || uint32(hr) == dxgiErrAccessLost {
			return fmt.Errorf("%w: DuplicateOutput failed: 0x%08x", ErrScreenLocked, uint32(hr))
		}
		return fmt.Errorf("%w: DuplicateOutput failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	s.dupl = dupl
	s.Width = int(selDesc.DesktopCoordinates.Right - selDesc.DesktopCoordinates.Left)
	s.Height = int(selDesc.DesktopCoordinates.Bottom - selDesc.DesktopCoordinates.Top)
	return s.initVideoProcessorOnWorker()
}

func (s *D3D11CaptureStream) initVideoProcessorOnWorker() error {
	vDev, hr := comQueryInterface(s.device, &iidID3D11VideoDevice)
	if !hresultOK(hr) || vDev == nil {
		return fmt.Errorf("%w: QueryInterface(ID3D11VideoDevice) failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	s.videoDev = vDev

	vCtx, hr := comQueryInterface(s.devCtx, &iidID3D11VideoCtx)
	if !hresultOK(hr) || vCtx == nil {
		return fmt.Errorf("%w: QueryInterface(ID3D11VideoContext) failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	s.videoCtx = vCtx

	content := d3d11VideoProcessorContentDesc{
		InputFrameRate:  d3d11Rational{Numerator: 60, Denominator: 1},
		InputWidth:      uint32(s.Width),
		InputHeight:     uint32(s.Height),
		OutputFrameRate: d3d11Rational{Numerator: 60, Denominator: 1},
		OutputWidth:     uint32(s.Width),
		OutputHeight:    uint32(s.Height),
		Usage:           1, // D3D11_VIDEO_USAGE_OPTIMAL_SPEED
	}
	// ID3D11VideoDevice::CreateVideoProcessorEnumerator is slot 10.
	hr, _, _ = syscall.SyscallN(vDev.vtbl[10], uintptr(unsafe.Pointer(vDev)), uintptr(unsafe.Pointer(&content)), uintptr(unsafe.Pointer(&s.vpEnum)))
	if !hresultOK(hr) || s.vpEnum == nil {
		return fmt.Errorf("%w: CreateVideoProcessorEnumerator failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	// ID3D11VideoDevice::CreateVideoProcessor is slot 4.
	hr, _, _ = syscall.SyscallN(vDev.vtbl[4], uintptr(unsafe.Pointer(vDev)), uintptr(unsafe.Pointer(s.vpEnum)), 0, uintptr(unsafe.Pointer(&s.vp)))
	if !hresultOK(hr) || s.vp == nil {
		return fmt.Errorf("%w: CreateVideoProcessor failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}

	bgraDesc := d3d11Texture2DDesc{
		Width:      uint32(s.Width),
		Height:     uint32(s.Height),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFormatBGRA8UNorm,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindShaderRes | d3d11BindRenderTarget,
	}
	bgraTex, err := createD3D11Texture2D(s.device, &bgraDesc)
	if err != nil {
		return err
	}
	s.bgraTex = bgraTex

	inDesc := d3d11VideoProcessorInputViewDesc{ViewDimension: 1}
	// ID3D11VideoDevice::CreateVideoProcessorInputView is slot 8.
	hr, _, _ = syscall.SyscallN(vDev.vtbl[8], uintptr(unsafe.Pointer(vDev)), uintptr(unsafe.Pointer(bgraTex)), uintptr(unsafe.Pointer(s.vpEnum)), uintptr(unsafe.Pointer(&inDesc)), uintptr(unsafe.Pointer(&s.bgraInView)))
	if !hresultOK(hr) || s.bgraInView == nil {
		return fmt.Errorf("%w: CreateVideoProcessorInputView failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	return nil
}

func (s *D3D11CaptureStream) captureFrameOnWorker(timeoutMs uint32) (FrameSurface, error) {
	var frameInfo dxgiOutDuplFrameInfo
	var desktopRes *comObject
	hr, _, _ := syscall.SyscallN(
		s.dupl.vtbl[8],
		uintptr(unsafe.Pointer(s.dupl)),
		uintptr(timeoutMs),
		uintptr(unsafe.Pointer(&frameInfo)),
		uintptr(unsafe.Pointer(&desktopRes)),
	)
	if uint32(hr) == dxgiErrWaitTimeout {
		return nil, nil
	}
	if !hresultOK(hr) {
		code := uint32(hr)
		if code == dxgiErrAccessLost || code == dxgiErrSessionDisconnected || code == dxgiErrNotAvailable || code == winErrAccessDenied {
			return nil, fmt.Errorf("%w: AcquireNextFrame: 0x%08x", ErrScreenLocked, code)
		}
		return nil, fmt.Errorf("AcquireNextFrame failed: 0x%08x", code)
	}

	var rects []DirtyRect
	if frameInfo.TotalMetadataBufferSize > 0 {
		rects = extractDXGIDirtyAndMoveRects(s.dupl, &s.metaBuf, frameInfo.TotalMetadataBufferSize, s.Width, s.Height)
	}
	if !s.hideCursor && frameInfo.LastMouseUpdateTime != 0 {
		s.ptrVisible = frameInfo.PointerPosition.Visible != 0
		s.ptrX = int(frameInfo.PointerPosition.Position.X)
		s.ptrY = int(frameInfo.PointerPosition.Position.Y)
		if frameInfo.PointerShapeBufferSize > 0 {
			s.updatePointerTextureOnWorker(frameInfo.PointerShapeBufferSize)
		}
	}

	copied := false
	var copyErr error
	if desktopRes != nil {
		if srcTex, qhr := comQueryInterface(desktopRes, &iidID3D11Texture2D); hresultOK(qhr) && srcTex != nil {
			var srcDesc d3d11Texture2DDesc
			// ID3D11Texture2D::GetDesc is slot 10.
			_, _, _ = syscall.SyscallN(srcTex.vtbl[10], uintptr(unsafe.Pointer(srcTex)), uintptr(unsafe.Pointer(&srcDesc)))
			switch {
			case srcDesc.Width == 0 || srcDesc.Height == 0:
				copyErr = errors.New("DXGI frame texture has zero size")
			case srcDesc.Format != dxgiFormatBGRA8UNorm && srcDesc.Format != dxgiFormatBGRA8UNormSRGB:
				copyErr = fmt.Errorf("%w: unsupported DXGI desktop pixel format %d", ErrNativeUnavailable, srcDesc.Format)
			case int(srcDesc.Width) != s.Width || int(srcDesc.Height) != s.Height:
				copyErr = fmt.Errorf("DXGI output dimensions changed (%dx%d -> %dx%d)", s.Width, s.Height, srcDesc.Width, srcDesc.Height)
			default:
				// ID3D11DeviceContext::CopyResource is slot 47.
				_, _, _ = syscall.SyscallN(s.devCtx.vtbl[47], uintptr(unsafe.Pointer(s.devCtx)), uintptr(unsafe.Pointer(s.bgraTex)), uintptr(unsafe.Pointer(srcTex)))
				copied = true
				s.hasFrame = true
			}
			comRelease(srcTex)
		}
		comRelease(desktopRes)
	}
	// ReleaseFrame IMMEDIATELY before GPU color-space VideoProcessorBlt!
	_, _, _ = syscall.SyscallN(s.dupl.vtbl[14], uintptr(unsafe.Pointer(s.dupl)))

	if copyErr != nil {
		return nil, copyErr
	}
	if !s.hasFrame || (!copied && !s.ptrVisible) {
		return nil, nil
	}
	return s.convertBGRAtoOutputOnWorker(rects)
}

func (s *D3D11CaptureStream) updatePointerTextureOnWorker(needed uint32) {
	if needed == 0 || needed > 4<<20 {
		return
	}
	if uint32(len(s.pointerBuf)) < needed {
		s.pointerBuf = make([]byte, needed)
	}
	var reqSize uint32
	hr, _, _ := syscall.SyscallN(
		s.dupl.vtbl[11],
		uintptr(unsafe.Pointer(s.dupl)),
		uintptr(len(s.pointerBuf)),
		uintptr(unsafe.Pointer(&s.pointerBuf[0])),
		uintptr(unsafe.Pointer(&reqSize)),
		uintptr(unsafe.Pointer(&s.ptrInfo)),
	)
	if !hresultOK(hr) {
		return
	}
	needPixels := int(s.ptrInfo.Width) * int(s.ptrInfo.Height) * 4
	if needPixels <= 0 {
		return
	}
	if len(s.cursorBGRA) < needPixels {
		s.cursorBGRA = make([]byte, needPixels)
	}
	cw, ch, ok := convertPointerShapeToBGRA(s.ptrInfo, s.pointerBuf, s.cursorBGRA)
	if !ok {
		return
	}
	comRelease(s.cursorView)
	s.cursorView = nil
	comRelease(s.cursorTex)
	s.cursorTex = nil

	desc := d3d11Texture2DDesc{
		Width:      uint32(cw),
		Height:     uint32(ch),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFormatBGRA8UNorm,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindShaderRes | d3d11BindRenderTarget,
	}
	tex, err := createD3D11Texture2D(s.device, &desc)
	if err != nil {
		return
	}
	// ID3D11DeviceContext::UpdateSubresource is slot 48.
	_, _, _ = syscall.SyscallN(s.devCtx.vtbl[48], uintptr(unsafe.Pointer(s.devCtx)), uintptr(unsafe.Pointer(tex)), 0, 0, uintptr(unsafe.Pointer(&s.cursorBGRA[0])), uintptr(cw*4), 0)
	inDesc := d3d11VideoProcessorInputViewDesc{ViewDimension: 1}
	var view *comObject
	hr, _, _ = syscall.SyscallN(s.videoDev.vtbl[8], uintptr(unsafe.Pointer(s.videoDev)), uintptr(unsafe.Pointer(tex)), uintptr(unsafe.Pointer(s.vpEnum)), uintptr(unsafe.Pointer(&inDesc)), uintptr(unsafe.Pointer(&view)))
	if !hresultOK(hr) || view == nil {
		comRelease(tex)
		return
	}
	s.cursorTex = tex
	s.cursorView = view
	s.ptrW = cw
	s.ptrH = ch
	s.hasPointer = true
}

func (s *D3D11CaptureStream) convertBGRAtoOutputOnWorker(rects []DirtyRect) (FrameSurface, error) {
	dxgiFmt, _ := dxgiFormatForPixelFormat(s.Format)
	outDesc := d3d11Texture2DDesc{
		Width:      uint32(s.Width),
		Height:     uint32(s.Height),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFmt,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindRenderTarget | d3d11BindShaderRes,
	}
	outTex, err := createD3D11Texture2D(s.device, &outDesc)
	if err != nil {
		return nil, err
	}
	ovDesc := d3d11VideoProcessorOutputViewDesc{ViewDimension: 1}
	var outView *comObject
	// ID3D11VideoDevice::CreateVideoProcessorOutputView is slot 9.
	hr, _, _ := syscall.SyscallN(s.videoDev.vtbl[9], uintptr(unsafe.Pointer(s.videoDev)), uintptr(unsafe.Pointer(outTex)), uintptr(unsafe.Pointer(s.vpEnum)), uintptr(unsafe.Pointer(&ovDesc)), uintptr(unsafe.Pointer(&outView)))
	if !hresultOK(hr) || outView == nil {
		comRelease(outTex)
		return nil, fmt.Errorf("CreateVideoProcessorOutputView failed: 0x%08x", uint32(hr))
	}
	defer comRelease(outView)

	var streams [2]d3d11VideoProcessorStream
	streams[0] = d3d11VideoProcessorStream{
		Enable:        1,
		PInputSurface: uintptr(unsafe.Pointer(s.bgraInView)),
	}
	streamCount := uintptr(1)
	if !s.hideCursor && s.ptrVisible && s.hasPointer && s.cursorView != nil {
		dstRect := d3d11Rect{
			Left:   int32(s.ptrX),
			Top:    int32(s.ptrY),
			Right:  int32(s.ptrX + s.ptrW),
			Bottom: int32(s.ptrY + s.ptrH),
		}
		// ID3D11VideoContext::VideoProcessorSetStreamDestRect is slot 31.
		// Stream alpha defaults to 1.0 (avoid passing float32 via integer SyscallN which breaks ARM64 S0 ABI).
		_, _, _ = syscall.SyscallN(s.videoCtx.vtbl[31], uintptr(unsafe.Pointer(s.videoCtx)), uintptr(unsafe.Pointer(s.vp)), 1, 1, uintptr(unsafe.Pointer(&dstRect)))
		streams[1] = d3d11VideoProcessorStream{
			Enable:        1,
			PInputSurface: uintptr(unsafe.Pointer(s.cursorView)),
		}
		streamCount = 2
	}

	// ID3D11VideoContext::VideoProcessorBlt is slot 53.
	hr, _, _ = syscall.SyscallN(
		s.videoCtx.vtbl[53],
		uintptr(unsafe.Pointer(s.videoCtx)),
		uintptr(unsafe.Pointer(s.vp)),
		uintptr(unsafe.Pointer(outView)),
		0,
		streamCount,
		uintptr(unsafe.Pointer(&streams[0])),
	)
	if !hresultOK(hr) {
		comRelease(outTex)
		return nil, fmt.Errorf("VideoProcessorBlt failed: 0x%08x", uint32(hr))
	}
	return &d3d11FrameSurface{
		tex:    outTex,
		width:  s.Width,
		height: s.Height,
		format: s.Format,
		pts:    time.Duration(time.Now().UnixNano()),
		rects:  rects,
	}, nil
}

func (s *D3D11CaptureStream) releaseCOMOnWorker() {
	s.deviceHandle.Store(0)
	comRelease(s.cursorView)
	s.cursorView = nil
	comRelease(s.cursorTex)
	s.cursorTex = nil
	comRelease(s.bgraInView)
	s.bgraInView = nil
	comRelease(s.bgraTex)
	s.bgraTex = nil
	comRelease(s.vp)
	s.vp = nil
	comRelease(s.vpEnum)
	s.vpEnum = nil
	comRelease(s.videoCtx)
	s.videoCtx = nil
	comRelease(s.videoDev)
	s.videoDev = nil
	comRelease(s.dupl)
	s.dupl = nil
	comRelease(s.devCtx)
	s.devCtx = nil
	comRelease(s.device)
	s.device = nil
}
