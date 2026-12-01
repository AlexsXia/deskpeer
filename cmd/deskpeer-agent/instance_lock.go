package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const agentExitAlreadyRunning = 3

var errAgentAlreadyRunning = errors.New("deskpeer-agent is already running for this identity")

func instanceLockPath(identityFilePath string) string {
	trimmed := strings.TrimSpace(identityFilePath)
	if trimmed == "" {
		trimmed = "identity.json"
	}
	return trimmed + ".lock"
}

// acquireInstanceLock takes a non-blocking exclusive OS lock alongside identityFilePath
// so duplicate agent processes sharing the same device identity cannot kick each other
// off the signaling server in a loop.
func acquireInstanceLock(identityFilePath string) (func(), error) {
	lockPath := instanceLockPath(identityFilePath)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open instance lock: %w", err)
	}
	if err := lockInstanceFile(file); err != nil {
		_ = file.Close()
		if errors.Is(err, errAgentAlreadyRunning) {
			return nil, errAgentAlreadyRunning
		}
		return nil, fmt.Errorf("lock instance file: %w", err)
	}
	_ = file.Truncate(0)
	_, _ = file.Seek(0, 0)
	_, _ = file.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	return func() {
		_ = unlockInstanceFile(file)
		_ = file.Close()
	}, nil
}
