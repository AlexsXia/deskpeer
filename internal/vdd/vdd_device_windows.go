//go:build windows

package vdd

import (
	"crypto/rand"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	swDeviceCapabilitiesRemovable      = 0x00000001
	swDeviceCapabilitiesSilentInstall  = 0x00000002
	swDeviceCapabilitiesDriverRequired = 0x00000008

	hresultAccessDenied  uint32 = 0x80070005
	hresultAlreadyExists uint32 = 0x800700B7

	cmGetDeviceInterfaceListPresent = 0x00000000
	crSuccess                       = 0x00000000
)

var (
	modCfgMgr32                      = windows.NewLazySystemDLL("cfgmgr32.dll")
	procSwDeviceCreate               = modCfgMgr32.NewProc("SwDeviceCreate")
	procSwDeviceClose                = modCfgMgr32.NewProc("SwDeviceClose")
	procCMGetDeviceInterfaceListSize = modCfgMgr32.NewProc("CM_Get_Device_Interface_List_SizeW")
	procCMGetDeviceInterfaceList     = modCfgMgr32.NewProc("CM_Get_Device_Interface_ListW")

	// {8E4C1B2A-6D39-4F1E-9B72-3A5C8D4E10F7} — matches Public.h GUID_DEVINTERFACE_DESKPEER_IDD.
	guidDevInterfaceDeskPeerIDD = windows.GUID{
		Data1: 0x8e4c1b2a,
		Data2: 0x6d39,
		Data3: 0x4f1e,
		Data4: [8]byte{0x9b, 0x72, 0x3a, 0x5c, 0x8d, 0x4e, 0x10, 0xf7},
	}

	swCreateCBOnce sync.Once
	swCreateCBPtr  uintptr
	swCreateSeq    atomic.Uintptr
	swCreateWaiter sync.Map // uintptr -> chan int32
)

type swDeviceCreateInfo struct {
	CbSize               uint32
	PszInstanceId        *uint16
	PszzHardwareIds      *uint16
	PszzCompatibleIds    *uint16
	PContainerId         *windows.GUID
	CapabilityFlags      uint32
	PszDeviceDescription *uint16
	PszDeviceLocation    *uint16
	PSecurityDescriptor  uintptr
}

func initSwDeviceCreateCallback() {
	swCreateCBPtr = syscall.NewCallback(func(_ uintptr, hrCreateResult uintptr, pContext uintptr, _ uintptr) uintptr {
		if raw, ok := swCreateWaiter.Load(pContext); ok {
			if ch, ok := raw.(chan int32); ok {
				select {
				case ch <- int32(hrCreateResult):
				default:
				}
			}
		}
		return 0
	})
}

// Adapter owns a handle-scoped software device (SWDeviceLifetimeHandle) backed
// by DeskPeerIddDriver. If the owning process exits or crashes, Windows PnP
// automatically tears down the software device and all virtual monitors.
type Adapter struct {
	mu           sync.Mutex
	hSwDevice    uintptr
	devHandle    windows.Handle
	pluggedIndex map[uint32]bool
	closed       bool
}

