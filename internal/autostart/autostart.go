package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrUnsupported  = errors.New("autostart is not supported on this platform")
	ErrNotInstalled = errors.New("DeskPeer autostart is not installed")
)

const ValueName = "DeskPeer Agent"

func CommandArgs(executable, configPath string) ([]string, error) {
	executable = strings.TrimSpace(executable)
	configPath = strings.TrimSpace(configPath)
	if executable == "" || configPath == "" {
		return nil, errors.New("executable and config path are required")
	}
	if strings.ContainsAny(executable, "\"") || strings.ContainsAny(configPath, "\"") {
		return nil, errors.New("paths must not contain double quotes")
	}
	return []string{executable, "--config", configPath}, nil
}

func BuildCommand(executable, configPath string) (string, error) {
	args, err := CommandArgs(executable, configPath)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("\"%s\" --config \"%s\"", args[0], args[2]), nil
}

func ValidatePaths(executable, configPath string) error {
	for label, path := range map[string]string{"executable": executable, "config": configPath} {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("%s path is required", label)
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".deskpeer-autostart-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
