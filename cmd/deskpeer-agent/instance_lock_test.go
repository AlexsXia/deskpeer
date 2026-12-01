package main

import (
	"errors"
	"path/filepath"
	"testing"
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