// OpenAdapter creates the DeskPeerIddDriver software device (with
// SWDeviceLifetimeHandle) and waits until its device interface is ready for IOCTLs.
func OpenAdapter(timeout time.Duration) (*Adapter, error) {
	if !SupportsHostOS() {
		return nil, ErrUnsupported
	}
	if !IsDriverInstalled() {
		return nil, ErrDriverNotInstalled
	}
	if err := procSwDeviceCreate.Find(); err != nil {
		return nil, fmt.Errorf("SwDeviceCreate unavailable: %w", err)
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	swCreateCBOnce.Do(initSwDeviceCreateCallback)

	enumPtr, err := windows.UTF16PtrFromString(EnumeratorName)
	if err != nil {
		return nil, err
	}
	parentPtr, err := windows.UTF16PtrFromString(`HTREE\ROOT\0`)
	if err != nil {
		return nil, err
	}
	instancePtr, err := windows.UTF16PtrFromString(InstanceID)
	if err != nil {
		return nil, err
	}
	hwIDs := encodeMultiSZ([]string{HardwareID})
	descPtr, err := windows.UTF16PtrFromString("DeskPeer Virtual Display Adapter")
	if err != nil {
		return nil, err
	}

	info := swDeviceCreateInfo{
		CbSize:               uint32(unsafe.Sizeof(swDeviceCreateInfo{})),
		PszInstanceId:        instancePtr,
		PszzHardwareIds:      &hwIDs[0],
		PszzCompatibleIds:    &hwIDs[0],
		CapabilityFlags:      swDeviceCapabilitiesRemovable | swDeviceCapabilitiesSilentInstall | swDeviceCapabilitiesDriverRequired,
		PszDeviceDescription: descPtr,
	}

	var hSwDevice uintptr
	retryDeadline := time.Now().Add(3 * time.Second)
	for {
		var createErr error
		var retryable bool
		hSwDevice, retryable, createErr = createSoftwareDeviceOnce(enumPtr, parentPtr, &info, hwIDs, timeout)
		if createErr == nil {
			break
		}
		if !retryable || !time.Now().Before(retryDeadline) {
			return nil, createErr
		}
		time.Sleep(250 * time.Millisecond)
	}

	devHandle, err := waitAndOpenDeviceInterface(timeout)
	if err != nil {
		_, _, _ = procSwDeviceClose.Call(hSwDevice)
		return nil, err
	}

	return &Adapter{
		hSwDevice:    hSwDevice,
		devHandle:    devHandle,
		pluggedIndex: make(map[uint32]bool),
	}, nil
}

func createSoftwareDeviceOnce(enumPtr, parentPtr *uint16, info *swDeviceCreateInfo, hwIDs []uint16, timeout time.Duration) (uintptr, bool, error) {
	token := swCreateSeq.Add(1)
	doneCh := make(chan int32, 1)
	swCreateWaiter.Store(token, doneCh)
	defer swCreateWaiter.Delete(token)

	var hSwDevice uintptr
	hr, _, _ := procSwDeviceCreate.Call(
		uintptr(unsafe.Pointer(enumPtr)),
		uintptr(unsafe.Pointer(parentPtr)),
		uintptr(unsafe.Pointer(info)),
		0,
		0,
		swCreateCBPtr,
		token,
		uintptr(unsafe.Pointer(&hSwDevice)),
	)
	runtime.KeepAlive(info)
	runtime.KeepAlive(hwIDs)

	if int32(hr) < 0 {
		code := uint32(hr)
		if code == hresultAccessDenied {
			return 0, false, fmt.Errorf("%w (SwDeviceCreate hr=0x%08x)", ErrPrivilegeRequired, code)
		}
		if code == hresultAlreadyExists {
			return 0, true, fmt.Errorf("SwDeviceCreate already exists (hr=0x%08x)", code)
		}
		return 0, false, fmt.Errorf("SwDeviceCreate failed: hr=0x%08x", code)
	}

	select {
	case cbHR := <-doneCh:
		if cbHR < 0 {
			_, _, _ = procSwDeviceClose.Call(hSwDevice)
			code := uint32(cbHR)
			if code == hresultAccessDenied {
				return 0, false, fmt.Errorf("%w (SwDeviceCreate callback hr=0x%08x)", ErrPrivilegeRequired, code)
			}
			if code == hresultAlreadyExists {
				return 0, true, fmt.Errorf("SwDeviceCreate callback already exists (hr=0x%08x)", code)
			}
			return 0, false, fmt.Errorf("SwDeviceCreate callback failed: hr=0x%08x", code)
		}
		return hSwDevice, false, nil
	case <-time.After(timeout):
		_, _, _ = procSwDeviceClose.Call(hSwDevice)
		return 0, false, errors.New("timed out waiting for DeskPeer Virtual Display adapter creation")
	}
}

func encodeMultiSZ(items []string) []uint16 {
	var out []uint16
	for _, item := range items {
		u := syscall.StringToUTF16(item) // includes single NUL terminator
		out = append(out, u...)
	}
	out = append(out, 0) // final double-NUL terminator
	return out
}

func waitAndOpenDeviceInterface(timeout time.Duration) (windows.Handle, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		path, err := findDeviceInterfacePath()
		if err == nil && path != "" {
			pathPtr, pErr := windows.UTF16PtrFromString(path)
			if pErr != nil {
				return 0, pErr
			}
			h, openErr := windows.CreateFile(
				pathPtr,
				windows.GENERIC_READ|windows.GENERIC_WRITE,
				windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
				nil,
				windows.OPEN_EXISTING,
				windows.FILE_ATTRIBUTE_NORMAL,
				0,
			)
			if openErr == nil && h != windows.InvalidHandle {
				return h, nil
			}
			lastErr = openErr
		} else {
			lastErr = err
		}
		time.Sleep(150 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = errors.New("device interface not found")
	}
	return 0, fmt.Errorf("open DeskPeerIddDriver interface: %w", lastErr)
}

func findDeviceInterfacePath() (string, error) {
	var listLen uint32
	cr, _, _ := procCMGetDeviceInterfaceListSize.Call(
		uintptr(unsafe.Pointer(&listLen)),
		uintptr(unsafe.Pointer(&guidDevInterfaceDeskPeerIDD)),
		0,
		cmGetDeviceInterfaceListPresent,
	)
	if cr != crSuccess || listLen <= 1 {
		return "", fmt.Errorf("CM_Get_Device_Interface_List_SizeW cr=0x%x len=%d", cr, listLen)
	}
	buf := make([]uint16, listLen)
	cr, _, _ = procCMGetDeviceInterfaceList.Call(
		uintptr(unsafe.Pointer(&guidDevInterfaceDeskPeerIDD)),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		cmGetDeviceInterfaceListPresent,
	)
	if cr != crSuccess {
		return "", fmt.Errorf("CM_Get_Device_Interface_ListW cr=0x%x", cr)
	}
	// First NUL-terminated entry in the multi-sz buffer.
	path := windows.UTF16ToString(buf)
	if path == "" {
		return "", errors.New("empty DeskPeerIddDriver interface list")
	}
	return path, nil
}

// PlugIn attaches virtual monitor connectorIndex (0..MaxMonitors-1).
// Retries briefly while IddCxAdapterInitAsync finishes initializing in WUDFHost.
func (a *Adapter) PlugIn(connectorIndex uint32, edid uint32) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.devHandle == 0 {
		return errors.New("virtual display adapter is closed")
	}
	var containerID [16]byte
	_, _ = rand.Read(containerID[:])
	// RFC 4122 version 4 UUID bits.
	containerID[6] = (containerID[6] & 0x0f) | 0x40
	containerID[8] = (containerID[8] & 0x3f) | 0x80
	payload := EncodePlugIn(connectorIndex, edid, containerID)

	deadline := time.Now().Add(8 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		var returned uint32
		err := windows.DeviceIoControl(
			a.devHandle,
			IOCTLPlugIn,
			&payload[0],
			uint32(len(payload)),
			nil,
			0,
			&returned,
			nil,
		)
		if err == nil {
			a.pluggedIndex[connectorIndex] = true
			return nil
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("%w (IOCTL_DESKPEER_IDD_PLUG_IN: %v)", ErrPrivilegeRequired, err)
		}
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return fmt.Errorf("IOCTL_DESKPEER_IDD_PLUG_IN(%d): %w", connectorIndex, err)
		}
		lastErr = err
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("IOCTL_DESKPEER_IDD_PLUG_IN(%d): %w", connectorIndex, lastErr)
}

