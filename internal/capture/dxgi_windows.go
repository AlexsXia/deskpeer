//go:build windows

package capture

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	d3dDriverTypeHardware  uintptr = 1
	d3d11SDKVersion        uintptr = 7
	d3d11CreateBgraSupport uintptr = 0x20
	d3d11UsageStaging      uint32  = 3
	d3d11CPUAccessRead     uint32  = 0x20000
	d3d11MapRead             uintptr = 1
	dxgiFormatBGRA8UNorm     uint32  = 87
	dxgiFormatBGRA8UNormSRGB uint32  = 91

	dxgiOutDuplPointerMonochrome  uint32 = 1
	dxgiOutDuplPointerColor       uint32 = 2
	dxgiOutDuplPointerMaskedColor uint32 = 4

	dxgiErrWaitTimeout uint32 = 0x887A0027
	dxgiErrAccessLost  uint32 = 0x887A0026
)

var (
	modD3D11              = windows.NewLazySystemDLL("d3d11.dll")
	procD3D11CreateDevice = modD3D11.NewProc("D3D11CreateDevice")

	iidIDXGIDevice    = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIOutput1   = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidID3D11Texture2 = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

type dxgiRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type dxgiPoint struct {
	X int32
	Y int32
}

type dxgiOutputDesc struct {
	DeviceName         [32]uint16
	DesktopCoordinates dxgiRect
	AttachedToDesktop  int32
	Rotation           uint32
	Monitor            uintptr
}

type dxgiOutDuplPointerPosition struct {
	Position dxgiPoint
	Visible  int32
}

type dxgiOutDuplFrameInfo struct {
	LastPresentTime           int64
	LastMouseUpdateTime       int64
	AccumulatedFrames         uint32
	RectsCoalesced            int32
	ProtectedContentMaskedOut int32
	PointerPosition           dxgiOutDuplPointerPosition
	TotalMetadataBufferSize   uint32
	PointerShapeBufferSize    uint32
}

type dxgiOutDuplPointerShapeInfo struct {
	Type    uint32
	Width   uint32
	Height  uint32
	Pitch   uint32
	HotSpot dxgiPoint
}

type dxgiSampleDesc struct {
	Count   uint32
	Quality uint32
}

type d3d11Texture2DDesc struct {
	Width          uint32
	Height         uint32
	MipLevels      uint32
	ArraySize      uint32
	Format         uint32
	SampleDesc     dxgiSampleDesc
	Usage          uint32
	BindFlags      uint32
	CPUAccessFlags uint32
	MiscFlags      uint32
}

type comObject struct {
	vtbl *[64]uintptr
}

type d3d11MappedSubresource struct {
	PData      unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

// DXGIDisplayStream continuously duplicates a Windows monitor surface via DXGI
// Desktop Duplication into tightly packed BGRA frames.
type DXGIDisplayStream struct {
	Width  int
	Height int

	mu          sync.Mutex
	device      *comObject
	devCtx      *comObject
	dupl        *comObject
	stagingTex  *comObject
	hideCursor  bool
	hasFrame    bool
	lastBGRA    []byte
	pointerBuf  []byte
	pointerInfo dxgiOutDuplPointerShapeInfo
	pointerX    int
	pointerY    int
	pointerVis  bool
	hasPointer  bool
	closed      atomic.Bool
}

// StartDXGIDisplayStream initializes D3D11 + IDXGIOutputDuplication for monitor.
func StartDXGIDisplayStream(monitor Monitor, hideCursor bool) (*DXGIDisplayStream, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, fmt.Errorf("d3d11.dll unavailable: %w", err)
	}

	var device, devCtx *comObject
	var featureLevel uintptr
	hr, _, _ := procD3D11CreateDevice.Call(
		0,
		d3dDriverTypeHardware,
		0,
		d3d11CreateBgraSupport,
		0,
		0,
		d3d11SDKVersion,
		uintptr(unsafe.Pointer(&device)),
		uintptr(unsafe.Pointer(&featureLevel)),
		uintptr(unsafe.Pointer(&devCtx)),
	)
	if !hresultOK(hr) || device == nil || devCtx == nil {
		comRelease(device)
		comRelease(devCtx)
		return nil, fmt.Errorf("D3D11CreateDevice failed: 0x%08x", uint32(hr))
	}

	dxgiDev, hr := comQueryInterface(device, &iidIDXGIDevice)
	if !hresultOK(hr) || dxgiDev == nil {
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("QueryInterface(IDXGIDevice) failed: 0x%08x", uint32(hr))
	}
	defer comRelease(dxgiDev)

	// IDXGIDevice::GetAdapter is slot 7 (IUnknown 3 + IDXGIObject 4).
	var adapter *comObject
	if dxgiDev.vtbl != nil {
		hr, _, _ = syscall.SyscallN(dxgiDev.vtbl[7], uintptr(unsafe.Pointer(dxgiDev)), uintptr(unsafe.Pointer(&adapter)))
	}
	if !hresultOK(hr) || adapter == nil {
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("IDXGIDevice.GetAdapter failed: 0x%08x", uint32(hr))
	}
	defer comRelease(adapter)

	output, outBounds, err := selectDXGIOutput(adapter, monitor)
	if err != nil {
		comRelease(devCtx)
		comRelease(device)
		return nil, err
	}
	defer comRelease(output)

	output1, hr := comQueryInterface(output, &iidIDXGIOutput1)
	if !hresultOK(hr) || output1 == nil {
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("QueryInterface(IDXGIOutput1) failed: 0x%08x", uint32(hr))
	}
	defer comRelease(output1)

	// IDXGIOutput1::DuplicateOutput is slot 22.
	var dupl *comObject
	if output1.vtbl != nil {
		hr, _, _ = syscall.SyscallN(output1.vtbl[22], uintptr(unsafe.Pointer(output1)), uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(&dupl)))
	}
	if !hresultOK(hr) || dupl == nil {
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("IDXGIOutput1.DuplicateOutput failed: 0x%08x", uint32(hr))
	}

	w := outBounds.Dx()
	h := outBounds.Dy()
	if w <= 0 || h <= 0 {
		comRelease(dupl)
		comRelease(devCtx)
		comRelease(device)
		return nil, fmt.Errorf("invalid DXGI output dimensions %dx%d", w, h)
	}

	return &DXGIDisplayStream{
		Width:      w,
		Height:     h,
		device:     device,
		devCtx:     devCtx,
		dupl:       dupl,
		hideCursor: hideCursor,
		lastBGRA:   make([]byte, w*h*4),
	}, nil
}

