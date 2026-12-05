//go:build !windows

package screenlock

func lockCurrentUser() error {
	return lockScreen()
}
