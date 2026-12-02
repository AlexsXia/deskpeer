//go:build !unix

package main

import "os"

func (a *agent) installShutdownCleanup() func() {
	return a.installShutdownCleanupForSignals(os.Interrupt)
}
