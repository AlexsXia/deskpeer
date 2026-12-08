//go:build !windows && !linux

package input

import "fmt"

type stubGamepadBackend struct{}

func platformGamepadSupported() bool {
	return false
}

func newPlatformGamepadBackend() GamepadBackend {
	return stubGamepadBackend{}
}

func (stubGamepadBackend) Name() string {
	return "stub"
}

func (stubGamepadBackend) Open(index uint8) error {
	return fmt.Errorf("%w: virtual gamepad is unsupported on this OS", ErrGamepadDriverMissing)
}

func (stubGamepadBackend) Submit(GamepadReport) error {
	return fmt.Errorf("%w: virtual gamepad is unsupported on this OS", ErrGamepadDriverMissing)
}

func (stubGamepadBackend) Close() error {
	return nil
}
