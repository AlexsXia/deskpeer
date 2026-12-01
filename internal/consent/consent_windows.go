//go:build windows

package consent

import (
	"context"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsCurrentServerHandle = 0
	wtsCurrentSession      = 0xFFFFFFFF
	mbYesNo                = 0x00000004
	mbIconQuestion         = 0x00000020
	mbTopMost              = 0x00040000
	idYes                  = 6
)

var (
	wtsapi32            = syscall.NewLazyDLL("wtsapi32.dll")
	procWTSSendMessageW = wtsapi32.NewProc("WTSSendMessageW")
)

type windowsPrompter struct{}

func newPlatformPrompter() Prompter { return windowsPrompter{} }

func (windowsPrompter) Ask(ctx context.Context, request Request) (Decision, error) {
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	sessionID := uint32(wtsCurrentSession)
	var processSession uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &processSession); err == nil && processSession == 0 {
		console := windows.WTSGetActiveConsoleSessionId()
		if console == 0 || console == 0xFFFFFFFF {
			return Decision{}, ErrDialogUnavailable
		}
		sessionID = console
	}

	title := dialogTexts().Caption
	body := promptText(request)
	titleUTF16, err := windows.UTF16FromString(title)
	if err != nil {
		return Decision{}, ErrDialogUnavailable
	}
	bodyUTF16, err := windows.UTF16FromString(body)
	if err != nil {
		return Decision{}, ErrDialogUnavailable
	}

	timeout := PromptTimeout
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return Decision{}, context.DeadlineExceeded
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	timeoutSeconds := uint32(timeout.Seconds())
	if timeoutSeconds < 1 {
		timeoutSeconds = 1
	}

	type wtsResult struct {
		ok   uintptr
		resp uint32
	}
	resultCh := make(chan wtsResult, 1)
	go func() {
		var response uint32
		titleBytes := uint32((len(titleUTF16) - 1) * 2)
		bodyBytes := uint32((len(bodyUTF16) - 1) * 2)
		ok, _, _ := procWTSSendMessageW.Call(
			uintptr(wtsCurrentServerHandle),
			uintptr(sessionID),
			uintptr(unsafe.Pointer(&titleUTF16[0])),
			uintptr(titleBytes),
			uintptr(unsafe.Pointer(&bodyUTF16[0])),
			uintptr(bodyBytes),
			uintptr(mbYesNo|mbIconQuestion|mbTopMost),
			uintptr(timeoutSeconds),
			uintptr(unsafe.Pointer(&response)),
			uintptr(1),
		)
		resultCh <- wtsResult{ok: ok, resp: response}
	}()

	select {
	case <-ctx.Done():
		return Decision{}, ctx.Err()
	case res := <-resultCh:
		if res.ok == 0 {
			return Decision{}, ErrDialogUnavailable
		}
		return Decision{
			Allowed:     res.resp == idYes,
			Permissions: request.NormalizedPermissions(),
		}.Normalized(), nil
	}
}