// UpdateModes updates the target resolutions/refresh rates advertised by connectorIndex.
func (a *Adapter) UpdateModes(connectorIndex uint32, modes []Mode) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.devHandle == 0 {
		return errors.New("virtual display adapter is closed")
	}
	payload, err := EncodeUpdateModes(connectorIndex, modes)
	if err != nil {
		return err
	}
	var returned uint32
	if err := windows.DeviceIoControl(
		a.devHandle,
		IOCTLUpdateModes,
		&payload[0],
		uint32(len(payload)),
		nil,
		0,
		&returned,
		nil,
	); err != nil {
		return fmt.Errorf("IOCTL_DESKPEER_IDD_UPDATE_MONITOR_MODE(%d): %w", connectorIndex, err)
	}
	return nil
}

// PlugOut detaches virtual monitor connectorIndex.
func (a *Adapter) PlugOut(connectorIndex uint32) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.devHandle == 0 {
		return nil
	}
	payload := EncodePlugOut(connectorIndex)
	var returned uint32
	err := windows.DeviceIoControl(
		a.devHandle,
		IOCTLPlugOut,
		&payload[0],
		uint32(len(payload)),
		nil,
		0,
		&returned,
		nil,
	)
	delete(a.pluggedIndex, connectorIndex)
	return err
}

// Close unplugs all attached virtual monitors, closes the device interface handle,
// and tears down the software device via SwDeviceClose.
func (a *Adapter) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	devHandle := a.devHandle
	hSw := a.hSwDevice
	indices := make([]uint32, 0, len(a.pluggedIndex))
	for idx := range a.pluggedIndex {
		indices = append(indices, idx)
	}
	a.pluggedIndex = nil
	a.devHandle = 0
	a.hSwDevice = 0
	a.mu.Unlock()

	if devHandle != 0 {
		for _, idx := range indices {
			payload := EncodePlugOut(idx)
			var returned uint32
			_ = windows.DeviceIoControl(devHandle, IOCTLPlugOut, &payload[0], uint32(len(payload)), nil, 0, &returned, nil)
		}
		_ = windows.CloseHandle(devHandle)
	}
	if hSw != 0 {
		_, _, _ = procSwDeviceClose.Call(hSw)
	}
}
