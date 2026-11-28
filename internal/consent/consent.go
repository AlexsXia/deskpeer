package consent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const PromptTimeout = 30 * time.Second

var ErrDialogUnavailable = errors.New("local approval dialog is unavailable")

type Request struct {
	SessionID    string
	ControllerID string
	TargetID     string
}

type Prompter interface {
	Ask(ctx context.Context, request Request) (bool, error)
}

func New() Prompter {
	if envFlag("DESKPEER_AUTO_APPROVE_ATTENDED") {
		return autoPrompter{}
	}
	return newPlatformPrompter()
}

type autoPrompter struct{}

func (autoPrompter) Ask(ctx context.Context, _ Request) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return true, nil
}

func promptText(request Request) string {
	return fmt.Sprintf("DeskPeer remote control request\n\nController device: %s\nSession: %s\n\nAllow this controller to view your screen and control this PC?\n\nThe safe choice is selected by default. This request expires in 30 seconds.", shortID(request.ControllerID), shortID(request.SessionID))
}

func shortID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	if len(value) <= 8 {
		return value
	}
	return value[:8]
}

func envFlag(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
