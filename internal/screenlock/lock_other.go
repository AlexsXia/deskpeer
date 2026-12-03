//go:build !windows && !darwin && !linux

package screenlock

func lockScreen() error {
	return ErrUnsupported
}
