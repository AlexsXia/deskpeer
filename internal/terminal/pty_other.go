//go:build !linux && !darwin

package terminal

func Start(Options) (*Session, error) {
	return nil, ErrUnsupported
}

func (*Session) Resize(int, int) error {
	return ErrUnsupported
}
