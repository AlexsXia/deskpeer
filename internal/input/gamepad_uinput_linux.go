//go:build linux

package input

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	uinputDevicePath = "/dev/uinput"

	// Linux uinput ioctl numbers (asm-generic/ioctl.h).
	uiDevCreate  uintptr = 0x5501
	uiDevDestroy uintptr = 0x5502
	uiDevSetup   uintptr = 0x405c5503
	uiAbsSetup   uintptr = 0x401c5504
	uiSetEvbit   uintptr = 0x40045564
	uiSetKeybit  uintptr = 0x40045565
	uiSetAbsbit  uintptr = 0x40045567

	evSyn uint16 = 0x00
	evKey uint16 = 0x01
	evAbs uint16 = 0x03

	synReport uint16 = 0x00

	btnA      uint16 = 0x130
	btnB      uint16 = 0x131
	btnX      uint16 = 0x133
	btnY      uint16 = 0x134
	btnTL     uint16 = 0x136
	btnTR     uint16 = 0x137
	btnSelect uint16 = 0x13a
	btnStart  uint16 = 0x13b
	btnMode   uint16 = 0x13c
	btnThumbL uint16 = 0x13d
	btnThumbR uint16 = 0x13e

	absX     uint16 = 0x00
	absY     uint16 = 0x01
	absZ     uint16 = 0x02
	absRX    uint16 = 0x03
	absRY    uint16 = 0x04
	absRZ    uint16 = 0x05
	absHat0X uint16 = 0x10
	absHat0Y uint16 = 0x11

	busUSB uint16 = 0x03
)

type uinputInputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

type uinputSetup struct {
	ID           uinputInputID
	Name         [80]byte
	FFEffectsMax uint32
}

type uinputAbsInfo struct {
	Value      int32
	Minimum    int32
	Maximum    int32
	Fuzz       int32
	Flat       int32
	Resolution int32
}

type uinputAbsSetup struct {
	Code    uint16
	_       uint16
	AbsInfo uinputAbsInfo
}

