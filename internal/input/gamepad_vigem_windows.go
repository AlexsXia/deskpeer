//go:build windows

package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// ViGEmBus CTL_CODE definitions from ViGEmBusShared.h:
	// FILE_DEVICE_BUS_EXTENDER = 0x2A, METHOD_BUFFERED = 0, FILE_WRITE_DATA = 0x0002
	// BUSENUM_W_IOCTL(fn) = (0x2A << 16) | (0x02 << 14) | (fn << 2) | 0 = 0x002A8000 | (fn << 2)
	ioctlVigemPluginTarget    uint32 = 0x002AA004 // BUSENUM_W_IOCTL(0x801 + 0x000)
	ioctlVigemUnplugTarget    uint32 = 0x002AA008 // BUSENUM_W_IOCTL(0x801 + 0x001)
	ioctlVigemCheckVersion    uint32 = 0x002AA00C // BUSENUM_W_IOCTL(0x801 + 0x002)
	ioctlVigemWaitDeviceReady uint32 = 0x002AA010 // BUSENUM_W_IOCTL(0x801 + 0x003)
	ioctlXusbSubmitReport     uint32 = 0x002AA808 // BUSENUM_W_IOCTL(0x801 + 0x201)

	vigemCommonVersion uint32 = 0x0001
	vigemTargetXbox360 uint32 = 0
	xbox360VendorID    uint16 = 0x045E
	xbox360ProductID   uint16 = 0x028E

	vigemMaxSerialNo uint32 = 255

	digcfPresent         uint32 = 0x00000002
	digcfDeviceInterface uint32 = 0x00000010
)

// GUID_DEVINTERFACE_BUSENUM_VIGEM: {96E42B22-F5E9-42F8-B043-ED0F932F014F}
var guidDevInterfaceBusEnumViGEm = windows.GUID{
	Data1: 0x96E42B22,
	Data2: 0xF5E9,
	Data3: 0x42F8,
	Data4: [8]byte{0xB0, 0x43, 0xED, 0x0F, 0x93, 0x2F, 0x01, 0x4F},
}

var (
	setupapiDLL                        = syscall.NewLazyDLL("setupapi.dll")
	procSetupDiGetClassDevsW           = setupapiDLL.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces    = setupapiDLL.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetW  = setupapiDLL.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList   = setupapiDLL.NewProc("SetupDiDestroyDeviceInfoList")
)

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid windows.GUID
	flags              uint32
	reserved           uintptr
}

type vigemCheckVersion struct {
	Size    uint32
	Version uint32
}

type vigemPluginTarget struct {
	Size       uint32
	SerialNo   uint32
	TargetType uint32
	VendorID   uint16
	ProductID  uint16
}

type vigemUnplugTarget struct {
	Size     uint32
	SerialNo uint32
}

type vigemWaitDeviceReady struct {
	Size     uint32
	SerialNo uint32
}

