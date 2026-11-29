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

func (commandPrompter) Ask(ctx context.Context, request Request) (Decision, error) {
	text := promptText(request)
	var allowed bool
	var err error
	switch runtime.GOOS {
	case "darwin":
		allowed, err = askDarwin(ctx, text)
	case "linux":
		allowed, err = askLinux(ctx, text)
	default:
		return Decision{}, ErrDialogUnavailable
	}
	if err != nil {
		return Decision{}, err
	}
	return Decision{Allowed: allowed, Permissions: request.NormalizedPermissions()}, nil
}

func askDarwin(ctx context.Context, text string) (bool, error) {
	script := "display dialog " + appleScriptString(strings.ReplaceAll(text, "\n", " ")) +
		" with title \"DeskPeer 安全确认\" buttons {\"拒绝\", \"允许本次控制\"} default button \"拒绝\" cancel button \"拒绝\" giving up after 30"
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
	return strings.Contains(result, "button returned:允许本次控制"), nil
}

func askLinux(ctx context.Context, text string) (bool, error) {
	path, err := exec.LookPath("zenity")
	if err != nil {
		return false, ErrDialogUnavailable
	}
	cmd := exec.CommandContext(ctx, path,
		"--question",
		"--title=DeskPeer 安全确认",
		"--text="+text,
		"--timeout=30",
		"--ok-label=允许本次控制",
		"--cancel-label=拒绝",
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
