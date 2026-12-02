//go:build unix

package main

import (
	"os"
	"syscall"
)

func (a *agent) installShutdownCleanup() func() {
	return a.installShutdownCleanupForSignals(os.Interrupt, syscall.SIGTERM)
}