// FrameSize returns the byte size of one BGRA frame.
func (s *DXGIDisplayStream) FrameSize() int {
	return s.Width * s.Height * 4
}

// ReadFrame acquires the next desktop frame up to timeoutMs and writes tightly
// packed BGRA bytes into out. Returns (true, nil) if a new frame was produced,
// (false, nil) on timeout without desktop updates, or an error on lost access / fatal failure.
func (s *DXGIDisplayStream) ReadFrame(out []byte, timeoutMs uint32) (bool, error) {
	if s == nil || s.closed.Load() {
		return false, errors.New("DXGI stream closed")
	}
	if len(out) < s.FrameSize() {
		return false, errors.New("DXGI frame buffer too small")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.dupl == nil || s.dupl.vtbl == nil {
		return false, errors.New("DXGI stream closed")
	}

	var frameInfo dxgiOutDuplFrameInfo
	var desktopRes *comObject
	// IDXGIOutputDuplication::AcquireNextFrame is slot 8.
	hr, _, _ := syscall.SyscallN(
		s.dupl.vtbl[8],
		uintptr(unsafe.Pointer(s.dupl)),
		uintptr(timeoutMs),
		uintptr(unsafe.Pointer(&frameInfo)),
		uintptr(unsafe.Pointer(&desktopRes)),
	)
	if uint32(hr) == dxgiErrWaitTimeout {
		return false, nil
	}
	if uint32(hr) == dxgiErrAccessLost {
		return false, fmt.Errorf("%w: AcquireNextFrame failed: 0x%08x", ErrDXGIAccessLost, uint32(hr))
	}
	if !hresultOK(hr) {
		return false, fmt.Errorf("AcquireNextFrame failed: 0x%08x", uint32(hr))
	}
	defer func() {
		comRelease(desktopRes)
		// IDXGIOutputDuplication::ReleaseFrame is slot 14.
		if s.dupl != nil && s.dupl.vtbl != nil {
			_, _, _ = syscall.SyscallN(s.dupl.vtbl[14], uintptr(unsafe.Pointer(s.dupl)))
		}
	}()

	if !s.hideCursor && frameInfo.LastMouseUpdateTime != 0 {
		s.pointerVis = frameInfo.PointerPosition.Visible != 0
		s.pointerX = int(frameInfo.PointerPosition.Position.X)
		s.pointerY = int(frameInfo.PointerPosition.Position.Y)
		if frameInfo.PointerShapeBufferSize > 0 {
			s.updatePointerShape(frameInfo.PointerShapeBufferSize)
		}
	}

	if frameInfo.LastPresentTime != 0 || !s.hasFrame {
		if desktopRes == nil {
			return false, nil
		}
		if err := s.copyDesktopResourceLocked(desktopRes); err != nil {
			return false, err
		}
		s.hasFrame = true
	}

	if !s.hasFrame {
		return false, nil
	}
	copy(out, s.lastBGRA)
	if !s.hideCursor && s.pointerVis && s.hasPointer {
		compositeDXGIPointer(out, s.Width, s.Height, s.pointerX, s.pointerY, s.pointerInfo, s.pointerBuf)
	}
	return true, nil
}

func (s *DXGIDisplayStream) updatePointerShape(needed uint32) {
	if needed == 0 || needed > 4<<20 || s.dupl == nil || s.dupl.vtbl == nil {
		return
	}
	if uint32(len(s.pointerBuf)) < needed {
		s.pointerBuf = make([]byte, needed)
	}
	var reqSize uint32
	var info dxgiOutDuplPointerShapeInfo
	// IDXGIOutputDuplication::GetFramePointerShape is slot 11.
	hr, _, _ := syscall.SyscallN(
		s.dupl.vtbl[11],
		uintptr(unsafe.Pointer(s.dupl)),
		uintptr(len(s.pointerBuf)),
		uintptr(unsafe.Pointer(&s.pointerBuf[0])),
		uintptr(unsafe.Pointer(&reqSize)),
		uintptr(unsafe.Pointer(&info)),
	)
	if hresultOK(hr) {
		s.pointerInfo = info
		s.hasPointer = true
	}
}

func (s *DXGIDisplayStream) copyDesktopResourceLocked(desktopRes *comObject) error {
	srcTex, hr := comQueryInterface(desktopRes, &iidID3D11Texture2)
	if !hresultOK(hr) || srcTex == nil || srcTex.vtbl == nil {
		return fmt.Errorf("QueryInterface(ID3D11Texture2D) failed: 0x%08x", uint32(hr))
	}
	defer comRelease(srcTex)

	var srcDesc d3d11Texture2DDesc
	// ID3D11Texture2D::GetDesc is slot 10.
	_, _, _ = syscall.SyscallN(srcTex.vtbl[10], uintptr(unsafe.Pointer(srcTex)), uintptr(unsafe.Pointer(&srcDesc)))
	if srcDesc.Width == 0 || srcDesc.Height == 0 {
		return errors.New("DXGI frame texture has zero size")
	}
	if srcDesc.Format != dxgiFormatBGRA8UNorm && srcDesc.Format != dxgiFormatBGRA8UNormSRGB {
		return fmt.Errorf("unsupported DXGI desktop pixel format: %d", srcDesc.Format)
	}
	if int(srcDesc.Width) != s.Width || int(srcDesc.Height) != s.Height {
		return fmt.Errorf("%w: DXGI output dimensions changed (%dx%d -> %dx%d)", ErrDXGIAccessLost, s.Width, s.Height, srcDesc.Width, srcDesc.Height)
	}

	if s.stagingTex == nil {
		if err := s.ensureStagingTextureLocked(); err != nil {
			return err
		}
	}
	if s.devCtx == nil || s.devCtx.vtbl == nil || s.stagingTex == nil {
		return errors.New("DXGI device context not initialized")
	}

	// ID3D11DeviceContext::CopyResource is slot 47.
	_, _, _ = syscall.SyscallN(s.devCtx.vtbl[47], uintptr(unsafe.Pointer(s.devCtx)), uintptr(unsafe.Pointer(s.stagingTex)), uintptr(unsafe.Pointer(srcTex)))

	var mapped d3d11MappedSubresource
	// ID3D11DeviceContext::Map is slot 14.
	hr, _, _ = syscall.SyscallN(s.devCtx.vtbl[14], uintptr(unsafe.Pointer(s.devCtx)), uintptr(unsafe.Pointer(s.stagingTex)), 0, d3d11MapRead, 0, uintptr(unsafe.Pointer(&mapped)))
	if !hresultOK(hr) || mapped.PData == nil {
		return fmt.Errorf("ID3D11DeviceContext.Map failed: 0x%08x", uint32(hr))
	}
	defer func() {
		// ID3D11DeviceContext::Unmap is slot 15.
		if s.devCtx != nil && s.devCtx.vtbl != nil && s.stagingTex != nil {
			_, _, _ = syscall.SyscallN(s.devCtx.vtbl[15], uintptr(unsafe.Pointer(s.devCtx)), uintptr(unsafe.Pointer(s.stagingTex)), 0)
		}
	}()

	rowBytes := s.Width * 4
	pitch := int(mapped.RowPitch)
	if pitch < rowBytes {
		return fmt.Errorf("unexpected DXGI row pitch %d < %d", pitch, rowBytes)
	}
	if len(s.lastBGRA) < s.Height*rowBytes {
		return errors.New("DXGI frame cache buffer smaller than frame")
	}
	srcBase := unsafe.Slice((*byte)(mapped.PData), pitch*s.Height)
	for row := 0; row < s.Height; row++ {
		copy(s.lastBGRA[row*rowBytes:(row+1)*rowBytes], srcBase[row*pitch:row*pitch+rowBytes])
	}
	return nil
}

func (s *DXGIDisplayStream) ensureStagingTextureLocked() error {
	if s.device == nil || s.device.vtbl == nil {
		return errors.New("DXGI D3D11 device not initialized")
	}
	desc := d3d11Texture2DDesc{
		Width:          uint32(s.Width),
		Height:         uint32(s.Height),
		MipLevels:      1,
		ArraySize:      1,
		Format:         dxgiFormatBGRA8UNorm,
		SampleDesc:     dxgiSampleDesc{Count: 1, Quality: 0},
		Usage:          d3d11UsageStaging,
		BindFlags:      0,
		CPUAccessFlags: d3d11CPUAccessRead,
		MiscFlags:      0,
	}
	var tex *comObject
	// ID3D11Device::CreateTexture2D is slot 5.
	hr, _, _ := syscall.SyscallN(s.device.vtbl[5], uintptr(unsafe.Pointer(s.device)), uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&tex)))
	if !hresultOK(hr) || tex == nil {
		return fmt.Errorf("ID3D11Device.CreateTexture2D failed: 0x%08x", uint32(hr))
	}
	s.stagingTex = tex
	return nil
}

