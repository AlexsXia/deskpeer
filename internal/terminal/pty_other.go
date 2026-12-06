//go:build !linux && !darwin && !windows

package terminal

type UserToken uintptr

func Start(Options) (*Session, error) {
	return nil, ErrUnsupported
}

func (*Session) Resize(int, int) error {
	return ErrUnsupported
}
