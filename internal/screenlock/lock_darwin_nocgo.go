//go:build darwin && !cgo

package screenlock

import (
	"fmt"
	"os/exec"
)

func lockScreen() error {
	out, err := exec.Command("/usr/bin/pmset", "displaysleepnow").CombinedOutput()
	if err != nil {
		return fmt.Errorf("pmset displaysleepnow: %w (%s)", err, string(out))
	}
	return nil
}
