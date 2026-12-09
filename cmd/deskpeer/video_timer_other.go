//go:build !windows

package main

func beginVideoHighResTimer() func() {
	return func() {}
}
