package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/hostsession"
)

func TestHandleWindowCloseExitDirectlyQuitsApp(t *testing.T) {
	quitCalls := 0
	destroyOverlayCalls := 0
	hideCalls := 0
	a := &app{
		closeToTray:          false,
		quitAppFn:            func() { quitCalls++ },
		destroyHostOverlayFn: func() { destroyOverlayCalls++ },
		hideToTrayFn:         func() { hideCalls++ },
	}

	ev := &mygo.CloseEvent{}
	a.handleWindowClose(ev)

	if ev.DefaultPrevented() {
		t.Fatal("expected close event not to be prevented in exit-directly mode")
	}
	if !a.quitting.Load() {
		t.Fatal("expected quitting to be true after exit-directly window close")
	}
	if quitCalls != 1 {
		t.Fatalf("quitAppFn calls = %d, want 1", quitCalls)
	}
	if destroyOverlayCalls != 1 {
		t.Fatalf("destroyHostOverlayFn calls = %d, want 1", destroyOverlayCalls)
	}
	if hideCalls != 0 {
		t.Fatalf("hideToTrayFn calls = %d, want 0", hideCalls)
	}
}

func TestHandleWindowCloseExitDirectlyWithHostApprovalOpenStillQuits(t *testing.T) {
	quitCalls := 0
	a := &app{
		closeToTray:      false,
		hostApprovalOpen: true,
		quitAppFn:        func() { quitCalls++ },
	}

	ev := &mygo.CloseEvent{}
	a.handleWindowClose(ev)

	if ev.DefaultPrevented() {
		t.Fatal("expected close event not to be prevented in exit-directly mode even when host approval is open")
	}
	if !a.quitting.Load() {
		t.Fatal("expected quitting to be true")
	}
	if quitCalls != 1 {
		t.Fatalf("quitAppFn calls = %d, want 1", quitCalls)
	}
}

func TestHandleWindowCloseMinimizeToTrayPreventsCloseAndKeepsRunning(t *testing.T) {
	quitCalls := 0
	hideCalls := 0
	a := &app{
		closeToTray:  true,
		quitAppFn:    func() { quitCalls++ },
		hideToTrayFn: func() { hideCalls++ },
	}

	ev := &mygo.CloseEvent{}
	a.handleWindowClose(ev)

	if !ev.DefaultPrevented() {
		t.Fatal("expected close event to be prevented in minimize-to-tray mode")
	}
	if a.quitting.Load() {
		t.Fatal("expected quitting to remain false in minimize-to-tray mode")
	}
	if quitCalls != 0 {
		t.Fatalf("quitAppFn calls = %d, want 0", quitCalls)
	}
	if hideCalls != 1 {
		t.Fatalf("hideToTrayFn calls = %d, want 1", hideCalls)
	}
}

func TestHandleWindowCloseAlreadyQuittingDoesNotReenterQuit(t *testing.T) {
	quitCalls := 0
	a := &app{
		closeToTray: false,
		quitAppFn:   func() { quitCalls++ },
	}
	a.quitting.Store(true)

	ev := &mygo.CloseEvent{}
	a.handleWindowClose(ev)

	if ev.DefaultPrevented() {
		t.Fatal("expected close event not to be prevented when already quitting")
	}
	if quitCalls != 0 {
		t.Fatalf("quitAppFn calls = %d, want 0 when already quitting", quitCalls)
	}
}

func TestApplyHostSessionStateInactiveDestroysOverlayAndGuardsQuitting(t *testing.T) {
	destroyCalls := 0
	a := &app{
		hostSessionActive:    true,
		destroyHostOverlayFn: func() { destroyCalls++ },
	}

	a.applyHostSessionState(hostsession.State{}, false)
	if destroyCalls != 1 {
		t.Fatalf("destroyHostOverlayFn calls after inactive state = %d, want 1", destroyCalls)
	}

	a.clearHostSessionUI()
	if destroyCalls != 2 {
		t.Fatalf("destroyHostOverlayFn calls after clearHostSessionUI = %d, want 2", destroyCalls)
	}

	a.quitting.Store(true)
	a.applyHostSessionState(hostsession.State{SessionID: "sess-1", StartedAt: time.Now().Unix()}, true)
	if a.hostSessionActive {
		t.Fatal("expected applyHostSessionState to ignore active state while quitting")
	}

	ran := false
	a.update(func() { ran = true })
	if ran {
		t.Fatal("expected app.update to drop callbacks while quitting")
	}
}

