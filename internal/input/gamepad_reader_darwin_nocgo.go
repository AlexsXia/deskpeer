//go:build darwin && !cgo

package input

type darwinNoCGOGamepadReader struct{}

func newPlatformGamepadReader() GamepadReader {
	return darwinNoCGOGamepadReader{}
}

func (darwinNoCGOGamepadReader) Poll() ([]GamepadReport, error) {
	return nil, ErrUnsupported
}

func (darwinNoCGOGamepadReader) Close() error {
	return nil
}
