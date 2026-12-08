//go:build windows

package media

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	d3dDriverTypeUnknown   uintptr = 0
	d3dDriverTypeHardware  uintptr = 1
	d3d11SDKVersion        uintptr = 7
	d3d11CreateBgraSupport uintptr = 0x20

	d3d11UsageDefault      uint32 = 0
	d3d11UsageStaging      uint32 = 3
	d3d11BindShaderRes     uint32 = 0x8
	d3d11BindRenderTarget  uint32 = 0x20
	d3d11CPUAccessRead     uint32 = 0x20000
	d3d11CPUAccessWrite    uint32 = 0x10000
	d3d11MapRead           uintptr = 1
	d3d11MapWriteDiscard   uintptr = 4

	dxgiFormatBGRA8UNorm     uint32 = 87
	dxgiFormatBGRA8UNormSRGB uint32 = 91
	dxgiFormatNV12           uint32 = 103
	dxgiFormatAYUV           uint32 = 100

	dxgiErrWaitTimeout         uint32 = 0x887A0027
	dxgiErrAccessLost          uint32 = 0x887A0026
	dxgiErrSessionDisconnected uint32 = 0x887A0028
	dxgiErrNotAvailable        uint32 = 0x887A002A
	winErrAccessDenied         uint32 = 0x80070005

	dxgiOutDuplPointerMonochrome  uint32 = 1
	dxgiOutDuplPointerColor       uint32 = 2
	dxgiOutDuplPointerMaskedColor uint32 = 4

	dxgiUOIDesktopName uintptr = 2
)

var (
	modD3D11               = windows.NewLazySystemDLL("d3d11.dll")
	procD3D11CreateDevice  = modD3D11.NewProc("D3D11CreateDevice")
	modDXGI                = windows.NewLazySystemDLL("dxgi.dll")
	procCreateDXGIFactory1 = modDXGI.NewProc("CreateDXGIFactory1")
	modUser32              = windows.NewLazySystemDLL("user32.dll")
	procGetThreadDesktop   = modUser32.NewProc("GetThreadDesktop")
	procOpenInputDesktop   = modUser32.NewProc("OpenInputDesktop")
	procSetThreadDesktop   = modUser32.NewProc("SetThreadDesktop")
	procCloseDesktop       = modUser32.NewProc("CloseDesktop")
	procGetUserObjInfoW    = modUser32.NewProc("GetUserObjectInformationW")
	procGetDC               = modUser32.NewProc("GetDC")
	procReleaseDC           = modUser32.NewProc("ReleaseDC")
	procEnumDisplayMonitors = modUser32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = modUser32.NewProc("GetMonitorInfoW")
	modGDI32                = windows.NewLazySystemDLL("gdi32.dll")
	procCreateDCW           = modGDI32.NewProc("CreateDCW")
	procDeleteDC            = modGDI32.NewProc("DeleteDC")
	procGetDeviceCaps       = modGDI32.NewProc("GetDeviceCaps")
	modShcore               = windows.NewLazySystemDLL("shcore.dll")
	procGetDpiForMonitor    = modShcore.NewProc("GetDpiForMonitor")

	iidIDXGIFactory1    = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidIDXGIDevice      = windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIOutput1     = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidID3D11Texture2D  = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidID3D11Multithread = windows.GUID{Data1: 0x9b7e4e00, Data2: 0x342c, Data3: 0x4106, Data4: [8]byte{0xa1, 0x9f, 0x4f, 0x27, 0x04, 0xf6, 0x89, 0xf0}}
	iidID3D11VideoDevice = windows.GUID{Data1: 0x10ec4d5b, Data2: 0x975a, Data3: 0x4689, Data4: [8]byte{0xb9, 0xe4, 0xd0, 0xaa, 0xc3, 0x0f, 0xe3, 0x33}}
	iidID3D11VideoCtx   = windows.GUID{Data1: 0x61f21c45, Data2: 0x3c0e, Data3: 0x4a74, Data4: [8]byte{0x9c, 0xea, 0x67, 0x10, 0x0d, 0x9a, 0xd5, 0xe4}}
)

type comObject struct {
	vtbl *[128]uintptr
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

type d3d11MappedSubresource struct {
	PData      unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

type d3d11Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type d3d11Point struct {
	X int32
	Y int32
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

func comAddRef(obj *comObject) {
	if obj != nil && obj.vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl[1], uintptr(unsafe.Pointer(obj)))
	}
}

func comRelease(obj *comObject) {
	if obj != nil && obj.vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl[2], uintptr(unsafe.Pointer(obj)))
	}
}

func createD3D11Device(adapter *comObject) (*comObject, *comObject, error) {
	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, nil, fmt.Errorf("%w: d3d11.dll unavailable: %v", ErrNativeUnavailable, err)
	}
	var device, devCtx *comObject
	var featureLevel uintptr
	driverType := d3dDriverTypeHardware
	adapterPtr := uintptr(0)
	if adapter != nil {
		driverType = d3dDriverTypeUnknown
		adapterPtr = uintptr(unsafe.Pointer(adapter))
	}
	hr, _, _ := procD3D11CreateDevice.Call(
		adapterPtr,
		driverType,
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
		return nil, nil, fmt.Errorf("%w: D3D11CreateDevice failed: 0x%08x", ErrNativeUnavailable, uint32(hr))
	}
	if mt, hrMT := comQueryInterface(device, &iidID3D11Multithread); hresultOK(hrMT) && mt != nil && mt.vtbl != nil {
		// ID3D11Multithread inherits IUnknown (0..2): Enter(3), Leave(4), SetMultithreadProtected(5).
		_, _, _ = syscall.SyscallN(mt.vtbl[5], uintptr(unsafe.Pointer(mt)), 1)
		comRelease(mt)
	}
	return device, devCtx, nil
}