func TestHelperManagedAgentLifecycleProcess(t *testing.T) {
	mode := os.Getenv("DESKPEER_TEST_MANAGED_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "ignore-sigterm":
		ignoreSIGTERMInTestHelper()
		if readyFile := os.Getenv("DESKPEER_TEST_READY_FILE"); readyFile != "" {
			_ = os.WriteFile(readyFile, []byte("ready"), 0o600)
		}
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "spawn-child":
		child := exec.Command(os.Args[0], "-test.run=^TestHelperManagedAgentLifecycleProcess$")
		child.Env = append(os.Environ(), "DESKPEER_TEST_MANAGED_MODE=sleep")
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		if pidFile := os.Getenv("DESKPEER_TEST_CHILD_PID_FILE"); pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		}
		_ = child.Wait()
		os.Exit(0)
	case "spawn-child-ignore-sigterm":
		readyFile := os.Getenv("DESKPEER_TEST_READY_FILE")
		child := exec.Command(os.Args[0], "-test.run=^TestHelperManagedAgentLifecycleProcess$")
		child.Env = append(os.Environ(), "DESKPEER_TEST_MANAGED_MODE=ignore-sigterm", "DESKPEER_TEST_READY_FILE="+readyFile)
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		if pidFile := os.Getenv("DESKPEER_TEST_CHILD_PID_FILE"); pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		}
		// Simulate real deskpeer-agent behavior (signals.go): parent exits immediately on SIGTERM.
		_ = child.Wait()
		os.Exit(0)
	}
}

func startTestManagedProcess(t *testing.T, a *app, mode string, extraEnv ...string) (*exec.Cmd, chan struct{}) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperManagedAgentLifecycleProcess$")
	cmd.Env = append(os.Environ(), append([]string{"DESKPEER_TEST_MANAGED_MODE=" + mode}, extraEnv...)...)
	configureManagedAgentProcess(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	guard := attachManagedAgentProcess(cmd)
	done := make(chan struct{})
	a.managed.mu.Lock()
	a.managed.wanted = true
	a.managed.cmd = cmd
	a.managed.guard = guard
	a.managed.done = done
	a.managed.mu.Unlock()
	go a.waitManagedAgent(cmd, guard, done)
	t.Cleanup(func() {
		a.stopManagedAgentAndWait()
	})
	return cmd, done
}

