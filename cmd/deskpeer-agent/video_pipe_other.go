//go:build !windows

package main

import "os"

const rawEncoderPipeBufferBytes = 0

func newRawEncoderStdinPipe() (*os.File, *os.File, error) {
	return os.Pipe()
}
