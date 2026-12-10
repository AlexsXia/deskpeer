//go:build !windows

package agentcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func unixProcessAliveFromLinuxStat(stat []byte, readErr error, killRecheck func() error) bool {
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) || errors.Is(readErr, syscall.ESRCH) {
			return false
		}
		if killRecheck != nil {
			return killRecheck() == nil
		}
		return false
	}
	if idx := strings.LastIndexByte(string(stat), ')'); idx >= 0 && idx+2 < len(stat) {
		state := stat[idx+2]
		if state == 'Z' || state == 'X' {
			return false
		}
	}
	return true
}

func unixProcessAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	if runtime.GOOS == "linux" {
		// Inside a container without an init reaper, a terminated grandchild
		// becomes a zombie ('Z'/'X') for which kill(pid, 0) still returns 0.
		// If init reaps the zombie between kill(pid, 0) and ReadFile, ReadFile
		// returns os.ErrNotExist and must be treated as dead, not alive.
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		return unixProcessAliveFromLinuxStat(stat, err, func() error {
			return syscall.Kill(pid, 0)
		})
	}
	return true
}

func TestAgentRunnerZeroShellInjectionAndProcessGroupCancel(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()
	pwnFile := filepath.Join(workDir, "pwned")
	argvLog := filepath.Join(workDir, "argv.txt")
	childPIDFile := filepath.Join(workDir, "child.pid")

	// 1. Mock CLI verifying verbatim single-argv prompt delivery without shell expansion.
	echoScript := filepath.Join(binDir, "mock-agy")
	scriptBody := fmt.Sprintf(`#!/bin/sh
: > %q
for arg in "$@"; do
  printf 'ARG:%%s\n' "$arg" >> %q
done
printf '{"type":"init","conversation_id":"mock-conv-1","model":"mock-1"}\n'
printf '{"type":"text_delta","text":"ok"}\n'
printf '{"type":"turn_done","conversation_id":"mock-conv-1"}\n'
`, argvLog, argvLog)
	if err := os.WriteFile(echoScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatal(err)
	}

	runner := NewRunner()
	defer runner.Close()

	maliciousPrompt := fmt.Sprintf("hello; touch %s && $(touch %s) `touch %s` 'quoted' \"double\"", pwnFile, pwnFile, pwnFile)
	agent := DetectedAgent{
		ID:             KindAgy,
		Name:           "Mock Agy",
		Kind:           KindAgy,
		BinaryPath:     echoScript,
		Available:      true,
		Enabled:        true,
		SupportsStream: true,
		SupportsPTY:    true,
	}

	var mu sync.Mutex
	var events []protocol.AgentStreamEvent
	res, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:        "run-inject",
		Agent:        agent,
		Cwd:          workDir,
		AllowedRoots: []string{workDir},
		Prompt:       maliciousPrompt,
		OnEvent: func(ev protocol.AgentStreamEvent) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("RunStream: %v", err)
	}
	if res.ConversationID != "mock-conv-1" || res.ExitCode != 0 {
		t.Fatalf("unexpected run result: %+v", res)
	}
	if _, statErr := os.Stat(pwnFile); statErr == nil {
		t.Fatal("CRITICAL: shell injection executed and created pwned file")
	}
	rawArgv, err := os.ReadFile(argvLog)
	if err != nil {
		t.Fatalf("read argv log: %v", err)
	}
	if !strings.Contains(string(rawArgv), "ARG:--prompt="+maliciousPrompt+"\n") {
		t.Fatalf("prompt was not passed verbatim as single option-bound argv element:\n%s", string(rawArgv))
	}

	// 2. Process-group cancellation test: spawns grandchild sleep 30, ignores SIGINT to verify SIGTERM/SIGKILL escalation.
	hangScript := filepath.Join(binDir, "mock-hang")
	hangBody := fmt.Sprintf(`#!/bin/sh
trap '' INT
sleep 30 &
echo $! > %q
printf '{"type":"init","conversation_id":"hang-1"}\n'
printf '{"type":"text_delta","text":"working..."}\n'
wait
`, childPIDFile)
	if err := os.WriteFile(hangScript, []byte(hangBody), 0o755); err != nil {
		t.Fatal(err)
	}

	hangAgent := agent
	hangAgent.BinaryPath = hangScript
	startedCh := make(chan struct{}, 1)
	doneCh := make(chan StreamRunResult, 1)
	errCh := make(chan error, 1)

	go func() {
		r, runErr := runner.RunStream(context.Background(), StreamRunRequest{
			RunID:        "run-cancel",
			Agent:        hangAgent,
			Cwd:          workDir,
			AllowedRoots: []string{workDir},
			Prompt:       "long task",
			OnEvent: func(ev protocol.AgentStreamEvent) {
				if ev.Kind == protocol.AgentEventTextDelta {
					select {
					case startedCh <- struct{}{}:
					default:
					}
				}
			},
		})
		if runErr != nil {
			errCh <- runErr
			return
		}
		doneCh <- r
	}()

	select {
	case <-startedCh:
	case err := <-errCh:
		t.Fatalf("hang run failed early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for mock hang CLI output")
	}

	if !runner.Cancel("run-cancel") {
		t.Fatal("Cancel(run-cancel) returned false")
	}

	select {
	case r := <-doneCh:
		if !r.Cancelled {
			t.Fatalf("expected Cancelled=true, got %+v", r)
		}
	case err := <-errCh:
		t.Fatalf("RunStream returned err on cancel: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for process group cancellation")
	}

	// Verify grandchild process in the same process group was also killed.
	if pidBytes, err := os.ReadFile(childPIDFile); err == nil {
		if childPID, pErr := strconv.Atoi(strings.TrimSpace(string(pidBytes))); pErr == nil && childPID > 0 {
			alive := true
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				if !unixProcessAlive(childPID) {
					alive = false
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			if alive && unixProcessAlive(childPID) {
				_ = syscall.Kill(childPID, syscall.SIGKILL)
				t.Fatalf("grandchild pid %d survived process-group cancel", childPID)
			}
		}
	}

	// 3. Bounded stderr reporting on non-zero exit.
	failScript := filepath.Join(binDir, "mock-fail")
	failBody := `#!/bin/sh
printf 'auth expired: please login again\n' >&2
exit 7
`
	if err := os.WriteFile(failScript, []byte(failBody), 0o755); err != nil {
		t.Fatal(err)
	}
	failAgent := agent
	failAgent.BinaryPath = failScript
	var failEvents []protocol.AgentStreamEvent
	failRes, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:        "run-fail",
		Agent:        failAgent,
		Cwd:          workDir,
		AllowedRoots: []string{workDir},
		Prompt:       "fail please",
		OnEvent: func(ev protocol.AgentStreamEvent) {
			failEvents = append(failEvents, ev)
		},
	})
	if err != nil {
		t.Fatalf("RunStream fail script error: %v", err)
	}
	if failRes.ExitCode != 7 {
		t.Fatalf("ExitCode = %d, want 7", failRes.ExitCode)
	}
	sawErrEvent := false
	for _, ev := range failEvents {
		if ev.Kind == protocol.AgentEventError && strings.Contains(ev.Error, "auth expired") {
			sawErrEvent = true
		}
	}
	if !sawErrEvent {
		t.Fatalf("expected stderr error event, got %+v", failEvents)
	}

	// 4. Restricted PTY executes whitelisted agent directly without falling back to a shell.
	ptyScript := filepath.Join(binDir, "mock-pty")
	ptyBody := `#!/bin/sh
printf 'PTY_ARGS=%s\n' "$*"
read input
printf 'PTY_GOT=%s\n' "$input"
exit 0
`
	if err := os.WriteFile(ptyScript, []byte(ptyBody), 0o755); err != nil {
		t.Fatal(err)
	}
	ptyAgent := agent
	ptyAgent.BinaryPath = ptyScript
	sess, err := runner.OpenPTY(PTYOpenRequest{
		Agent:          ptyAgent,
		Cwd:            workDir,
		AllowedRoots:   []string{workDir},
		ConversationID: "conv-pty-1",
		Cols:           90,
		Rows:           28,
	})
	if err != nil {
		t.Fatalf("OpenPTY: %v", err)
	}
	if err := runner.ResizePTY(100, 32); err != nil {
		t.Fatalf("ResizePTY: %v", err)
	}
	if err := runner.WritePTY([]byte("hello-from-pty\n")); err != nil {
		t.Fatalf("WritePTY: %v", err)
	}
	outBytes, _ := io.ReadAll(sess)
	code, _ := sess.Wait()
	_ = runner.ClosePTY()
	if code != 0 {
		t.Fatalf("PTY exit code = %d, want 0", code)
	}
	if !strings.Contains(string(outBytes), "--conversation conv-pty-1") || !strings.Contains(string(outBytes), "PTY_GOT=hello-from-pty") {
		t.Fatalf("unexpected PTY output:\n%s", string(outBytes))
	}
}