func TestShutdownStopsManagedAgentWaitsForExitAndClearsGuestCode(t *testing.T) {
	dir := t.TempDir()
	guestCodePath := filepath.Join(dir, "managed-guest-code.json")
	statePath := filepath.Join(dir, "host-session.json")
	approvalPath := filepath.Join(dir, "host-approval.json")
	approvalCmdPath := filepath.Join(dir, "host-approval-cmd.json")

	t.Setenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH", guestCodePath)
	t.Setenv("DESKPEER_HOST_SESSION_PATH", statePath)
	t.Setenv("DESKPEER_HOST_APPROVAL_PATH", approvalPath)
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", approvalCmdPath)

	if err := guestcode.Save(guestCodePath, guestcode.State{
		Code:      "123456789",
		ExpiresAt: time.Now().Add(10 * time.Minute).Unix(),
		UpdatedAt: time.Now().Unix(),
	}); err != nil {
		t.Fatalf("save guest code: %v", err)
	}
	if err := os.WriteFile(statePath, []byte(`{"session_id":"s1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(approvalPath, []byte(`{"session_id":"s1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(approvalCmdPath, []byte(`{"session_id":"s1"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	destroyOverlayCalls := 0
	a := &app{
		destroyHostOverlayFn: func() { destroyOverlayCalls++ },
	}
	_, done := startTestManagedProcess(t, a, "sleep")

	a.shutdown()

	if !a.quitting.Load() {
		t.Fatal("expected quitting to be true after shutdown")
	}
	select {
	case <-done:
	default:
		t.Fatal("expected shutdown() to wait until managed agent process exited")
	}
	if destroyOverlayCalls != 1 {
		t.Fatalf("destroyHostOverlayFn calls = %d, want 1", destroyOverlayCalls)
	}
	for _, p := range []string{guestCodePath, statePath, approvalPath, approvalCmdPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed on shutdown, stat err=%v", p, err)
		}
	}

	// Idempotent second call.
	a.shutdown()
	if destroyOverlayCalls != 1 {
		t.Fatalf("expected second shutdown() to be idempotent, destroyHostOverlayFn calls = %d", destroyOverlayCalls)
	}
}

func TestStopManagedAgentTerminatesChildProcessTree(t *testing.T) {
	dir := t.TempDir()
	childPIDPath := filepath.Join(dir, "child.pid")
	t.Setenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH", filepath.Join(dir, "managed-guest-code.json"))
	t.Setenv("DESKPEER_HOST_SESSION_PATH", filepath.Join(dir, "host-session.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_PATH", filepath.Join(dir, "host-approval.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", filepath.Join(dir, "host-approval-cmd.json"))

	a := &app{}
	_, done := startTestManagedProcess(t, a, "spawn-child", "DESKPEER_TEST_CHILD_PID_FILE="+childPIDPath)

	var childPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(childPIDPath)
		if err == nil {
			if pid, parseErr := strconv.Atoi(strings.TrimSpace(string(raw))); parseErr == nil && pid > 0 {
				childPID = pid
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if childPID <= 0 {
		t.Fatal("timed out waiting for helper process to spawn child")
	}

	a.stopManagedAgentAndWait()

	select {
	case <-done:
	default:
		t.Fatal("expected parent managed process to exit after stopManagedAgentAndWait")
	}

	killDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(killDeadline) {
		if !testProcessAlive(childPID) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected child process %d to be terminated with managed agent process tree", childPID)
}

func TestStopManagedAgentEscalatesToSIGKILLWhenSIGTERMIsIgnored(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGTERM escalation is Unix-specific")
	}
	dir := t.TempDir()
	readyFile := filepath.Join(dir, "ready")
	t.Setenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH", filepath.Join(dir, "managed-guest-code.json"))
	t.Setenv("DESKPEER_HOST_SESSION_PATH", filepath.Join(dir, "host-session.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_PATH", filepath.Join(dir, "host-approval.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", filepath.Join(dir, "host-approval-cmd.json"))

	a := &app{}
	_, done := startTestManagedProcess(t, a, "ignore-sigterm", "DESKPEER_TEST_READY_FILE="+readyFile)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	a.stopManagedAgentAndWait()

	select {
	case <-done:
	default:
		t.Fatal("expected managed agent ignoring SIGTERM to be killed via SIGKILL escalation")
	}
}

func TestStopManagedAgentTerminatesChildIgnoringSIGTERMWhenParentExitsFast(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGTERM escalation is Unix-specific")
	}
	dir := t.TempDir()
	childPIDPath := filepath.Join(dir, "child.pid")
	readyFile := filepath.Join(dir, "ready")
	t.Setenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH", filepath.Join(dir, "managed-guest-code.json"))
	t.Setenv("DESKPEER_HOST_SESSION_PATH", filepath.Join(dir, "host-session.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_PATH", filepath.Join(dir, "host-approval.json"))
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", filepath.Join(dir, "host-approval-cmd.json"))

	a := &app{}
	_, done := startTestManagedProcess(
		t,
		a,
		"spawn-child-ignore-sigterm",
		"DESKPEER_TEST_CHILD_PID_FILE="+childPIDPath,
		"DESKPEER_TEST_READY_FILE="+readyFile,
	)

	var childPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(childPIDPath)
		_, readyErr := os.Stat(readyFile)
		if err == nil && readyErr == nil {
			if pid, parseErr := strconv.Atoi(strings.TrimSpace(string(raw))); parseErr == nil && pid > 0 {
				childPID = pid
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if childPID <= 0 {
		t.Fatal("timed out waiting for child process ignoring SIGTERM to become ready")
	}
	t.Cleanup(func() {
		if testProcessAlive(childPID) {
			if p, err := os.FindProcess(childPID); err == nil {
				_ = p.Kill()
			}
		}
	})

	a.stopManagedAgentAndWait()

	select {
	case <-done:
	default:
		t.Fatal("expected parent managed process to exit after stopManagedAgentAndWait")
	}

	killDeadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(killDeadline) {
		if !testProcessAlive(childPID) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected child process %d ignoring SIGTERM to be killed even when parent exited immediately on SIGTERM", childPID)
}

func TestStopManagedAgentAndWaitClearsGuestCodeWithoutActiveCmd(t *testing.T) {
	dir := t.TempDir()
	guestCodePath := filepath.Join(dir, "managed-guest-code.json")
	statePath := filepath.Join(dir, "host-session.json")
	approvalPath := filepath.Join(dir, "host-approval.json")
	approvalCmdPath := filepath.Join(dir, "host-approval-cmd.json")

	t.Setenv("DESKPEER_MANAGED_AGENT_GUEST_CODE_PATH", guestCodePath)
	t.Setenv("DESKPEER_HOST_SESSION_PATH", statePath)
	t.Setenv("DESKPEER_HOST_APPROVAL_PATH", approvalPath)
	t.Setenv("DESKPEER_HOST_APPROVAL_COMMAND_PATH", approvalCmdPath)

	a := &app{}
	// Simulate an in-flight start/stop holding opMu and writing a final guest code right before releasing opMu.
	a.managed.opMu.Lock()
	doneWrite := make(chan struct{})
	go func() {
		defer close(doneWrite)
		time.Sleep(30 * time.Millisecond)
		_ = guestcode.Save(guestCodePath, guestcode.State{
			Code:      "987654321",
			ExpiresAt: time.Now().Add(10 * time.Minute).Unix(),
			UpdatedAt: time.Now().Unix(),
		})
		a.managed.opMu.Unlock()
	}()

	a.stopManagedAgentAndWait()
	<-doneWrite

	if _, err := os.Stat(guestCodePath); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed after stopManagedAgentAndWait even without prevDone, stat err=%v", guestCodePath, err)
	}
}
