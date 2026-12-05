//go:build windows

package winlock

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procWaitNamedPipeW = kernel32.NewProc("WaitNamedPipeW")

// SendSASViaService asks the Session 0 DeskPeerService process to execute
// sas.dll!SendSAS(FALSE). Returns handled=false when the Session 0 control pipe
// is not present (for example when running outside DeskPeerService or against an
// older service binary).
func SendSASViaService() (bool, error) {
	resp, handled, err := callServiceControlPipe(ServiceActionSendSAS, 3*time.Second)
	if !handled {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	if !resp.OK {
		msg := resp.Error
		if msg == "" {
			msg = "service SendSAS failed"
		}
		return true, errors.New(msg)
	}
	return true, nil
}

// LockSessionViaService asks the Session 0 DeskPeerService process to lock the
// active interactive console session. Returns handled=false when the Session 0
// control pipe is not present.
func LockSessionViaService() (bool, error) {
	resp, handled, err := callServiceControlPipe(ServiceActionLockSession, 8*time.Second)
	if !handled {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	if !resp.OK {
		msg := resp.Error
		if msg == "" {
			msg = "service lock session failed"
		}
		return true, errors.New(msg)
	}
	return true, nil
}

func callServiceControlPipe(action string, timeout time.Duration) (ServiceControlResponse, bool, error) {
	payload, err := EncodeServiceControlRequest(action)
	if err != nil {
		return ServiceControlResponse{}, false, err
	}
	pipePtr, err := windows.UTF16PtrFromString(ServiceControlPipeName)
	if err != nil {
		return ServiceControlResponse{}, false, err
	}

	var handle windows.Handle
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		h, openErr := windows.CreateFile(
			pipePtr,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0,
			nil,
			windows.OPEN_EXISTING,
			windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS,
			0,
		)
		if openErr == nil {
			handle = h
			break
		}
		if errors.Is(openErr, windows.ERROR_FILE_NOT_FOUND) {
			return ServiceControlResponse{}, false, nil
		}
		if errors.Is(openErr, windows.ERROR_PIPE_BUSY) && time.Now().Before(deadline) {
			_, _, _ = procWaitNamedPipeW.Call(uintptr(unsafe.Pointer(pipePtr)), 300)
			continue
		}
		return ServiceControlResponse{}, true, fmt.Errorf("connect DeskPeerService pipe: %w", openErr)
	}

	file := os.NewFile(uintptr(handle), ServiceControlPipeName)
	defer file.Close()
	if timeout > 0 {
		_ = file.SetDeadline(time.Now().Add(timeout))
	}
	if _, err := file.Write(payload); err != nil {
		return ServiceControlResponse{}, true, fmt.Errorf("write DeskPeerService pipe: %w", err)
	}
	line, err := bufio.NewReaderSize(file, 1024).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return ServiceControlResponse{}, true, fmt.Errorf("read DeskPeerService pipe: %w", err)
	}
	var resp ServiceControlResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return ServiceControlResponse{}, true, fmt.Errorf("decode DeskPeerService response: %w", err)
	}
	return resp, true, nil
}
