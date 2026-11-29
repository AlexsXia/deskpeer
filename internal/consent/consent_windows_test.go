//go:build windows

package consent

import (
	"context"
	"errors"
	"testing"
)

func TestWindowsPrompterRequiresAppUI(t *testing.T) {
	t.Setenv("DESKPEER_AUTO_APPROVE_ATTENDED", "")
	decision, err := New().Ask(context.Background(), Request{SessionID: "session-1", ControllerID: "controller-1"})
	if decision.Allowed {
		t.Fatal("Windows prompter allowed without the DeskPeer UI")
	}
	if !errors.Is(err, ErrDialogUnavailable) {
		t.Fatalf("error = %v, want ErrDialogUnavailable", err)
	}
}
