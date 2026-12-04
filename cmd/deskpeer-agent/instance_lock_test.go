package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/sessionstore"
)

func TestAcquireInstanceLockPreventsDuplicateSameIdentity(t *testing.T) {
	dir := t.TempDir()
	identityA := filepath.Join(dir, "identity-a.json")
	identityB := filepath.Join(dir, "identity-b.json")

	releaseA, err := acquireInstanceLock(identityA)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}

	if _, err := acquireInstanceLock(identityA); !errors.Is(err, errAgentAlreadyRunning) {
		t.Fatalf("second acquire err = %v, want errAgentAlreadyRunning", err)
	}

	releaseB, err := acquireInstanceLock(identityB)
	if err != nil {
		t.Fatalf("distinct identity acquire failed: %v", err)
	}
	releaseB()

	releaseA()
	releaseA2, err := acquireInstanceLock(identityA)
	if err != nil {
		t.Fatalf("re-acquire after release failed: %v", err)
	}
	releaseA2()
}

func TestShouldReplaceLockHolder(t *testing.T) {
	self := instanceLockMeta{
		PID:       200,
		Exe:       "/app/deskpeer-agent",
		MTimeNS:   1000,
		Size:      5000,
		ShareOnly: false,
		ServerURL: "https://43.139.148.5",
	}
	sameOtherPID := instanceLockMeta{
		PID:       100,
		Exe:       "/app/deskpeer-agent",
		MTimeNS:   1000,
		Size:      5000,
		ShareOnly: false,
		ServerURL: "https://43.139.148.5",
	}

	if shouldReplaceLockHolder(replaceLockModeNone, sameOtherPID, self) {
		t.Fatal("empty mode must never replace")
	}
	if shouldReplaceLockHolder(replaceLockModeStale, sameOtherPID, self) {
		t.Fatal("stale mode must not replace matching binary (duplicate storm guard)")
	}
	if !shouldReplaceLockHolder(replaceLockModeForce, sameOtherPID, self) {
		t.Fatal("force mode must replace matching binary")
	}
	if shouldReplaceLockHolder(replaceLockModeForce, self, self) {
		t.Fatal("must never replace self PID")
	}
	for name, holder := range map[string]instanceLockMeta{
		"legacy_no_exe":     {PID: 100},
		"different_exe":     {PID: 100, Exe: "/other/deskpeer-agent", MTimeNS: 1000, Size: 5000, ShareOnly: false, ServerURL: "https://43.139.148.5"},
		"different_mtime":   {PID: 100, Exe: "/app/deskpeer-agent", MTimeNS: 999, Size: 5000, ShareOnly: false, ServerURL: "https://43.139.148.5"},
		"different_size":    {PID: 100, Exe: "/app/deskpeer-agent", MTimeNS: 1000, Size: 4999, ShareOnly: false, ServerURL: "https://43.139.148.5"},
		"share_only_vs_acc":   {PID: 100, Exe: "/app/deskpeer-agent", MTimeNS: 1000, Size: 5000, ShareOnly: true, ServerURL: "https://43.139.148.5"},
		"different_server":    {PID: 100, Exe: "/app/deskpeer-agent", MTimeNS: 1000, Size: 5000, ShareOnly: false, ServerURL: "https://old.example"},
		"legacy_empty_server": {PID: 100, Exe: "/app/deskpeer-agent", MTimeNS: 1000, Size: 5000, ShareOnly: false, ServerURL: ""},
	} {
		if !shouldReplaceLockHolder(replaceLockModeStale, holder, self) {
			t.Fatalf("%s: expected stale mode to replace holder %+v", name, holder)
		}
	}

	shareSelf := self
	shareSelf.ShareOnly = true
	if !shouldReplaceLockHolder(replaceLockModeStale, sameOtherPID, shareSelf) {
		t.Fatal("stale mode must replace account agent when transitioning to share-only")
	}

	prevAlive := parentProcessAliveFn
	t.Cleanup(func() { parentProcessAliveFn = prevAlive })
	parentProcessAliveFn = func(pid int) bool { return pid == 500 }

	liveParentHolder := instanceLockMeta{
		PID:       100,
		ParentPID: 500,
		Exe:       "/app/deskpeer-agent",
		MTimeNS:   1000,
		Size:      5000,
		ShareOnly: false,
		ServerURL: "https://43.139.148.5",
	}
	if shouldReplaceLockHolder(replaceLockModeStale, liveParentHolder, self) {
		t.Fatal("stale mode must not replace matching binary whose parent DeskPeer is still alive")
	}

	deadParentHolder := instanceLockMeta{
		PID:       100,
		ParentPID: 501,
		Exe:       "/app/deskpeer-agent",
		MTimeNS:   1000,
		Size:      5000,
		ShareOnly: false,
		ServerURL: "https://43.139.148.5",
	}
	if !shouldReplaceLockHolder(replaceLockModeStale, deadParentHolder, self) {
		t.Fatal("stale mode must replace matching binary whose parent DeskPeer is dead")
	}
}