type linuxInputEvent struct {
	Time  unix.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type uinputGamepadBackend struct {
	mu    sync.Mutex
	fd    int
	index uint8
}

func platformGamepadSupported() bool {
	return true
}

func newPlatformGamepadBackend() GamepadBackend {
	return &uinputGamepadBackend{fd: -1}
}

func (b *uinputGamepadBackend) Name() string {
	return "uinput"
}

func (b *uinputGamepadBackend) Open(index uint8) error {
	if index >= MaxGamepads {
		return fmt.Errorf("gamepad index %d out of range [0, %d)", index, MaxGamepads)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fd >= 0 {
		return nil
	}
	fd, err := unix.Open(uinputDevicePath, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if isUinputMissingError(err) {
			return fmt.Errorf("%w: %v", ErrGamepadDriverMissing, err)
		}
		return fmt.Errorf("open %s: %w", uinputDevicePath, err)
	}
	if err := configureUinputXbox360(fd, index); err != nil {
		_ = unix.Close(fd)
		return err
	}
	b.fd = fd
	b.index = index
	return nil
}

func configureUinputXbox360(fd int, index uint8) error {
	for _, ev := range []uintptr{uintptr(evSyn), uintptr(evKey), uintptr(evAbs)} {
		if err := ioctlVal(fd, uiSetEvbit, ev); err != nil {
			return fmt.Errorf("uinput UI_SET_EVBIT(0x%x): %w", ev, err)
		}
	}
	buttons := []uint16{
		btnA, btnB, btnX, btnY,
		btnTL, btnTR, btnSelect, btnStart,
		btnMode, btnThumbL, btnThumbR,
	}
	for _, code := range buttons {
		if err := ioctlVal(fd, uiSetKeybit, uintptr(code)); err != nil {
			return fmt.Errorf("uinput UI_SET_KEYBIT(0x%x): %w", code, err)
		}
	}
	axes := []uinputAbsSetup{
		{Code: absX, AbsInfo: uinputAbsInfo{Minimum: -32768, Maximum: 32767, Fuzz: 16, Flat: 128}},
		{Code: absY, AbsInfo: uinputAbsInfo{Minimum: -32768, Maximum: 32767, Fuzz: 16, Flat: 128}},
		{Code: absZ, AbsInfo: uinputAbsInfo{Minimum: 0, Maximum: 255}},
		{Code: absRX, AbsInfo: uinputAbsInfo{Minimum: -32768, Maximum: 32767, Fuzz: 16, Flat: 128}},
		{Code: absRY, AbsInfo: uinputAbsInfo{Minimum: -32768, Maximum: 32767, Fuzz: 16, Flat: 128}},
		{Code: absRZ, AbsInfo: uinputAbsInfo{Minimum: 0, Maximum: 255}},
		{Code: absHat0X, AbsInfo: uinputAbsInfo{Minimum: -1, Maximum: 1}},
		{Code: absHat0Y, AbsInfo: uinputAbsInfo{Minimum: -1, Maximum: 1}},
	}
	for i := range axes {
		if err := ioctlVal(fd, uiSetAbsbit, uintptr(axes[i].Code)); err != nil {
			return fmt.Errorf("uinput UI_SET_ABSBIT(0x%x): %w", axes[i].Code, err)
		}
		if err := ioctlPtr(fd, uiAbsSetup, unsafe.Pointer(&axes[i])); err != nil {
			return fmt.Errorf("uinput UI_ABS_SETUP(0x%x): %w", axes[i].Code, err)
		}
	}
	var setup uinputSetup
	setup.ID = uinputInputID{
		Bustype: busUSB,
		Vendor:  0x045E,
		Product: 0x028E,
		Version: 0x0110,
	}
	copy(setup.Name[:], fmt.Sprintf("DeskPeer Virtual Xbox 360 Pad %d", index))
	if err := ioctlPtr(fd, uiDevSetup, unsafe.Pointer(&setup)); err != nil {
		return fmt.Errorf("uinput UI_DEV_SETUP: %w", err)
	}
	if err := ioctlVal(fd, uiDevCreate, 0); err != nil {
		return fmt.Errorf("uinput UI_DEV_CREATE: %w", err)
	}
	return nil
}

func (b *uinputGamepadBackend) Submit(report GamepadReport) error {
	if err := report.Validate(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fd < 0 {
		return errors.New("uinput gamepad backend is not open")
	}

	effective := GamepadReport{Index: report.Index}
	if report.Connected {
		effective = report
	}

	events := [20]linuxInputEvent{
		{Type: evKey, Code: btnA, Value: buttonVal(effective.Buttons, GamepadButtonA)},
		{Type: evKey, Code: btnB, Value: buttonVal(effective.Buttons, GamepadButtonB)},
		{Type: evKey, Code: btnX, Value: buttonVal(effective.Buttons, GamepadButtonX)},
		{Type: evKey, Code: btnY, Value: buttonVal(effective.Buttons, GamepadButtonY)},
		{Type: evKey, Code: btnTL, Value: buttonVal(effective.Buttons, GamepadButtonLB)},
		{Type: evKey, Code: btnTR, Value: buttonVal(effective.Buttons, GamepadButtonRB)},
		{Type: evKey, Code: btnSelect, Value: buttonVal(effective.Buttons, GamepadButtonBack)},
		{Type: evKey, Code: btnStart, Value: buttonVal(effective.Buttons, GamepadButtonStart)},
		{Type: evKey, Code: btnMode, Value: buttonVal(effective.Buttons, GamepadButtonGuide)},
		{Type: evKey, Code: btnThumbL, Value: buttonVal(effective.Buttons, GamepadButtonLS)},
		{Type: evKey, Code: btnThumbR, Value: buttonVal(effective.Buttons, GamepadButtonRS)},
		{Type: evAbs, Code: absX, Value: int32(effective.ThumbLX)},
		{Type: evAbs, Code: absY, Value: invertLinuxStickY(effective.ThumbLY)},
		{Type: evAbs, Code: absZ, Value: int32(effective.LeftTrigger)},
		{Type: evAbs, Code: absRX, Value: int32(effective.ThumbRX)},
		{Type: evAbs, Code: absRY, Value: invertLinuxStickY(effective.ThumbRY)},
		{Type: evAbs, Code: absRZ, Value: int32(effective.RightTrigger)},
		{Type: evAbs, Code: absHat0X, Value: hatAxis(effective.Buttons, GamepadButtonDPadLeft, GamepadButtonDPadRight)},
		{Type: evAbs, Code: absHat0Y, Value: hatAxis(effective.Buttons, GamepadButtonDPadUp, GamepadButtonDPadDown)},
		{Type: evSyn, Code: synReport, Value: 0},
	}

	raw := unsafe.Slice((*byte)(unsafe.Pointer(&events[0])), len(events)*int(unsafe.Sizeof(linuxInputEvent{})))
	if _, err := unix.Write(b.fd, raw); err != nil {
		return fmt.Errorf("uinput write report: %w", err)
	}
	return nil
}

func (b *uinputGamepadBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fd < 0 {
		return nil
	}
	_ = ioctlVal(b.fd, uiDevDestroy, 0)
	err := unix.Close(b.fd)
	b.fd = -1
	return err
}

func buttonVal(mask, bit uint32) int32 {
	if mask&bit != 0 {
		return 1
	}
	return 0
}

func hatAxis(mask, negBit, posBit uint32) int32 {
	if mask&negBit != 0 && mask&posBit == 0 {
		return -1
	}
	if mask&posBit != 0 && mask&negBit == 0 {
		return 1
	}
	return 0
}

func invertLinuxStickY(v int16) int32 {
	inv := -int32(v)
	if inv > 32767 {
		return 32767
	}
	if inv < -32768 {
		return -32768
	}
	return inv
}

func ioctlVal(fd int, req uintptr, val uintptr) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, val)
	if errno != 0 {
		return errno
	}
	return nil
}

func ioctlPtr(fd int, req uintptr, ptr unsafe.Pointer) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(ptr))
	if errno != 0 {
		return errno
	}
	return nil
}

func isUinputMissingError(err error) bool {
	return errors.Is(err, unix.ENOENT) ||
		errors.Is(err, unix.EACCES) ||
		errors.Is(err, unix.EPERM) ||
		errors.Is(err, unix.ENODEV) ||
		errors.Is(err, unix.ENXIO)
}
