package terminal

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"syngnat.top/deskpeer/internal/protocol"
)

var (
	ErrUnsupported          = errors.New("interactive PTY terminal is unsupported on this operating system")
	ErrSystemTerminalDenied = errors.New("refusing to start interactive PTY as NT AUTHORITY\\SYSTEM without a user token")
)

type Options struct {
	Shell     string
	ShellArgs []string
	// Command executes a specific binary directly with Args instead of
	// launching an interactive login shell via ResolveShell.
	Command string
	Args    []string
	// DisableShellFallback forbids falling back to ResolveShell even when
	// Command is empty (required for strictly whitelisted Agent CLI PTYs).
	DisableShellFallback bool
	Dir                  string
	Cols                 int
	Rows                 int
	Env                  []string
	// Token is an optional Windows primary user token (windows.Token on
	// Windows) used to launch the ConPTY process via CreateProcessAsUserW
	// instead of inheriting NT AUTHORITY\SYSTEM. Ignored on non-Windows.
	Token UserToken
}

type Session struct {
	shell     string
	reader    *os.File
	writer    *os.File
	cmd       *exec.Cmd
	mu        sync.Mutex
	closed    bool
	waitDone  chan struct{}
	exitCode  int
	waitErr   error
	closeHook func()
	resizeFn  func(cols, rows int) error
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
	if s == nil || s.reader == nil {
		return 0, os.ErrClosed
	}
	return s.reader.Read(p)
}

func (s *Session) Write(p []byte) (int, error) {
	if s == nil || s.writer == nil {
		return 0, os.ErrClosed
	}
	return s.writer.Write(p)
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
	reader := s.reader
	writer := s.writer
	s.mu.Unlock()

	var closeErr error
	if reader != nil {
		closeErr = reader.Close()
	}
	if writer != nil && writer != reader {
		if err := writer.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	if hook != nil {
		hook()
	}
	return closeErr
}

// ResolveShell picks the user's preferred interactive shell, falling back to
// /bin/bash and /bin/sh on Unix or powershell.exe/cmd.exe on Windows.
func ResolveShell(explicit string) string {
	if runtime.GOOS == "windows" {
		candidates := []string{
			strings.TrimSpace(explicit),
			strings.TrimSpace(os.Getenv("DESKPEER_SHELL")),
			strings.TrimSpace(os.Getenv("COMSPEC")),
			"powershell.exe",
			"cmd.exe",
		}
		for _, cand := range candidates {
			if cand == "" {
				continue
			}
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
			if found, err := exec.LookPath(cand); err == nil && found != "" {
				return found
			}
		}
		return "cmd.exe"
	}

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
	base := SanitizeChildEnv(os.Environ())
	cleanExtra := SanitizeChildEnv(extra)
	merged := make([]string, 0, len(base)+len(cleanExtra)+4)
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
	if !hasLang && runtime.GOOS != "windows" {
		merged = append(merged, "LANG=C.UTF-8")
	}
	merged = append(merged, cleanExtra...)
	return merged
}

// resolveExecTarget determines the exact binary and argv to run.
// When opts.Command != "" or opts.DisableShellFallback is true, it NEVER
// falls back to ResolveShell.
func resolveExecTarget(opts Options) (command string, args []string, dir string, cols, rows int, env []string, err error) {
	cols, rows = protocol.ClampTerminalSize(opts.Cols, opts.Rows)
	command = strings.TrimSpace(opts.Command)
	if command != "" || opts.DisableShellFallback {
		if command == "" {
			return "", nil, "", 0, 0, nil, errors.New("terminal command is required when shell fallback is disabled")
		}
		if len(opts.Args) > 0 {
			args = append([]string(nil), opts.Args...)
		}
	} else {
		command = ResolveShell(opts.Shell)
		if len(opts.ShellArgs) > 0 {
			args = append([]string(nil), opts.ShellArgs...)
		}
	}

	dir = strings.TrimSpace(opts.Dir)
	if dir == "" && opts.Token == 0 {
		if home, herr := os.UserHomeDir(); herr == nil && home != "" {
			dir = home
		}
	}
	env = buildTerminalEnv(opts.Env)
	return command, args, dir, cols, rows, env, nil
}