func TestRunnerOpenPTYAndRunStreamMutualExclusionAndStalePTYClear(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()
	script := filepath.Join(binDir, "mock-dual")
	body := `#!/bin/sh
case "$1" in
  -p|--prompt=*)
    printf '{"type":"text_delta","text":"running"}\n'
    sleep 0.2
    printf '{"type":"turn_done"}\n'
    exit 0
    ;;
esac
printf 'PTY_UP\n'
sleep 5
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	ag := DetectedAgent{
		ID:             KindAgy,
		Name:           "Mock Dual",
		Kind:           KindAgy,
		BinaryPath:     script,
		Available:      true,
		Enabled:        true,
		SupportsStream: true,
		SupportsPTY:    true,
	}

	runner := NewRunner()
	defer runner.Close()

	// Verify ClearPTYIf returns false for superseded PTY (prevents stale pty_exit).
	sess1, err := runner.OpenPTY(PTYOpenRequest{Agent: ag, Cwd: workDir, AllowedRoots: []string{workDir}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("OpenPTY #1: %v", err)
	}
	sess2, err := runner.OpenPTY(PTYOpenRequest{Agent: ag, Cwd: workDir, AllowedRoots: []string{workDir}, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("OpenPTY #2: %v", err)
	}
	if runner.IsActivePTY(sess1) {
		t.Fatal("superseded PTY #1 must not be active")
	}
	if runner.ClearPTYIf(sess1) {
		t.Fatal("ClearPTYIf(sess1) returned true for superseded PTY")
	}
	if !runner.IsActivePTY(sess2) {
		t.Fatal("PTY #2 should remain active after superseded ClearPTYIf(sess1)")
	}
	if !runner.ClearPTYIf(sess2) {
		t.Fatal("ClearPTYIf(sess2) returned false for active PTY")
	}
	_ = sess2.Close()

	// Hammer concurrent RunStream and OpenPTY to prove strict mutual exclusion under -race.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			_, _ = runner.RunStream(context.Background(), StreamRunRequest{
				RunID:        fmt.Sprintf("r-%d", idx),
				Agent:        ag,
				Cwd:          workDir,
				AllowedRoots: []string{workDir},
				Prompt:       "work",
			})
		}(i)
		go func() {
			defer wg.Done()
			if s, err := runner.OpenPTY(PTYOpenRequest{Agent: ag, Cwd: workDir, AllowedRoots: []string{workDir}, Cols: 80, Rows: 24}); err == nil {
				// While PTY is active, activeRun MUST be nil.
				runner.mu.Lock()
				bothActive := runner.ptySess == s && runner.activeRun != nil
				runner.mu.Unlock()
				if bothActive {
					t.Errorf("mutual exclusion violated: both activeRun and ptySess running concurrently")
				}
				time.Sleep(30 * time.Millisecond)
				_ = runner.ClosePTY()
			}
		}()
	}
	wg.Wait()
}

// TestAgentRunnerRapidExitNeverTruncatesStdout guards against the Go os/exec
// StdoutPipe + concurrent Wait FD-close truncation bug across 30 rapid-exit
// runs emitting large stdout + a final turn_done token marker.
func TestAgentRunnerRapidExitNeverTruncatesStdout(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()
	fastScript := filepath.Join(binDir, "mock-fast-large")
	body := `#!/bin/sh
printf '{"type":"init","conversation_id":"conv-fast"}\n'
BIG=$(awk 'BEGIN{for(i=0;i<6000;i++) printf "abcdefghij"}')
printf '{"type":"text_delta","text":"%s|FINAL_MARKER"}\n' "$BIG"
printf '{"type":"turn_done","conversation_id":"conv-fast","usage":{"input_tokens":42,"output_tokens":99}}\n'
`
	if err := os.WriteFile(fastScript, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	ag := DetectedAgent{
		ID:             KindAgy,
		Name:           "Fast Mock",
		Kind:           KindAgy,
		BinaryPath:     fastScript,
		Available:      true,
		Enabled:        true,
		SupportsStream: true,
		SupportsPTY:    true,
	}

	runner := NewRunner()
	defer runner.Close()

	for i := 0; i < 30; i++ {
		var text strings.Builder
		var doneEv *protocol.AgentStreamEvent
		res, err := runner.RunStream(context.Background(), StreamRunRequest{
			RunID:        fmt.Sprintf("fast-%d", i),
			Agent:        ag,
			Cwd:          workDir,
			AllowedRoots: []string{workDir},
			Prompt:       "go",
			OnEvent: func(ev protocol.AgentStreamEvent) {
				switch ev.Kind {
				case protocol.AgentEventTextDelta:
					text.WriteString(ev.Text)
				case protocol.AgentEventTurnDone:
					copied := ev
					doneEv = &copied
				}
			},
		})
		if err != nil {
			t.Fatalf("iter %d RunStream: %v", i, err)
		}
		if res.ExitCode != 0 || res.ConversationID != "conv-fast" {
			t.Fatalf("iter %d unexpected result: %+v", i, res)
		}
		if !strings.HasSuffix(text.String(), "|FINAL_MARKER") || len(text.String()) != 60000+len("|FINAL_MARKER") {
			t.Fatalf("iter %d stdout truncated: len=%d suffix=%q", i, len(text.String()), text.String()[max(0, len(text.String())-30):])
		}
		if doneEv == nil || doneEv.InputTokens != 42 || doneEv.OutputTokens != 99 {
			t.Fatalf("iter %d missing or synthesized turn_done (stdout truncated before turn_done): %+v", i, doneEv)
		}
	}
}

// TestAgentRunnerDetachedGrandchildDoesNotWedgeCancel verifies P2-16: if a CLI
// exits (or is cancelled) while a detached child still holds stdout/stderr FDs
// open, RunStream drains within the grace window and releases r.activeRun.
func TestAgentRunnerDetachedGrandchildDoesNotWedgeCancel(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()
	pidFile := filepath.Join(workDir, "detached.pid")
	script := filepath.Join(binDir, "mock-detach")
	// Use perl/python3 setsid if available, or background sleep inheriting stdout
	// in its own subshell while parent exits cleanly after emitting text.
	body := fmt.Sprintf(`#!/bin/sh
if command -v python3 >/dev/null 2>&1; then
  python3 -c 'import os,sys,time; pid=os.fork();
if pid==0:
  os.setsid()
  open(sys.argv[1],"w").write(str(os.getpid()))
  time.sleep(20)
' %q
else
  (sleep 20 &)
fi
printf '{"type":"init","conversation_id":"conv-det"}\n'
printf '{"type":"text_delta","text":"parent-done"}\n'
sleep 10
`, pidFile)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}()

	ag := DetectedAgent{
		ID: KindAgy, Name: "Detach Mock", Kind: KindAgy, BinaryPath: script,
		Available: true, Enabled: true, SupportsStream: true, SupportsPTY: true,
	}
	runner := NewRunner()
	defer runner.Close()

	gotOut := make(chan struct{}, 1)
	doneCh := make(chan StreamRunResult, 1)
	go func() {
		r, err := runner.RunStream(context.Background(), StreamRunRequest{
			RunID:        "run-detach",
			Agent:        ag,
			Cwd:          workDir,
			AllowedRoots: []string{workDir},
			Prompt:       "detach",
			OnEvent: func(ev protocol.AgentStreamEvent) {
				if ev.Kind == protocol.AgentEventTextDelta {
					select {
					case gotOut <- struct{}{}:
					default:
					}
				}
			},
		})
		if err != nil {
			t.Errorf("RunStream: %v", err)
		}
		doneCh <- r
	}()

	select {
	case <-gotOut:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for detached mock output")
	}
	if !runner.Cancel("run-detach") {
		t.Fatal("Cancel returned false")
	}
	select {
	case res := <-doneCh:
		if !res.Cancelled {
			t.Fatalf("expected Cancelled=true, got %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunStream wedged indefinitely due to detached grandchild holding stdout FD")
	}
}

func TestProbeVersionDirectEnrichesPATHForEnvNodeShebang(t *testing.T) {
	fakeHome := t.TempDir()
	nodeBinDir := filepath.Join(fakeHome, ".nvm", "versions", "node", "v22.15.1", "bin")
	if err := os.MkdirAll(nodeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Fake interpreter living ONLY under fakeHome/.nvm/... (NOT in minimal GUI PATH
	// and guaranteed not to collide with system /usr/local/bin/node).
	fakeNode := filepath.Join(nodeBinDir, "deskpeer-fake-node")
	if err := os.WriteFile(fakeNode, []byte("#!/bin/sh\necho 'codex-cli 0.48.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cliDir := t.TempDir()
	fakeCLI := filepath.Join(cliDir, "codex")
	if err := os.WriteFile(fakeCLI, []byte("#!/usr/bin/env deskpeer-fake-node\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate macOS Finder/Dock GUI launch with minimal PATH lacking node.
	t.Setenv("HOME", fakeHome)
	t.Setenv("PATH", "/usr/bin:/bin")

	ver, ok := probeVersionDirect(context.Background(), fakeCLI, []string{"--version"})
	if !ok || ver != "codex-cli 0.48.0" {
		t.Fatalf("probeVersionDirect with minimal GUI PATH failed: ver=%q ok=%v", ver, ok)
	}

	// Also verify broken binary returns sanitized failure reason and ok=false.
	brokenCLI := filepath.Join(cliDir, "broken-codex")
	brokenScript := `#!/bin/sh
cat >&2 <<'EOF'
file:///usr/local/lib/node_modules/@openai/codex/bin/codex.js:108
  throw new Error(
        ^

Error: Missing optional dependency @openai/codex-darwin-arm64.
    at findCodexExecutable (file:///usr/local/lib/node_modules/@openai/codex/bin/codex.js:108:9)
Node.js v22.15.1
EOF
exit 1
`
	if err := os.WriteFile(brokenCLI, []byte(brokenScript), 0o755); err != nil {
		t.Fatal(err)
	}
	reason, ok := probeVersionDirect(context.Background(), brokenCLI, []string{"--version"})
	if ok {
		t.Fatalf("expected broken CLI probe to fail, got ok=true ver=%q", reason)
	}
	if !strings.Contains(reason, "Missing optional dependency @openai/codex-darwin-arm64") {
		t.Fatalf("expected sanitized error message, got %q", reason)
	}
	if strings.Contains(reason, "at findCodexExecutable") {
		t.Fatalf("reason leaked raw stack frame: %q", reason)
	}
}

func TestRunnerAndProbeStripDeskPeerAndClaudeEnvVars(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()
	t.Setenv("DESKPEER_PASSWORD", "super-secret-pw")
	t.Setenv("DESKPEER_SESSION_PATH", "/tmp/deskpeer-secret-session.json")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")

	envScript := filepath.Join(binDir, "mock-env")
	body := `#!/bin/sh
printf 'PW=%s|SP=%s|CC=%s|EP=%s\n' "$DESKPEER_PASSWORD" "$DESKPEER_SESSION_PATH" "$CLAUDECODE" "$CLAUDE_CODE_ENTRYPOINT"
`
	if err := os.WriteFile(envScript, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. probeVersionDirectWithDirs strips sensitive env vars.
	ver, ok := probeVersionDirectWithDirs(context.Background(), envScript, []string{"--version"}, nil)
	if !ok || ver != "PW=|SP=|CC=|EP=" {
		t.Fatalf("probeVersionDirectWithDirs leaked env: ver=%q ok=%v", ver, ok)
	}

	// 2. RunStream strips sensitive env vars.
	runner := NewRunner()
	defer runner.Close()
	agent := DetectedAgent{
		ID:             KindAgy,
		Kind:           KindAgy,
		BinaryPath:     envScript,
		Available:      true,
		Enabled:        true,
		SupportsStream: true,
		SupportsPTY:    true,
	}
	var out strings.Builder
	res, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:        "run-env",
		Agent:        agent,
		Cwd:          workDir,
		AllowedRoots: []string{workDir},
		Prompt:       "check env",
		OnEvent: func(ev protocol.AgentStreamEvent) {
			if ev.Kind == protocol.AgentEventTextDelta {
				out.WriteString(ev.Text)
			}
		},
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("RunStream env check failed: res=%+v err=%v", res, err)
	}
	if !strings.Contains(out.String(), "PW=|SP=|CC=|EP=") {
		t.Fatalf("RunStream leaked sensitive env vars: %q", out.String())
	}
}

func TestRunnerConfirmedConversationIDAndOnPTYClosedAndPIDGuard(t *testing.T) {
	workDir := t.TempDir()
	binDir := t.TempDir()

	// 1. Failed run with pre-seeded conversation_id that CLI never emitted must NOT confirm it.
	failScript := filepath.Join(binDir, "fail-no-id")
	if err := os.WriteFile(failScript, []byte("#!/bin/sh\necho bad >&2\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := NewRunner()
	defer runner.Close()
	baseAgent := DetectedAgent{
		ID:             KindAgy,
		Kind:           KindAgy,
		BinaryPath:     failScript,
		Available:      true,
		Enabled:        true,
		SupportsStream: true,
		SupportsPTY:    true,
	}

	var failDoneEv *protocol.AgentStreamEvent
	res, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:          "run-fail-unconfirmed",
		Agent:          baseAgent,
		Cwd:            workDir,
		AllowedRoots:   []string{workDir},
		Prompt:         "hello",
		ConversationID: "bogus-requested-id",
		OnEvent: func(ev protocol.AgentStreamEvent) {
			if ev.Kind == protocol.AgentEventTurnDone {
				cp := ev
				failDoneEv = &cp
			}
		},
	})
	if err != nil {
		t.Fatalf("RunStream fail: %v", err)
	}
	if res.ConfirmedConversationID || res.ConversationID != "" {
		t.Fatalf("failed unconfirmed run must clear ConversationID, got %+v", res)
	}
	if failDoneEv == nil || failDoneEv.ConversationID != "" {
		t.Fatalf("synthesized turn_done on failed unconfirmed run leaked ConversationID: %+v", failDoneEv)
	}

	// 2. Clean exit-0 run with pre-seeded conversation_id confirms it even if CLI emits plain text.
	okScript := filepath.Join(binDir, "ok-plain")
	if err := os.WriteFile(okScript, []byte("#!/bin/sh\necho done\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	okAgent := baseAgent
	okAgent.BinaryPath = okScript
	okRes, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:          "run-ok-seeded",
		Agent:          okAgent,
		Cwd:            workDir,
		AllowedRoots:   []string{workDir},
		Prompt:         "continue",
		ConversationID: "valid-existing-conv",
	})
	if err != nil {
		t.Fatalf("RunStream ok: %v", err)
	}
	if !okRes.ConfirmedConversationID || okRes.ConversationID != "valid-existing-conv" {
		t.Fatalf("clean exit-0 run should confirm ConversationID, got %+v", okRes)
	}

	// 3. OnPTYClosed fires ONLY when RunStream passes pre-flight validation and tears down oldPTY.
	sleepScript := filepath.Join(binDir, "mock-pty-sleep")
	if err := os.WriteFile(sleepScript, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ptyAgent := baseAgent
	ptyAgent.BinaryPath = sleepScript
	sess, err := runner.OpenPTY(PTYOpenRequest{
		Agent:        ptyAgent,
		Cwd:          workDir,
		AllowedRoots: []string{workDir},
		Cols:         80,
		Rows:         24,
	})
	if err != nil {
		t.Fatalf("OpenPTY: %v", err)
	}
	if !runner.IsActivePTY(sess) {
		t.Fatal("expected IsActivePTY(sess) == true after OpenPTY")
	}

	ptyClosedCalls := 0
	// Pre-flight failure (invalid workspace) must NOT close PTY or invoke OnPTYClosed.
	if _, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:        "run-bad-cwd",
		Agent:        okAgent,
		Cwd:          "/definitely-not-allowed-root",
		AllowedRoots: []string{workDir},
		Prompt:       "hi",
		OnPTYClosed:  func() { ptyClosedCalls++ },
	}); err == nil {
		t.Fatal("expected invalid workspace pre-flight error")
	}
	if ptyClosedCalls != 0 || !runner.IsActivePTY(sess) {
		t.Fatalf("pre-flight failure unexpectedly closed PTY: calls=%d active=%v", ptyClosedCalls, runner.IsActivePTY(sess))
	}

	// Valid RunStream closes oldPTY and invokes OnPTYClosed once.
	if _, err := runner.RunStream(context.Background(), StreamRunRequest{
		RunID:        "run-replaces-pty",
		Agent:        okAgent,
		Cwd:          workDir,
		AllowedRoots: []string{workDir},
		Prompt:       "hi",
		OnPTYClosed:  func() { ptyClosedCalls++ },
	}); err != nil {
		t.Fatalf("RunStream replacing PTY: %v", err)
	}
	if ptyClosedCalls != 1 || runner.IsActivePTY(sess) {
		t.Fatalf("expected OnPTYClosed called once and IsActivePTY=false, got calls=%d active=%v", ptyClosedCalls, runner.IsActivePTY(sess))
	}

	// 4. S-1: unixStreamProcess.Terminate() after process has already exited is a safe no-op.
	proc, err := startStreamProcess(okScript, nil, workDir, enrichedEnv())
	if err != nil {
		t.Fatalf("startStreamProcess: %v", err)
	}
	if code, wErr := proc.Wait(); wErr != nil || code != 0 {
		t.Fatalf("Wait() = (%d, %v), want (0, nil)", code, wErr)
	}
	usp := proc.(*unixStreamProcess)
	if !usp.hasExited() {
		t.Fatal("expected hasExited() == true after Wait()")
	}
	// Must return immediately without signaling a reaped PID/PGID.
	usp.Terminate()
}

func TestUnixProcessAliveFromLinuxStatHandlesReapTOCTOU(t *testing.T) {
	// Zombie reaped between kill(pid, 0) and ReadFile("/proc/<pid>/stat") returns ENOENT.
	if unixProcessAliveFromLinuxStat(nil, os.ErrNotExist, func() error { return syscall.ESRCH }) {
		t.Fatal("reaped process returning os.ErrNotExist from /proc/<pid>/stat must be treated as dead")
	}
	if unixProcessAliveFromLinuxStat([]byte("5332 (sleep) Z 1 5330 5330 0 -1 4194304 0 0 0 0\n"), nil, nil) {
		t.Fatal("zombie state 'Z' must be treated as dead")
	}
	if unixProcessAliveFromLinuxStat([]byte("5332 (mock (hang)) X 1 5330 5330 0 -1 4194304 0 0 0 0\n"), nil, nil) {
		t.Fatal("dead state 'X' with nested parentheses in comm must be treated as dead")
	}
	if !unixProcessAliveFromLinuxStat([]byte("5332 (sleep) S 1 5330 5330 0 -1 4194304 0 0 0 0\n"), nil, nil) {
		t.Fatal("sleeping state 'S' must be treated as alive")
	}
	if !unixProcessAliveFromLinuxStat(nil, os.ErrPermission, func() error { return nil }) {
		t.Fatal("non-ENOENT /proc read error should fall back to kill(pid, 0)")
	}
}
