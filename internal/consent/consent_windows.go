//go:build windows

package consent

import (
	"context"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const (
	mbYesNo            = 0x00000004
	mbIconWarning      = 0x00000030
	mbDefButton2       = 0x00000100
	mbSetForeground    = 0x00010000
	mbTopMost          = 0x00040000
	idYes              = 6
	idNo               = 7
	messageBoxTimedOut = 32000
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	procMessageBoxTimeoutW = user32.NewProc("MessageBoxTimeoutW")
)

type windowsPrompter struct{}

func newPlatformPrompter() Prompter { return windowsPrompter{} }

func (windowsPrompter) Ask(ctx context.Context, request Request) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := procMessageBoxTimeoutW.Find(); err != nil {
		return false, ErrDialogUnavailable
	}
	text, err := syscall.UTF16PtrFromString(promptText(request))
	if err != nil {
		return false, err
	}
	caption, err := syscall.UTF16PtrFromString("DeskPeer session request")
	if err != nil {
		return false, err
	}
	flags := uintptr(mbYesNo | mbIconWarning | mbDefButton2 | mbSetForeground | mbTopMost)
	result, _, callErr := procMessageBoxTimeoutW.Call(
		0,
		uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(caption)),
		flags,
		0,
		uintptr(PromptTimeout/time.Millisecond),
	)
	if result == 0 {
		return false, fmt.Errorf("MessageBoxTimeoutW: %v", callErr)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch result {
	case idYes:
		return true, nil
	case idNo:
		return false, nil
	case messageBoxTimedOut:
		return false, context.DeadlineExceeded
	default:
		return false, fmt.Errorf("unexpected approval dialog result %d", result)
	}
}
