package screenlock

import "errors"

// ErrUnsupported indicates that OS workstation locking is unavailable on this platform.
var ErrUnsupported = errors.New("screen lock is not supported on this platform")

// Lock immediately locks the active local workstation/session.
func Lock() error {
	return lockScreen()
}