// Close releases all DXGI and D3D11 COM interfaces.
func (s *DXGIDisplayStream) Close() error {
	if s == nil || !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	comRelease(s.stagingTex)
	s.stagingTex = nil
	comRelease(s.dupl)
	s.dupl = nil
	comRelease(s.devCtx)
	s.devCtx = nil
	comRelease(s.device)
	s.device = nil
	return nil
}

type dxgiOutputCandidate struct {
	index  int
	bounds image.Rectangle
}

func selectDXGIOutput(adapter *comObject, monitor Monitor) (*comObject, image.Rectangle, error) {
	var outputs []*comObject
	var candidates []dxgiOutputCandidate
	defer func() {
		for _, ptr := range outputs {
			if ptr != nil {
				comRelease(ptr)
			}
		}
	}()

	if adapter == nil || adapter.vtbl == nil {
		return nil, image.Rectangle{}, errors.New("nil DXGI adapter")
	}
	for idx := uint32(0); idx < 16; idx++ {
		var out *comObject
		// IDXGIAdapter::EnumOutputs is slot 7.
		hr, _, _ := syscall.SyscallN(adapter.vtbl[7], uintptr(unsafe.Pointer(adapter)), uintptr(idx), uintptr(unsafe.Pointer(&out)))
		if !hresultOK(hr) || out == nil {
			break
		}
		var desc dxgiOutputDesc
		// IDXGIOutput::GetDesc is slot 7.
		if out.vtbl != nil {
			hr, _, _ = syscall.SyscallN(out.vtbl[7], uintptr(unsafe.Pointer(out)), uintptr(unsafe.Pointer(&desc)))
		} else {
			hr = 0x80004003
		}
		if !hresultOK(hr) || desc.AttachedToDesktop == 0 {
			comRelease(out)
			continue
		}
		bounds := image.Rect(
			int(desc.DesktopCoordinates.Left),
			int(desc.DesktopCoordinates.Top),
			int(desc.DesktopCoordinates.Right),
			int(desc.DesktopCoordinates.Bottom),
		)
		outputs = append(outputs, out)
		candidates = append(candidates, dxgiOutputCandidate{index: int(idx), bounds: bounds})
	}
	if len(candidates) == 0 {
		return nil, image.Rectangle{}, errors.New("no attached DXGI outputs found")
	}

	picked := matchDXGIOutputIndex(candidates, monitor)
	selected := outputs[picked]
	outputs[picked] = nil
	return selected, candidates[picked].bounds, nil
}

