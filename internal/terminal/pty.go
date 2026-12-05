package terminal

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"

	"syngnat.top/deskpeer/internal/protocol"
)

var ErrUnsupported = errors.New("interactive PTY terminal is unsupported on this operating system")

type Options struct {
	Shell string
	Dir   string
	Cols  int
	Rows  int
	Env   []string
}

type Session struct {
	shell     string
	master    *os.File
	cmd       *exec.Cmd
	mu        sync.Mutex
	closed    bool
	waitDone  chan struct{}
	exitCode  int
	waitErr   error
	closeHook func()
}

func (s *Session) startReaper() {
	s.waitDone = make(chan struct{})
	if s.cmd == nil {
		close(s.waitDone)
		return
	}
	go func() {
		defer close(s.waitDone)
		err := s.cmd.Wait()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				s.exitCode = exitErr.ExitCode()
				return
			}
			s.waitErr = err
			s.exitCode = -1
		}
	}()
}

func (s *Session) Shell() string {
	if s == nil {
		return ""
	}
	return s.shell
}

func (s *Session) Read(p []byte) (int, error) {
	if s == nil || s.master == nil {
		return 0, os.ErrClosed
	}
	return s.master.Read(p)
}

func (s *Session) Write(p []byte) (int, error) {
	if s == nil || s.master == nil {
		return 0, os.ErrClosed
	}
	return s.master.Write(p)
}

func (s *Session) Wait() (int, error) {
	if s == nil || s.waitDone == nil {
		return 0, nil
	}
	<-s.waitDone
	return s.exitCode, s.waitErr
}

func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	hook := s.closeHook
	var closeErr error
	if s.master != nil {
		closeErr = s.master.Close()
	}
	s.mu.Unlock()

	if hook != nil {
		hook()
	}
	return closeErr
}

// ResolveShell picks the user's preferred interactive shell, falling back to
// /bin/bash and /bin/sh.
func ResolveShell(explicit string) string {
	candidates := []string{
		strings.TrimSpace(explicit),
		strings.TrimSpace(os.Getenv("DESKPEER_SHELL")),
		strings.TrimSpace(os.Getenv("SHELL")),
		"/bin/bash",
		"/usr/bin/bash",
		"/bin/zsh",
		"/bin/sh",
	}
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	return "/bin/sh"
}

func buildTerminalEnv(extra []string) []string {
	base := os.Environ()
	merged := make([]string, 0, len(base)+len(extra)+4)
	hasTerm := false
	hasColorTerm := false
	hasLang := false
	for _, kv := range base {
		switch {
		case strings.HasPrefix(kv, "TERM="):
			hasTerm = true
			merged = append(merged, "TERM=xterm-256color")
		case strings.HasPrefix(kv, "COLORTERM="):
			hasColorTerm = true
			merged = append(merged, kv)
		case strings.HasPrefix(kv, "LANG="):
			hasLang = true
			merged = append(merged, kv)
		default:
			merged = append(merged, kv)
		}
	}
	if !hasTerm {
		merged = append(merged, "TERM=xterm-256color")
	}
	if !hasColorTerm {
		merged = append(merged, "COLORTERM=truecolor")
	}
	if !hasLang {
		merged = append(merged, "LANG=C.UTF-8")
	}
	merged = append(merged, extra...)
	return merged
}

func normalizeOptions(opts Options) (string, string, int, int, []string) {
	cols, rows := protocol.ClampTerminalSize(opts.Cols, opts.Rows)
	shell := ResolveShell(opts.Shell)
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			dir = home
		}
	}
	return shell, dir, cols, rows, buildTerminalEnv(opts.Env)
}
