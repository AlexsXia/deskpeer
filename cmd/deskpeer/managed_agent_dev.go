package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

const devManagedAgentDirPrefix = "deskpeer-dev-agent-"

var cleanupDevAgentStagesOnce sync.Once

// stageManagedAgentExecutable copies a development Agent to a private temporary
// directory. Windows keeps a running executable locked, so launching the dev
// output directly makes mygo dev unable to replace it on the next rebuild.
func stageManagedAgentExecutable(source string) (string, error) {
	cleanupDevAgentStagesOnce.Do(cleanupStaleDevAgentStages)
	dir, err := os.MkdirTemp("", devManagedAgentDirPrefix+"*")
	if err != nil {
		return "", fmt.Errorf("create development agent directory: %w", err)
	}
	destination := filepath.Join(dir, filepath.Base(source))
	if err := copyAgentExecutable(source, destination); err != nil {
		_ = os.Remove(destination)
		_ = os.Remove(dir)
		return "", err
	}
	return destination, nil
}

func copyAgentExecutable(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open agent executable: %w", err)
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return fmt.Errorf("create staged agent executable: %w", err)
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return fmt.Errorf("copy agent executable: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close staged agent executable: %w", closeErr)
	}
	return nil
}

func cleanupStagedAgentCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	dir, ok := stagedDevAgentDir(cmd.Path)
	if !ok {
		return
	}
	_ = os.Remove(cmd.Path)
	_ = os.Remove(dir)
}

func stagedDevAgentDir(path string) (string, bool) {
	dir := filepath.Dir(path)
	base := filepath.Base(dir)
	return dir, strings.HasPrefix(base, devManagedAgentDirPrefix)
}

func cleanupStaleDevAgentStages() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), devManagedAgentDirPrefix) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(os.TempDir(), entry.Name()))
	}
}
