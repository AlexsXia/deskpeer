//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

func testProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func ignoreSIGTERMInTestHelper() {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, syscall.SIGTERM)
	go func() {
		for range ch {
		}
	}()
}
