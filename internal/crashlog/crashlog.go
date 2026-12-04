// Package crashlog configures runtime/debug.SetCrashOutput so fatal Go crashes
// and runtime errors in GUI/background binaries are captured on disk.
package crashlog

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
)

const maxCrashLogBytes = 2 << 20 // 2 MiB

// DefaultPath returns the path overridden by envVar, or <UserConfigDir>/DeskPeer/<fileName>.
func DefaultPath(envVar, fileName string) string {
	if raw := strings.TrimSpace(os.Getenv(envVar)); raw != "" {
		if abs, err := filepath.Abs(raw); err == nil {
			return abs
		}
		return raw
	}
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", fileName)
}

// Install attaches runtime/debug.SetCrashOutput to path, rotating files over 2 MiB.
// If path is empty, Install is a safe no-op.
func Install(path string) (func(), error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return func() {}, nil
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0o700); err != nil {
		return func() {}, fmt.Errorf("create crashlog dir: %w", err)
	}
	if info, err := os.Stat(trimmed); err == nil && info.Size() > maxCrashLogBytes {
		_ = os.Rename(trimmed, trimmed+".prev")
	}
	f, err := os.OpenFile(trimmed, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return func() {}, fmt.Errorf("open crashlog file: %w", err)
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		_ = f.Close()
		return func() {}, fmt.Errorf("set crash output: %w", err)
	}
	return func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = f.Close()
	}, nil
}
