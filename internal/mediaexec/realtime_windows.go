//go:build windows

package mediaexec

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processInformationClassPowerThrottling is ProcessPowerThrottling in the
// PROCESS_INFORMATION_CLASS enumeration (processthreadsapi.h).
const processInformationClassPowerThrottling = 4

var (
	modKernel32Realtime       = windows.NewLazySystemDLL("kernel32.dll")
	procSetProcessInformation = modKernel32Realtime.NewProc("SetProcessInformation")
)

var errSetProcessInformationUnavailable = errors.New("SetProcessInformation is unavailable")

func setProcessPowerThrottling(process windows.Handle, st powerThrottlingState) error {
	if procSetProcessInformation.Find() != nil {
		return errSetProcessInformationUnavailable
	}
	ret, _, callErr := procSetProcessInformation.Call(
		uintptr(process),
		uintptr(processInformationClassPowerThrottling),
		uintptr(unsafe.Pointer(&st)),
		unsafe.Sizeof(st),
	)
	if ret == 0 {
		if callErr != nil && !errors.Is(callErr, windows.ERROR_SUCCESS) {
			return callErr
		}
		return errors.New("SetProcessInformation(ProcessPowerThrottling) failed")
	}
	return nil
}

func setCurrentProcessPowerThrottling(st powerThrottlingState) error {
	return setProcessPowerThrottling(windows.CurrentProcess(), st)
}

func setChildProcessPowerThrottling(pid int, st powerThrottlingState) error {
	if pid <= 0 {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return setProcessPowerThrottling(h, st)
}
