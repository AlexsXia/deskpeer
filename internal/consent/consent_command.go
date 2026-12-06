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
	dlg := dialogTextsFor(request)
	text := promptText(request)
	var allowed bool
	var err error
	switch runtime.GOOS {
	case "darwin":
		allowed, err = askDarwin(ctx, dlg, text)
	case "linux":
		allowed, err = askLinux(ctx, dlg, text)
	default:
		return Decision{}, ErrDialogUnavailable
	}
	if err != nil {
		return Decision{}, err
	}
	return Decision{Allowed: allowed, Permissions: request.NormalizedPermissions()}.Normalized(), nil
}

func askDarwin(ctx context.Context, dlg dialogText, text string) (bool, error) {
	script := "display dialog " + appleScriptString(strings.ReplaceAll(text, "\n", " ")) +
		" with title " + appleScriptString(dlg.Caption) +
		" buttons {" + appleScriptString(dlg.Reject) + ", " + appleScriptString(dlg.Allow) + "}" +
		" default button " + appleScriptString(dlg.Reject) +
		" cancel button " + appleScriptString(dlg.Reject)
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, fmt.Errorf("macOS approval dialog: %w", err)
	}
	result := string(out)
	return strings.Contains(result, "button returned:"+dlg.Allow), nil
}

func askLinux(ctx context.Context, dlg dialogText, text string) (bool, error) {
	path, err := exec.LookPath("zenity")
	if err != nil {
		return false, ErrDialogUnavailable
	}
	cmd := exec.CommandContext(ctx, path,
		"--question",
		"--title="+dlg.Caption,
		"--text="+text,
		"--ok-label="+dlg.Allow,
		"--cancel-label="+dlg.Reject,
	)
	err = cmd.Run()
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("Linux approval dialog: %w", err)
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\"", "\\\"")
	return "\"" + value + "\""
}
