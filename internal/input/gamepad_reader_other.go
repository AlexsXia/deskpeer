//go:build !windows && !darwin && !linux

package input

type stubGamepadReader struct{}

func newPlatformGamepadReader() GamepadReader {
	return stubGamepadReader{}
}

func (stubGamepadReader) Poll() ([]GamepadReport, error) {
	return nil, ErrUnsupported
}

func (stubGamepadReader) Close() error {
	return nil
}