func matchDXGIOutputIndex(candidates []dxgiOutputCandidate, monitor Monitor) int {
	for i, c := range candidates {
		if c.bounds == monitor.Bounds {
			return i
		}
	}
	for i, c := range candidates {
		if c.bounds.Min == monitor.Bounds.Min {
			return i
		}
	}
	if monitor.ID >= 0 && monitor.ID < len(candidates) {
		return monitor.ID
	}
	return 0
}

func compositeDXGIPointer(
	bgra []byte,
	width, height int,
	px, py int,
	info dxgiOutDuplPointerShapeInfo,
	shape []byte,
) {
	cw := int(info.Width)
	ch := int(info.Height)
	pitch := int(info.Pitch)
	if width <= 0 || height <= 0 || cw <= 0 || ch <= 0 || pitch <= 0 {
		return
	}
	stride := width * 4
	if len(bgra) < height*stride {
		return
	}
	if info.Type == dxgiOutDuplPointerMonochrome {
		ch /= 2
		if ch <= 0 || (cw+7)/8 > pitch {
			return
		}
	}

	switch info.Type {
	case dxgiOutDuplPointerMonochrome:
		xorOffset := ch * pitch
		if len(shape) < xorOffset*2 {
			return
		}
		for row := 0; row < ch; row++ {
			dy := py + row
			if dy < 0 || dy >= height {
				continue
			}
			for col := 0; col < cw; col++ {
				dx := px + col
				if dx < 0 || dx >= width {
					continue
				}
				byteIdx := col >> 3
				mask := byte(0x80 >> (uint(col) & 7))
				andBit := (shape[row*pitch+byteIdx] & mask) != 0
				xorBit := (shape[xorOffset+row*pitch+byteIdx] & mask) != 0
				off := dy*stride + dx*4
				if !andBit {
					if xorBit {
						bgra[off], bgra[off+1], bgra[off+2], bgra[off+3] = 255, 255, 255, 255
					} else {
						bgra[off], bgra[off+1], bgra[off+2], bgra[off+3] = 0, 0, 0, 255
					}
				} else if xorBit {
					bgra[off] ^= 0xFF
					bgra[off+1] ^= 0xFF
					bgra[off+2] ^= 0xFF
				}
			}
		}
	case dxgiOutDuplPointerColor:
		if len(shape) < ch*pitch {
			return
		}
		for row := 0; row < ch; row++ {
			dy := py + row
			if dy < 0 || dy >= height {
				continue
			}
			for col := 0; col < cw; col++ {
				dx := px + col
				if dx < 0 || dx >= width {
					continue
				}
				sOff := row*pitch + col*4
				if sOff+3 >= len(shape) {
					continue
				}
				alpha := uint32(shape[sOff+3])
				if alpha == 0 {
					continue
				}
				dOff := dy*stride + dx*4
				if alpha == 255 {
					bgra[dOff] = shape[sOff]
					bgra[dOff+1] = shape[sOff+1]
					bgra[dOff+2] = shape[sOff+2]
					bgra[dOff+3] = 255
				} else {
					inv := 255 - alpha
					bgra[dOff] = byte((uint32(shape[sOff])*alpha + uint32(bgra[dOff])*inv) / 255)
					bgra[dOff+1] = byte((uint32(shape[sOff+1])*alpha + uint32(bgra[dOff+1])*inv) / 255)
					bgra[dOff+2] = byte((uint32(shape[sOff+2])*alpha + uint32(bgra[dOff+2])*inv) / 255)
					bgra[dOff+3] = 255
				}
			}
		}
	case dxgiOutDuplPointerMaskedColor:
		if len(shape) < ch*pitch {
			return
		}
		for row := 0; row < ch; row++ {
			dy := py + row
			if dy < 0 || dy >= height {
				continue
			}
			for col := 0; col < cw; col++ {
				dx := px + col
				if dx < 0 || dx >= width {
					continue
				}
				sOff := row*pitch + col*4
				if sOff+3 >= len(shape) {
					continue
				}
				dOff := dy*stride + dx*4
				mask := shape[sOff+3]
				if mask == 0xFF {
					bgra[dOff] ^= shape[sOff]
					bgra[dOff+1] ^= shape[sOff+1]
					bgra[dOff+2] ^= shape[sOff+2]
				} else {
					bgra[dOff] = shape[sOff]
					bgra[dOff+1] = shape[sOff+1]
					bgra[dOff+2] = shape[sOff+2]
					bgra[dOff+3] = 255
				}
			}
		}
	}
}

func hresultOK(hr uintptr) bool {
	return int32(hr) >= 0
}

func comQueryInterface(obj *comObject, iid *windows.GUID) (*comObject, uintptr) {
	if obj == nil || obj.vtbl == nil || iid == nil {
		return nil, 0x80004003
	}
	var out *comObject
	hr, _, _ := syscall.SyscallN(obj.vtbl[0], uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, hr
}

func comRelease(obj *comObject) {
	if obj != nil && obj.vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl[2], uintptr(unsafe.Pointer(obj)))
	}
}