func createD3D11Texture2D(device *comObject, desc *d3d11Texture2DDesc) (*comObject, error) {
	if device == nil || device.vtbl == nil {
		return nil, errors.New("nil D3D11 device")
	}
	var tex *comObject
	hr, _, _ := syscall.SyscallN(device.vtbl[5], uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(desc)), 0, uintptr(unsafe.Pointer(&tex)))
	if !hresultOK(hr) || tex == nil {
		return nil, fmt.Errorf("ID3D11Device.CreateTexture2D failed: 0x%08x", uint32(hr))
	}
	return tex, nil
}

func comObjectFromPtr(ptr uintptr) *comObject {
	if ptr == 0 {
		return nil
	}
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = ptr
	return (*comObject)(p)
}

func acquireOrCreateD3D11Device(deviceHandle uintptr) (*comObject, *comObject, error) {
	if deviceHandle != 0 {
		dev := comObjectFromPtr(deviceHandle)
		if dev != nil && dev.vtbl != nil {
			comAddRef(dev)
			var devCtx *comObject
			// ID3D11Device::GetImmediateContext is slot 40.
			_, _, _ = syscall.SyscallN(dev.vtbl[40], uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(&devCtx)))
			if devCtx != nil {
				if mt, hrMT := comQueryInterface(dev, &iidID3D11Multithread); hresultOK(hrMT) && mt != nil && mt.vtbl != nil {
					_, _, _ = syscall.SyscallN(mt.vtbl[5], uintptr(unsafe.Pointer(mt)), 1)
					comRelease(mt)
				}
				return dev, devCtx, nil
			}
			comRelease(dev)
		}
	}
	return createD3D11Device(nil)
}

func uploadCPUToD3D11Texture(
	device, devCtx *comObject,
	frame FrameSurface,
	uploadTex **comObject,
	uploadW, uploadH *int,
	uploadFmt *uint32,
	scratch *[]byte,
) (*comObject, error) {
	planes, strides, ok := frame.CPUPlanes()
	if !ok || len(planes) == 0 {
		return nil, fmt.Errorf("frame has neither D3D11 texture nor CPU planes")
	}
	dxgiFmt, ok := dxgiFormatForPixelFormat(frame.Format())
	if !ok {
		return nil, fmt.Errorf("unsupported CPU pixel format for D3D11 upload: %v", frame.Format())
	}
	w, h := frame.Size()
	if *uploadTex == nil || *uploadW != w || *uploadH != h || *uploadFmt != dxgiFmt {
		comRelease(*uploadTex)
		*uploadTex = nil
		desc := d3d11Texture2DDesc{
			Width:      uint32(w),
			Height:     uint32(h),
			MipLevels:  1,
			ArraySize:  1,
			Format:     dxgiFmt,
			SampleDesc: dxgiSampleDesc{Count: 1},
			Usage:      d3d11UsageDefault,
			BindFlags:  d3d11BindShaderRes,
		}
		tex, err := createD3D11Texture2D(device, &desc)
		if err != nil {
			return nil, err
		}
		*uploadTex = tex
		*uploadW = w
		*uploadH = h
		*uploadFmt = dxgiFmt
	}

	if frame.Format() == PixelFormatNV12 {
		if len(planes) < 2 || len(strides) < 2 {
			return nil, fmt.Errorf("NV12 frame requires 2 planes")
		}
		uvH := (h + 1) / 2
		total := w * (h + uvH)
		if cap(*scratch) < total {
			*scratch = make([]byte, total)
		}
		buf := (*scratch)[:total]
		for row := 0; row < h; row++ {
			srcOff := row * strides[0]
			if srcOff+w > len(planes[0]) {
				return nil, fmt.Errorf("NV12 Y plane truncated")
			}
			copy(buf[row*w:(row+1)*w], planes[0][srcOff:srcOff+w])
		}
		yBytes := w * h
		for row := 0; row < uvH; row++ {
			srcOff := row * strides[1]
			if srcOff+w > len(planes[1]) {
				return nil, fmt.Errorf("NV12 UV plane truncated")
			}
			copy(buf[yBytes+row*w:yBytes+(row+1)*w], planes[1][srcOff:srcOff+w])
		}
		_, _, _ = syscall.SyscallN(devCtx.vtbl[48], uintptr(unsafe.Pointer(devCtx)), uintptr(unsafe.Pointer(*uploadTex)), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(w), 0)
		return *uploadTex, nil
	}

	rowBytes := w * 4
	total := rowBytes * h
	if cap(*scratch) < total {
		*scratch = make([]byte, total)
	}
	buf := (*scratch)[:total]
	for row := 0; row < h; row++ {
		srcOff := row * strides[0]
		if srcOff+rowBytes > len(planes[0]) {
			return nil, fmt.Errorf("frame plane truncated")
		}
		copy(buf[row*rowBytes:(row+1)*rowBytes], planes[0][srcOff:srcOff+rowBytes])
	}
	_, _, _ = syscall.SyscallN(devCtx.vtbl[48], uintptr(unsafe.Pointer(devCtx)), uintptr(unsafe.Pointer(*uploadTex)), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(rowBytes), 0)
	return *uploadTex, nil
}

func dxgiFormatForPixelFormat(pf PixelFormat) (uint32, bool) {
	switch pf {
	case PixelFormatBGRA:
		return dxgiFormatBGRA8UNorm, true
	case PixelFormatNV12:
		return dxgiFormatNV12, true
	case PixelFormatAYUV:
		return dxgiFormatAYUV, true
	default:
		return 0, false
	}
}
