//go:build windows

package consent

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const wmCommand = 0x0111

var (
	procFindWindowW  = user32.NewProc("FindWindowW")
	procSendMessageW = user32.NewProc("SendMessageW")
)

func TestWindowsConsentDialogClick(t *testing.T) {
	if os.Getenv("DESKPEER_CONSENT_E2E") != "1" {
		t.Skip("set DESKPEER_CONSENT_E2E=1 to exercise the native approval dialog")
	}
	caption, err := syscall.UTF16PtrFromString("DeskPeer session request")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		command uintptr
		want    bool
	}{
		{name: "yes", command: uintptr(idYes), want: true},
		{name: "no", command: uintptr(idNo), want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clicked := make(chan bool, 1)
			go func() {
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(caption)))
					if hwnd != 0 {
						procSendMessageW.Call(hwnd, wmCommand, tc.command, 0)
						clicked <- true
						return
					}
					time.Sleep(50 * time.Millisecond)
				}
				clicked <- false
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			allowed, err := New().Ask(ctx, Request{SessionID: "e2e-session", ControllerID: "e2e-controller", TargetID: "e2e-target"})
			if err != nil {
				t.Fatal(err)
			}
			if allowed != tc.want {
				t.Fatalf("allowed = %v, want %v", allowed, tc.want)
			}
			if !<-clicked {
				t.Fatal("native approval dialog was not found")
			}
		})
	}
}