type vigemXUSBReport struct {
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type vigemXUSBSubmitReport struct {
	Size     uint32
	SerialNo uint32
	Report   vigemXUSBReport
}

type vigemGamepadBackend struct {
	mu       sync.Mutex
	handle   windows.Handle
	serialNo uint32
	index    uint8
}

func platformGamepadSupported() bool {
	return true
}

func newPlatformGamepadBackend() GamepadBackend {
	return &vigemGamepadBackend{}
}

func (b *vigemGamepadBackend) Name() string {
	return "vigem"
}

func spDeviceInterfaceDetailDataCbSize() uint32 {
	// setupapi.h uses 8-byte packing on 64-bit Windows (sizeof = 8)
	// and 1-byte packing on 32-bit Windows (sizeof = 6).
	if unsafe.Sizeof(uintptr(0)) == 8 {
		return 8
	}
	return 6
}

func discoverViGEmBusDevicePath() (string, error) {
	if err := setupapiDLL.Load(); err != nil {
		return "", fmt.Errorf("%w: load setupapi.dll: %v", ErrGamepadDriverMissing, err)
	}
	guid := guidDevInterfaceBusEnumViGEm
	devInfo, _, callErr := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&guid)),
		0,
		0,
		uintptr(digcfPresent|digcfDeviceInterface),
	)
	if devInfo == uintptr(windows.InvalidHandle) || devInfo == 0 {
		return "", fmt.Errorf("%w: SetupDiGetClassDevsW: %v", ErrGamepadDriverMissing, callErr)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var ifaceData spDeviceInterfaceData
	ifaceData.cbSize = uint32(unsafe.Sizeof(ifaceData))
	ok, _, enumErr := procSetupDiEnumDeviceInterfaces.Call(
		devInfo,
		0,
		uintptr(unsafe.Pointer(&guid)),
		0,
		uintptr(unsafe.Pointer(&ifaceData)),
	)
	if ok == 0 {
		if errors.Is(enumErr, windows.ERROR_NO_MORE_ITEMS) {
			return "", fmt.Errorf("%w: ViGEmBus PnP interface not found", ErrGamepadDriverMissing)
		}
		return "", fmt.Errorf("%w: SetupDiEnumDeviceInterfaces: %v", ErrGamepadDriverMissing, enumErr)
	}

	var requiredSize uint32
	_, _, sizeErr := procSetupDiGetDeviceInterfaceDetW.Call(
		devInfo,
		uintptr(unsafe.Pointer(&ifaceData)),
		0,
		0,
		uintptr(unsafe.Pointer(&requiredSize)),
		0,
	)
	if requiredSize < 6 {
		return "", fmt.Errorf("%w: SetupDiGetDeviceInterfaceDetailW size query failed: %v", ErrGamepadDriverMissing, sizeErr)
	}

	buf := make([]byte, requiredSize+2)
	binary.LittleEndian.PutUint32(buf[:4], spDeviceInterfaceDetailDataCbSize())
	ok, _, detErr := procSetupDiGetDeviceInterfaceDetW.Call(
		devInfo,
		uintptr(unsafe.Pointer(&ifaceData)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(requiredSize),
		0,
		0,
	)
	if ok == 0 {
		return "", fmt.Errorf("SetupDiGetDeviceInterfaceDetailW: %w", detErr)
	}
	devicePath := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(&buf[4])))
	if devicePath == "" {
		return "", fmt.Errorf("%w: empty ViGEmBus device interface path", ErrGamepadDriverMissing)
	}
	return devicePath, nil
}

func isViGEmSerialCollisionError(err error) bool {
	return errors.Is(err, windows.ERROR_INVALID_PARAMETER) ||
		errors.Is(err, windows.ERROR_ALREADY_EXISTS) ||
		errors.Is(err, windows.ERROR_BUSY)
}