func TestReadInstanceLockMetaFallbackToLegacyPID(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "identity.json.lock")
	if err := os.WriteFile(lockPath, []byte("4321\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readInstanceLockMeta(lockPath)
	if got.PID != 4321 || got.Exe != "" || got.MTimeNS != 0 {
		t.Fatalf("legacy readInstanceLockMeta = %+v", got)
	}

	meta := instanceLockMeta{PID: 9876, Exe: "/opt/deskpeer-agent", MTimeNS: 123456, Size: 789}
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(instanceLockMetaPath(lockPath), data, 0o600); err != nil {
		t.Fatal(err)
	}
	got = readInstanceLockMeta(lockPath)
	if got != meta {
		t.Fatalf("meta readInstanceLockMeta = %+v, want %+v", got, meta)
	}
}

func TestHelperLockHolderProcess(t *testing.T) {
	idPath := os.Getenv("DESKPEER_TEST_LOCK_IDENTITY")
	if idPath == "" {
		return
	}
	release, err := acquireInstanceLock(idPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper lock:", err)
		os.Exit(2)
	}
	defer release()
	fmt.Printf("READY %d\n", os.Getpid())
	time.Sleep(15 * time.Second)
}

func TestAcquireInstanceLockReplacesStaleHolderSubprocess(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "managed-agent-identity.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperLockHolderProcess$")
	cmd.Env = append(os.Environ(), "DESKPEER_TEST_LOCK_IDENTITY="+idPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	helperPID := cmd.Process.Pid
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("wait helper ready: %v", err)
	}
	if line != fmt.Sprintf("READY %s\n", strconv.Itoa(helperPID)) {
		t.Fatalf("unexpected helper output %q", line)
	}

	prevVerify := verifyAgentProcessFn
	verifyAgentProcessFn = func(pid int) bool { return pid == helperPID }
	t.Cleanup(func() { verifyAgentProcessFn = prevVerify })

	// Matching binary metadata in stale mode must keep the running holder intact.
	if _, err := acquireInstanceLockWithMode(idPath, replaceLockModeStale, nil); !errors.Is(err, errAgentAlreadyRunning) {
		t.Fatalf("stale mode with matching metadata err = %v, want errAgentAlreadyRunning", err)
	}

	// Simulate an outdated binary holding the lock -> stale mode must replace it.
	lockPath := instanceLockPath(idPath)
	meta := readInstanceLockMeta(lockPath)
	meta.MTimeNS -= 1000
	staleBytes, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(instanceLockMetaPath(lockPath), staleBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	release, err := acquireInstanceLockWithMode(idPath, replaceLockModeStale, nil)
	if err != nil {
		t.Fatalf("stale mode with outdated metadata failed: %v", err)
	}
	release()
}

func TestAcquireInstanceLockReplacesOrphanedSameBinarySubprocess(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "managed-agent-identity.json")
	// Spawn a short-lived dummy parent process so we get a guaranteed-dead PID.
	deadParentCmd := exec.Command(os.Args[0], "-test.run=^TestHelperLockHolderProcess$")
	if err := deadParentCmd.Run(); err != nil {
		t.Fatalf("run dummy parent: %v", err)
	}
	deadParentPID := deadParentCmd.Process.Pid

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperLockHolderProcess$")
	cmd.Env = append(
		os.Environ(),
		"DESKPEER_TEST_LOCK_IDENTITY="+idPath,
		"DESKPEER_PARENT_PID="+strconv.Itoa(deadParentPID),
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	helperPID := cmd.Process.Pid
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("wait helper ready: %v", err)
	}
	if line != fmt.Sprintf("READY %s\n", strconv.Itoa(helperPID)) {
		t.Fatalf("unexpected helper output %q", line)
	}

	prevVerify := verifyAgentProcessFn
	verifyAgentProcessFn = func(pid int) bool { return pid == helperPID }
	t.Cleanup(func() { verifyAgentProcessFn = prevVerify })

	// Same binary, same mtime, same size — but its parent DeskPeer PID is dead.
	// Stale mode must take over ownership so DeskPeer can cleanly manage and stop it.
	release, err := acquireInstanceLockWithMode(idPath, replaceLockModeStale, nil)
	if err != nil {
		t.Fatalf("stale mode failed to replace orphaned same-binary agent: %v", err)
	}
	release()
}

