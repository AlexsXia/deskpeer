//go:build !windows

package consent

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type commandPrompter struct{}

func newPlatformPrompter() Prompter { return commandPrompter{} }

func (commandPrompter) Ask(ctx context.Context, request Request) (bool, error) {
	text := promptText(request)
	switch runtime.GOOS {
	case "darwin":
		return askDarwin(ctx, text)
	case "linux":
		return askLinux(ctx, text)
	default:
		return false, ErrDialogUnavailable
	}
}

func askDarwin(ctx context.Context, text string) (bool, error) {
	script := "display dialog " + appleScriptString(strings.ReplaceAll(text, "\n", " ")) +
		" with title \"DeskPeer\" buttons {\"Reject\", \"Accept\"} default button \"Reject\" cancel button \"Reject\" giving up after 30"
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, fmt.Errorf("macOS approval dialog: %w", err)
	}
	result := string(out)
	if strings.Contains(result, "gave up:true") {
		return false, context.DeadlineExceeded
	}
	return strings.Contains(result, "button returned:Accept"), nil
}

func askLinux(ctx context.Context, text string) (bool, error) {
	path, err := exec.LookPath("zenity")
	if err != nil {
		return false, ErrDialogUnavailable
	}
	cmd := exec.CommandContext(ctx, path,
		"--question",
		"--title=DeskPeer",
		"--text="+text,
		"--timeout=30",
		"--ok-label=Accept",
		"--cancel-label=Reject",
	)
	err = cmd.Run()
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		switch exitErr.ExitCode() {
		case 1:
			return false, nil
		case 5:
			return false, context.DeadlineExceeded
		}
	}
	return false, fmt.Errorf("Linux approval dialog: %w", err)
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	return "\"" + value + "\""
}
