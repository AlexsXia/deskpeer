package clipboard

import "errors"

type Kind byte

const (
	KindText Kind = 1
	KindPNG  Kind = 2

	MaxBytes = 8 << 20
)

var ErrUnsupported = errors.New("clipboard sync is unsupported on this platform")

type Backend interface {
	Read() (Kind, []byte, error)
	Write(kind Kind, data []byte) error
}

func New() Backend {
	return newPlatformBackend()
}

func Validate(kind Kind, data []byte) error {
	if kind != KindText && kind != KindPNG {
		return errors.New("unknown clipboard content kind")
	}
	if len(data) == 0 {
		return errors.New("clipboard content is empty")
	}
	if len(data) > MaxBytes {
		return errors.New("clipboard content exceeds 8 MiB")
	}
	return nil
}
