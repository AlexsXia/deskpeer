//go:build windows

package input

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const xinputSuccess uint32 = 0

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      xinputGamepad
}

type windowsGamepadReader struct {
	mu            sync.Mutex
	closed        bool
	initOnce      sync.Once
	procGetState  *windows.LazyProc
	prevConnected [MaxGamepads]bool
}

func newPlatformGamepadReader() GamepadReader {
	return &windowsGamepadReader{}
}

func (r *windowsGamepadReader) resolveProc() *windows.LazyProc {
	r.initOnce.Do(func() {
		for _, name := range []string{"xinput1_4.dll", "xinput9_1_0.dll", "xinput1_3.dll"} {
			dll := windows.NewLazySystemDLL(name)
			if err := dll.Load(); err != nil {
				continue
			}
			proc := dll.NewProc("XInputGetState")
			if err := proc.Find(); err != nil {
				continue
			}
			r.procGetState = proc
			return
		}
	})
	return r.procGetState
}

func (r *windowsGamepadReader) Poll() ([]GamepadReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, errors.New("gamepad reader is closed")
	}
	proc := r.resolveProc()
	if proc == nil {
		return nil, nil
	}

	var reports []GamepadReport
	for i := uint32(0); i < MaxGamepads; i++ {
		var st xinputState
		ret, _, _ := proc.Call(uintptr(i), uintptr(unsafe.Pointer(&st)))
		if uint32(ret) == xinputSuccess {
			r.prevConnected[i] = true
			reports = append(reports, GamepadReport{
				Index:        uint8(i),
				Connected:    true,
				Buttons:      uint32(st.Gamepad.Buttons),
				LeftTrigger:  st.Gamepad.LeftTrigger,
				RightTrigger: st.Gamepad.RightTrigger,
				ThumbLX:      st.Gamepad.ThumbLX,
				ThumbLY:      st.Gamepad.ThumbLY,
				ThumbRX:      st.Gamepad.ThumbRX,
				ThumbRY:      st.Gamepad.ThumbRY,
			})
		} else if r.prevConnected[i] {
			r.prevConnected[i] = false
			reports = append(reports, GamepadReport{
				Index:     uint8(i),
				Connected: false,
			})
		}
	}
	return reports, nil
}

func (r *windowsGamepadReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	return nil
}
