package consent

import (
	"context"
	"strings"
	"testing"
)

func TestPromptTextAndAutoApproval(t *testing.T) {
	text := promptText(Request{SessionID: "session-12345678", ControllerID: "controller-12345678"})
	if !strings.Contains(text, "session-") || !strings.Contains(text, "controller") {
		t.Fatalf("prompt = %q", text)
	}
	t.Setenv("DESKPEER_AUTO_APPROVE_ATTENDED", "1")
	allowed, err := New().Ask(context.Background(), Request{})
	if err != nil || !allowed {
		t.Fatalf("auto approval = %v %v", allowed, err)
	}
}
