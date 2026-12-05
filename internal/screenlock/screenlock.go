package screenlock

import "errors"

// ErrUnsupported indicates that OS workstation locking is unavailable on this platform.
var ErrUnsupported = errors.New("screen lock is not supported on this platform")

// Lock immediately locks the active local workstation/session.
func Lock() error {
	return lockScreen()
}

// LockCurrentUser locks the current interactive user session directly without
// attempting LocalSystem session-hopping. Used by the `deskpeer-agent lock-screen`
// helper invoked inside the active Windows console user session.
func LockCurrentUser() error {
	return lockCurrentUser()
}
