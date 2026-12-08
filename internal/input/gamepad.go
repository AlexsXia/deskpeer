package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
)

// Standard Xbox/XInput button bitmask constants.
const (
	GamepadButtonDPadUp    uint32 = 0x0001
	GamepadButtonDPadDown  uint32 = 0x0002
	GamepadButtonDPadLeft  uint32 = 0x0004
	GamepadButtonDPadRight uint32 = 0x0008
	GamepadButtonStart     uint32 = 0x0010
	GamepadButtonBack      uint32 = 0x0020
	GamepadButtonLS        uint32 = 0x0040
	GamepadButtonRS        uint32 = 0x0080
	GamepadButtonLB        uint32 = 0x0100
	GamepadButtonRB        uint32 = 0x0200
	GamepadButtonGuide     uint32 = 0x0400
	GamepadButtonA         uint32 = 0x1000
	GamepadButtonB         uint32 = 0x2000
	GamepadButtonX         uint32 = 0x4000
	GamepadButtonY         uint32 = 0x8000
)

const gamepadReportBinarySize = 16

var ErrGamepadDriverMissing = errors.New("virtual gamepad driver is missing or inaccessible")

// GamepadReport represents the full state of one Xbox-compatible gamepad.
type GamepadReport struct {
	Index        uint8  `json:"index"`
	Connected    bool   `json:"connected"`
	Buttons      uint32 `json:"buttons,omitempty"`
	LeftTrigger  uint8  `json:"lt,omitempty"`
	RightTrigger uint8  `json:"rt,omitempty"`
	ThumbLX      int16  `json:"lx,omitempty"`
	ThumbLY      int16  `json:"ly,omitempty"`
	ThumbRX      int16  `json:"rx,omitempty"`
	ThumbRY      int16  `json:"ry,omitempty"`
}

func (r GamepadReport) Validate() error {
	if r.Index >= MaxGamepads {
		return fmt.Errorf("gamepad index %d out of range [0, %d)", r.Index, MaxGamepads)
	}
	return nil
}

// MarshalBinary encodes GamepadReport into a compact 16-byte little-endian frame.
func (r GamepadReport) MarshalBinary() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	buf := make([]byte, gamepadReportBinarySize)
	buf[0] = r.Index
	if r.Connected {
		buf[1] = 1
	}
	buf[2] = r.LeftTrigger
	buf[3] = r.RightTrigger
	binary.LittleEndian.PutUint32(buf[4:8], r.Buttons)
	binary.LittleEndian.PutUint16(buf[8:10], uint16(r.ThumbLX))
	binary.LittleEndian.PutUint16(buf[10:12], uint16(r.ThumbLY))
	binary.LittleEndian.PutUint16(buf[12:14], uint16(r.ThumbRX))
	binary.LittleEndian.PutUint16(buf[14:16], uint16(r.ThumbRY))
	return buf, nil
}

// UnmarshalBinary decodes a 16-byte little-endian frame into GamepadReport.
func (r *GamepadReport) UnmarshalBinary(data []byte) error {
	if len(data) != gamepadReportBinarySize {
		return fmt.Errorf("invalid gamepad report size %d (want %d)", len(data), gamepadReportBinarySize)
	}
	if data[0] >= MaxGamepads {
		return fmt.Errorf("gamepad index %d out of range [0, %d)", data[0], MaxGamepads)
	}
	r.Index = data[0]
	r.Connected = data[1] != 0
	r.LeftTrigger = data[2]
	r.RightTrigger = data[3]
	r.Buttons = binary.LittleEndian.Uint32(data[4:8])
	r.ThumbLX = int16(binary.LittleEndian.Uint16(data[8:10]))
	r.ThumbLY = int16(binary.LittleEndian.Uint16(data[10:12]))
	r.ThumbRX = int16(binary.LittleEndian.Uint16(data[12:14]))
	r.ThumbRY = int16(binary.LittleEndian.Uint16(data[14:16]))
	return nil
}

// GamepadBackend injects virtual gamepad state into the host OS.
type GamepadBackend interface {
	Open(index uint8) error
	Submit(report GamepadReport) error
	Close() error
	Name() string
}

// GamepadInjectionSupported reports whether this platform provides a native
// virtual gamepad injection backend (ViGEmBus on Windows, uinput on Linux).
func GamepadInjectionSupported() bool {
	return platformGamepadSupported()
}

// NewGamepadBackend returns the native virtual gamepad backend for the host OS.
func NewGamepadBackend() GamepadBackend {
	return newPlatformGamepadBackend()
}

// MockGamepadBackend provides a deterministic in-memory GamepadBackend for tests.
type MockGamepadBackend struct {
	mu        sync.Mutex
	open      bool
	index     uint8
	openErr   error
	submitErr error
	openCount int
	closeCnt  int
	reports   []GamepadReport
}

func NewMockGamepadBackend() *MockGamepadBackend {
	return &MockGamepadBackend{}
}

func (m *MockGamepadBackend) Name() string {
	return "mock"
}

func (m *MockGamepadBackend) SetOpenError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openErr = err
}

func (m *MockGamepadBackend) SetSubmitError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.submitErr = err
}

func (m *MockGamepadBackend) Open(index uint8) error {
	if index >= MaxGamepads {
		return fmt.Errorf("gamepad index %d out of range [0, %d)", index, MaxGamepads)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.openErr != nil {
		return m.openErr
	}
	m.open = true
	m.index = index
	m.openCount++
	return nil
}

func (m *MockGamepadBackend) Submit(report GamepadReport) error {
	if err := report.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.open {
		return errors.New("gamepad backend is not open")
	}
	if m.submitErr != nil {
		return m.submitErr
	}
	m.reports = append(m.reports, report)
	return nil
}

func (m *MockGamepadBackend) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.open {
		m.open = false
		m.closeCnt++
	}
	return nil
}

func (m *MockGamepadBackend) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

func (m *MockGamepadBackend) Index() uint8 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.index
}

func (m *MockGamepadBackend) Reports() []GamepadReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]GamepadReport, len(m.reports))
	copy(out, m.reports)
	return out
}

func (m *MockGamepadBackend) LastReport() (GamepadReport, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.reports) == 0 {
		return GamepadReport{}, false
	}
	return m.reports[len(m.reports)-1], true
}
