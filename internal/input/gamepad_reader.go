package input

import (
	"errors"
	"sync"
)

// GamepadReader polls locally connected physical gamepads.
type GamepadReader interface {
	Poll() ([]GamepadReport, error)
	Close() error
}

// NewGamepadReader returns the native local gamepad reader for the host OS.
func NewGamepadReader() GamepadReader {
	return newPlatformGamepadReader()
}

// MockGamepadReader provides a deterministic GamepadReader for tests.
type MockGamepadReader struct {
	mu      sync.Mutex
	reports []GamepadReport
	pollErr error
	closed  bool
}

func NewMockGamepadReader(initial ...GamepadReport) *MockGamepadReader {
	cp := make([]GamepadReport, len(initial))
	copy(cp, initial)
	return &MockGamepadReader{reports: cp}
}

func (m *MockGamepadReader) SetReports(reports ...GamepadReport) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]GamepadReport, len(reports))
	copy(cp, reports)
	m.reports = cp
}

func (m *MockGamepadReader) SetError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pollErr = err
}

func (m *MockGamepadReader) Poll() ([]GamepadReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("gamepad reader is closed")
	}
	if m.pollErr != nil {
		return nil, m.pollErr
	}
	if len(m.reports) == 0 {
		return nil, nil
	}
	out := make([]GamepadReport, len(m.reports))
	copy(out, m.reports)
	return out, nil
}

func (m *MockGamepadReader) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

func (m *MockGamepadReader) IsClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}
