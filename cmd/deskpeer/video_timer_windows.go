//go:build windows

package main

import "golang.org/x/sys/windows"

var (
	modWinMM            = windows.NewLazySystemDLL("winmm.dll")
	procTimeBeginPeriod = modWinMM.NewProc("timeBeginPeriod")
	procTimeEndPeriod   = modWinMM.NewProc("timeEndPeriod")
)

// beginVideoHighResTimer requests 1 ms Windows multimedia timer resolution while
// a remote video decoder session is active so videoPlayoutPacer (6.25 ms at
// 120 fps), RTP reorder timers, and D3D11VA async MFT event polling do not
// quantize to Windows' default 15.625 ms tick.
func beginVideoHighResTimer() func() {
	if procTimeBeginPeriod.Find() != nil || procTimeEndPeriod.Find() != nil {
		return func() {}
	}
	// TIMERR_NOERROR == 0
	ret, _, _ := procTimeBeginPeriod.Call(1)
	if ret != 0 {
		return func() {}
	}
	return func() {
		_, _, _ = procTimeEndPeriod.Call(1)
	}
}
