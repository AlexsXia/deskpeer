package consent

import (
	"context"
	"strings"
	"testing"
)

func TestPromptTextAndAutoApproval(t *testing.T) {
	text := promptText(Request{SessionID: "session-12345678", ControllerID: "controller-12345678"})
	for _, want := range []string{"允许这台设备控制本机吗？", "控制方设备", "会话标识", "查看屏幕", "剪贴板、声音和文件"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt = %q, missing %q", text, want)
		}
	}
	t.Setenv("DESKPEER_CONSENT_LANGUAGE", "en")
	english := promptText(Request{SessionID: "session-12345678", ControllerID: "controller-12345678"})
	if !strings.Contains(english, "Allow this device to control this PC?") {
		t.Fatalf("english prompt = %q", english)
	}
	t.Setenv("DESKPEER_AUTO_APPROVE_ATTENDED", "1")
	decision, err := New().Ask(context.Background(), Request{})
	if err != nil || !decision.Allowed || !decision.Permissions.Screen {
		t.Fatalf("auto approval = %#v %v", decision, err)
	}
}
