//go:build !windows

package mediaexec

import "os/exec"

func ConfigureProcess(cmd *exec.Cmd) {}
