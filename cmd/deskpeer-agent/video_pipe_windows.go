//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// windowsRawPipeBufferBytes sets an 8 MiB Windows pipe buffer for raw BGRA/NV12
// FFmpeg stdin streams instead of Go os.Pipe()'s 4 KiB default, eliminating
// thousands of synchronous context switches per 1440p/4K frame.
const rawEncoderPipeBufferBytes = 8 * 1024 * 1024

func newRawEncoderStdinPipe() (*os.File, *os.File, error) {
	var rHandle, wHandle windows.Handle
	if err := windows.CreatePipe(&rHandle, &wHandle, nil, rawEncoderPipeBufferBytes); err != nil {
		return nil, nil, err
	}
	return os.NewFile(uintptr(rHandle), "|0"), os.NewFile(uintptr(wHandle), "|1"), nil
}
