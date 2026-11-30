//go:build !windows

package main

import "os/exec"

func configureManagedAgentProcess(cmd *exec.Cmd) {}

func shouldStageManagedAgent() bool { return false }