func TestAcquireInstanceLockCanonicalizesDefaultAgentIdentities(t *testing.T) {
	dir := t.TempDir()
	managedID := filepath.Join(dir, "managed-agent-identity.json")
	standaloneID := filepath.Join(dir, "agent-identity.json")

	release, err := acquireInstanceLock(managedID)
	if err != nil {
		t.Fatalf("acquire managed identity lock failed: %v", err)
	}
	defer release()

	if _, err := acquireInstanceLock(standaloneID); !errors.Is(err, errAgentAlreadyRunning) {
		t.Fatalf("standalone agent-identity.json acquire err = %v, want errAgentAlreadyRunning", err)
	}
	if got := instanceLockPath(managedID); got != instanceLockPath(standaloneID) {
		t.Fatalf("canonical lock mismatch: %q vs %q", got, instanceLockPath(standaloneID))
	}
}

func TestHelperCooperativeYieldLockHolderProcess(t *testing.T) {
	idPath := os.Getenv("DESKPEER_TEST_COOP_YIELD_IDENTITY")
	if idPath == "" {
		return
	}
	release, err := acquireInstanceLock(idPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper coop lock:", err)
		os.Exit(2)
	}
	defer release()
	lockPath := instanceLockPath(idPath)
	fmt.Printf("READY %d\n", os.Getpid())
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if shouldYieldInstanceLock(lockPath, os.Getpid()) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestAcquireInstanceLockCooperativeYieldWhenTerminateDenied(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "managed-agent-identity.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperCooperativeYieldLockHolderProcess$")
	cmd.Env = append(os.Environ(), "DESKPEER_TEST_COOP_YIELD_IDENTITY="+idPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	helperPID := cmd.Process.Pid
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("wait helper ready: %v", err)
	}
	if line != fmt.Sprintf("READY %s\n", strconv.Itoa(helperPID)) {
		t.Fatalf("unexpected helper output %q", line)
	}

	prevVerify := verifyAgentProcessFn
	prevTerminate := terminateAgentProcessFn
	verifyAgentProcessFn = func(pid int) bool { return pid == helperPID }
	terminateAgentProcessFn = func(pid int, force bool) error { return errors.New("access is denied") }
	t.Cleanup(func() {
		verifyAgentProcessFn = prevVerify
		terminateAgentProcessFn = prevTerminate
	})

	release, err := acquireInstanceLockWithMode(idPath, replaceLockModeForce, nil)
	if err != nil {
		t.Fatalf("expected cooperative yield to allow lock acquisition despite TerminateProcess denial: %v", err)
	}
	release()
}

func TestRunAuthenticatesBeforeReplacingExistingInstanceLock(t *testing.T) {
	dir := t.TempDir()
	idPath := filepath.Join(dir, "managed-agent-identity.json")
	sessPath := filepath.Join(dir, "service-session.json")
	logPath := filepath.Join(dir, "agent.log")
	crashPath := filepath.Join(dir, "agent-crash.log")

	if err := sessionstore.SaveSession(sessPath, sessionstore.Session{RefreshToken: "expired-refresh-token"}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid refresh token"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperLockHolderProcess$")
	cmd.Env = append(os.Environ(), "DESKPEER_TEST_LOCK_IDENTITY="+idPath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	helperPID := cmd.Process.Pid
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("wait helper ready: %v", err)
	}
	if line != fmt.Sprintf("READY %s\n", strconv.Itoa(helperPID)) {
		t.Fatalf("unexpected helper output %q", line)
	}

	var terminateCalls atomic.Int32
	prevVerify := verifyAgentProcessFn
	prevTerminate := terminateAgentProcessFn
	verifyAgentProcessFn = func(pid int) bool { return pid == helperPID }
	terminateAgentProcessFn = func(pid int, force bool) error {
		terminateCalls.Add(1)
		return nil
	}
	t.Cleanup(func() {
		verifyAgentProcessFn = prevVerify
		terminateAgentProcessFn = prevTerminate
	})

	t.Setenv("DESKPEER_SHARE_ONLY", "")
	t.Setenv("DESKPEER_URL", srv.URL)
	t.Setenv("DESKPEER_SESSION_PATH", sessPath)
	t.Setenv("DESKPEER_IDENTITY_PATH", idPath)
	t.Setenv("DESKPEER_LOG_FILE", logPath)
	t.Setenv("DESKPEER_AGENT_CRASH_LOG_PATH", crashPath)
	t.Setenv("DESKPEER_REPLACE_LOCK_MODE", replaceLockModeForce)
	t.Setenv("DESKPEER_PARENT_PID", "")

	if err := run(); err == nil {
		t.Fatal("expected run() to fail with 401 restore error")
	}
	if terminateCalls.Load() != 0 {
		t.Fatalf("401 auth failure displaced existing agent lock holder (%d terminate calls)", terminateCalls.Load())
	}
	if _, err := acquireInstanceLock(idPath); !errors.Is(err, errAgentAlreadyRunning) {
		t.Fatalf("expected helper process to still hold lock, got err=%v", err)
	}
}
