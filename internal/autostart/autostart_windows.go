//go:build windows

package autostart

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

func Install(executable, configPath string) error {
	if err := ValidatePaths(executable, configPath); err != nil {
		return err
	}
	command, err := BuildCommand(executable, configPath)
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open autostart registry key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(ValueName, command); err != nil {
		return fmt.Errorf("write autostart registry value: %w", err)
	}
	return nil
}

func Uninstall() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return ErrNotInstalled
	}
	defer key.Close()
	if err := key.DeleteValue(ValueName); err != nil {
		return ErrNotInstalled
	}
	return nil
}

func Status() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return "", ErrNotInstalled
	}
	defer key.Close()
	command, _, err := key.GetStringValue(ValueName)
	if err != nil {
		return "", ErrNotInstalled
	}
	return command, nil
}
