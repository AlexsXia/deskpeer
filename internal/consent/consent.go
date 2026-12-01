package consent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

const PromptTimeout = 30 * time.Second

var ErrDialogUnavailable = errors.New("local approval dialog is unavailable")

type Decision struct {
	Allowed         bool
	Permissions     protocol.Permissions
	TrustController bool
}

func (d Decision) Normalized() Decision {
	if !d.Allowed {
		d.Permissions = protocol.Permissions{}
		return d
	}
	d.Permissions = d.Permissions.OrAllWhenEmpty()
	return d
}

type Request struct {
	SessionID             string
	ControllerID          string
	ControllerName        string
	ControllerOS          string
	ControllerEmail       string
	ControllerFingerprint string
	TransportHint         string
	TargetID              string
	Permissions           protocol.Permissions
}

func (r Request) NormalizedPermissions() protocol.Permissions {
	return r.Permissions.OrAllWhenEmpty()
}

type Prompter interface {
	Ask(ctx context.Context, request Request) (Decision, error)
}

type dialogText struct {
	Caption          string
	Heading          string
	Subheading       string
	Question         string
	Body             string
	DeviceLabel      string
	SessionLabel     string
	PermissionTitle  string
	PermissionScreen string
	PermissionInput  string
	PermissionOther  string
	Countdown        string
	Reject           string
	Allow            string
	Unknown          string
}

var chineseDialogText = dialogText{
	Caption:          "DeskPeer 安全确认",
	Heading:          "远程控制请求",
	Subheading:       "来自另一台 DeskPeer 设备",
	Question:         "允许这台设备控制本机吗？",
	Body:             "只在你本人发起连接时允许。同意后，对方可以实时查看屏幕并操作鼠标、键盘。",
	DeviceLabel:      "控制方设备",
	SessionLabel:     "会话标识",
	PermissionTitle:  "允许范围",
	PermissionScreen: "查看屏幕",
	PermissionInput:  "使用鼠标与键盘",
	PermissionOther:  "剪贴板、声音和文件（如已开启）",
	Countdown:        "%d 秒后自动拒绝",
	Reject:           "拒绝",
	Allow:            "允许本次控制",
	Unknown:          "未知",
}

var englishDialogText = dialogText{
	Caption:          "DeskPeer security check",
	Heading:          "Remote control request",
	Subheading:       "From another DeskPeer device",
	Question:         "Allow this device to control this PC?",
	Body:             "Allow only if you initiated this connection. The controller will be able to view this screen and use the mouse and keyboard.",
	DeviceLabel:      "Controller",
	SessionLabel:     "Session",
	PermissionTitle:  "Allowed scope",
	PermissionScreen: "View the screen",
	PermissionInput:  "Use the mouse and keyboard",
	PermissionOther:  "Clipboard, audio, and files (when enabled)",
	Countdown:        "Automatically declines in %d seconds",
	Reject:           "Decline",
	Allow:            "Allow this session",
	Unknown:          "unknown",
}

func New() Prompter {
	if envFlag("DESKPEER_AUTO_APPROVE_ATTENDED") {
		return autoPrompter{}
	}
	return newPlatformPrompter()
}

type autoPrompter struct{}

func (autoPrompter) Ask(ctx context.Context, request Request) (Decision, error) {
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	return Decision{Allowed: true, Permissions: request.NormalizedPermissions()}, nil
}

func dialogTexts() dialogText {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DESKPEER_CONSENT_LANGUAGE"))) {
	case "en", "en-us", "en-gb", "english":
		return englishDialogText
	default:
		return chineseDialogText
	}
}

func promptText(request Request) string {
	text := dialogTexts()
	return fmt.Sprintf("%s\n\n%s: %s\n%s: %s\n\n%s\n\n%s\n• %s\n• %s\n• %s", text.Question, text.DeviceLabel, shortID(request.ControllerID, text.Unknown), text.SessionLabel, shortID(request.SessionID, text.Unknown), text.Body, text.PermissionTitle, text.PermissionScreen, text.PermissionInput, text.PermissionOther)
}

func shortID(value, unknown string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return unknown
	}
	if len(value) <= 8 {
		return value
	}
	return value[:8] + "…"
}

func envFlag(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
