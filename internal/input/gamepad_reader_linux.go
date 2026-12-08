//go:build linux

package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	jsEventButton uint8 = 0x01
	jsEventAxis   uint8 = 0x02
	jsEventInit   uint8 = 0x80
	jsEventSize         = 8
	jsScanBackoff       = 500 * time.Millisecond
)

type linuxGamepadSlot struct {
	fd       int
	report   GamepadReport
	lastScan time.Time
}

type linuxGamepadReader struct {
	mu     sync.Mutex
	closed bool
	slots  [MaxGamepads]linuxGamepadSlot
}

func newPlatformGamepadReader() GamepadReader {
	r := &linuxGamepadReader{}
	for i := range r.slots {
		r.slots[i].fd = -1
		r.slots[i].report.Index = uint8(i)
	}
	return r
}

func (r *linuxGamepadReader) Poll() ([]GamepadReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, errors.New("gamepad reader is closed")
	}

	now := time.Now()
	var reports []GamepadReport
	var buf [jsEventSize]byte

	for i := 0; i < MaxGamepads; i++ {
		slot := &r.slots[i]
		if slot.fd < 0 {
			if !slot.lastScan.IsZero() && now.Sub(slot.lastScan) < jsScanBackoff {
				continue
			}
			slot.lastScan = now
			fd, err := unix.Open(fmt.Sprintf("/dev/input/js%d", i), unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
			if err != nil {
				continue
			}
			slot.fd = fd
			slot.report = GamepadReport{Index: uint8(i), Connected: true}
		}

		disconnected := false
		for n := 0; n < 256; n++ {
			readN, err := unix.Read(slot.fd, buf[:])
			if err != nil {
				if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK) {
					break
				}
				disconnected = true
				break
			}
			if readN == 0 {
				disconnected = true
				break
			}
			if readN != jsEventSize {
				continue
			}
			val := int16(binary.LittleEndian.Uint16(buf[4:6]))
			evType := buf[6]
			number := buf[7]
			applyLinuxJSEvent(&slot.report, evType, number, val)
		}

		if disconnected {
			_ = unix.Close(slot.fd)
			slot.fd = -1
			slot.report = GamepadReport{Index: uint8(i), Connected: false}
			reports = append(reports, slot.report)
		} else if slot.report.Connected {
			reports = append(reports, slot.report)
		}
	}

	return reports, nil
}

func (r *linuxGamepadReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	var firstErr error
	for i := range r.slots {
		if r.slots[i].fd >= 0 {
			if err := unix.Close(r.slots[i].fd); err != nil && firstErr == nil {
				firstErr = err
			}
			r.slots[i].fd = -1
		}
	}
	return firstErr
}

func applyLinuxJSEvent(rep *GamepadReport, evType, number uint8, value int16) {
	baseType := evType &^ jsEventInit
	switch baseType {
	case jsEventButton:
		var bit uint32
		switch number {
		case 0:
			bit = GamepadButtonA
		case 1:
			bit = GamepadButtonB
		case 2:
			bit = GamepadButtonX
		case 3:
			bit = GamepadButtonY
		case 4:
			bit = GamepadButtonLB
		case 5:
			bit = GamepadButtonRB
		case 6:
			bit = GamepadButtonBack
		case 7:
			bit = GamepadButtonStart
		case 8:
			bit = GamepadButtonGuide
		case 9:
			bit = GamepadButtonLS
		case 10:
			bit = GamepadButtonRS
		}
		if bit != 0 {
			if value != 0 {
				rep.Buttons |= bit
			} else {
				rep.Buttons &^= bit
			}
		}
	case jsEventAxis:
		switch number {
		case 0:
			rep.ThumbLX = value
		case 1:
			rep.ThumbLY = int16(invertLinuxStickY(value))
		case 2:
			rep.LeftTrigger = jsAxisToTrigger(value)
		case 3:
			rep.ThumbRX = value
		case 4:
			rep.ThumbRY = int16(invertLinuxStickY(value))
		case 5:
			rep.RightTrigger = jsAxisToTrigger(value)
		case 6:
			rep.Buttons &^= GamepadButtonDPadLeft | GamepadButtonDPadRight
			if value < -16384 {
				rep.Buttons |= GamepadButtonDPadLeft
			} else if value > 16384 {
				rep.Buttons |= GamepadButtonDPadRight
			}
		case 7:
			rep.Buttons &^= GamepadButtonDPadUp | GamepadButtonDPadDown
			if value < -16384 {
				rep.Buttons |= GamepadButtonDPadUp
			} else if value > 16384 {
				rep.Buttons |= GamepadButtonDPadDown
			}
		}
	}
}

func jsAxisToTrigger(v int16) uint8 {
	scaled := (int32(v) + 32768) * 255 / 65535
	if scaled < 0 {
		return 0
	}
	if scaled > 255 {
		return 255
	}
	return uint8(scaled)
}
