//go:build darwin && !cgo

package capture

import (
	"context"
	"os/exec"
)

func wakeDisplayPlatform() bool {
	_ = exec.Command("/usr/bin/caffeinate", "-u", "-t", "2").Run()
	return true
}

func holdDisplayAwakePlatform(context.Context) {}
