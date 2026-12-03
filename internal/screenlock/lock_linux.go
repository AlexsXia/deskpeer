//go:build linux

package screenlock

import (
	"errors"
	"os/exec"
)

func lockScreen() error {
	candidates := [][]string{
		{"loginctl", "lock-session"},
		{"xdg-screensaver", "lock"},
		{"gnome-screensaver-command", "-l"},
	}
	var lastErr error
	for _, args := range candidates {
		path, err := exec.LookPath(args[0])
		if err != nil {
			lastErr = err
			continue
		}
		if err := exec.Command(path, args[1:]...).Run(); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		return errors.New("no screen lock command available")
	}
	return lastErr
}