func (b *vigemGamepadBackend) Open(index uint8) error {
	if index >= MaxGamepads {
		return fmt.Errorf("gamepad index %d out of range [0, %d)", index, MaxGamepads)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.handle != 0 && b.handle != windows.InvalidHandle {
		return nil
	}
	devicePath, err := discoverViGEmBusDevicePath()
	if err != nil {
		return err
	}
	pathPtr, err := windows.UTF16PtrFromString(devicePath)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if isViGEmDriverMissingError(err) {
			return fmt.Errorf("%w: %v", ErrGamepadDriverMissing, err)
		}
		return fmt.Errorf("open %s: %w", devicePath, err)
	}

	ver := vigemCheckVersion{
		Size:    uint32(unsafe.Sizeof(vigemCheckVersion{})),
		Version: vigemCommonVersion,
	}
	if err := vigemDeviceIoControl(h, ioctlVigemCheckVersion, unsafe.Pointer(&ver), ver.Size); err != nil {
		_ = windows.CloseHandle(h)
		return fmt.Errorf("vigem check version: %w", err)
	}

	var serial uint32
	var pluginErr error
	for candidate := uint32(1); candidate <= vigemMaxSerialNo; candidate++ {
		plugin := vigemPluginTarget{
			Size:       uint32(unsafe.Sizeof(vigemPluginTarget{})),
			SerialNo:   candidate,
			TargetType: vigemTargetXbox360,
			VendorID:   xbox360VendorID,
			ProductID:  xbox360ProductID,
		}
		pluginErr = vigemDeviceIoControl(h, ioctlVigemPluginTarget, unsafe.Pointer(&plugin), plugin.Size)
		if pluginErr == nil {
			serial = candidate
			break
		}
		if !isViGEmSerialCollisionError(pluginErr) {
			break
		}
	}
	if serial == 0 {
		_ = windows.CloseHandle(h)
		return fmt.Errorf("vigem plugin xbox360 target: %w", pluginErr)
	}

	waitReady := vigemWaitDeviceReady{
		Size:     uint32(unsafe.Sizeof(vigemWaitDeviceReady{})),
		SerialNo: serial,
	}
	if err := vigemDeviceIoControl(h, ioctlVigemWaitDeviceReady, unsafe.Pointer(&waitReady), waitReady.Size); err != nil {
		unplug := vigemUnplugTarget{
			Size:     uint32(unsafe.Sizeof(vigemUnplugTarget{})),
			SerialNo: serial,
		}
		_ = vigemDeviceIoControl(h, ioctlVigemUnplugTarget, unsafe.Pointer(&unplug), unplug.Size)
		_ = windows.CloseHandle(h)
		return fmt.Errorf("vigem wait device ready (serial %d): %w", serial, err)
	}

	b.handle = h
	b.serialNo = serial
	b.index = index
	return nil
}

func (b *vigemGamepadBackend) Submit(report GamepadReport) error {
	if err := report.Validate(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.handle == 0 || b.handle == windows.InvalidHandle {
		return errors.New("vigem gamepad backend is not open")
	}

	req := vigemXUSBSubmitReport{
		Size:     uint32(unsafe.Sizeof(vigemXUSBSubmitReport{})),
		SerialNo: b.serialNo,
	}
	if report.Connected {
		req.Report = vigemXUSBReport{
			Buttons:      uint16(report.Buttons & 0xFFFF),
			LeftTrigger:  report.LeftTrigger,
			RightTrigger: report.RightTrigger,
			ThumbLX:      report.ThumbLX,
			ThumbLY:      report.ThumbLY,
			ThumbRX:      report.ThumbRX,
			ThumbRY:      report.ThumbRY,
		}
	}
	if err := vigemDeviceIoControl(b.handle, ioctlXusbSubmitReport, unsafe.Pointer(&req), req.Size); err != nil {
		return fmt.Errorf("vigem submit report: %w", err)
	}
	return nil
}

func (b *vigemGamepadBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.handle == 0 || b.handle == windows.InvalidHandle {
		return nil
	}
	unplug := vigemUnplugTarget{
		Size:     uint32(unsafe.Sizeof(vigemUnplugTarget{})),
		SerialNo: b.serialNo,
	}
	unplugErr := vigemDeviceIoControl(b.handle, ioctlVigemUnplugTarget, unsafe.Pointer(&unplug), unplug.Size)
	closeErr := windows.CloseHandle(b.handle)
	b.handle = 0
	b.serialNo = 0
	if unplugErr != nil {
		return unplugErr
	}
	return closeErr
}

func vigemDeviceIoControl(h windows.Handle, code uint32, inBuf unsafe.Pointer, inSize uint32) error {
	var returned uint32
	return windows.DeviceIoControl(
		h,
		code,
		(*byte)(inBuf),
		inSize,
		nil,
		0,
		&returned,
		nil,
	)
}

func isViGEmDriverMissingError(err error) bool {
	return errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_PATH_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_NO_SUCH_DEVICE) ||
		errors.Is(err, windows.ERROR_BAD_NETPATH)
}
