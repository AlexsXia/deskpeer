//go:build linux

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func systemdUnitPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "systemd", "user", SystemdUnitName), nil
}

func runSystemctl(args ...string) error {
	command := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func Install(executable, configPath string) error {
	if err := ValidatePaths(executable, configPath); err != nil {
		return err
	}
	unit, err := RenderSystemdUnit(executable, configPath)
	if err != nil {
		return err
	}
	path, err := systemdUnitPath()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(unit), 0o644); err != nil {
		return err
	}
	if err := runSystemctl("daemon-reload"); err != nil {
		return err
	}
	if err := runSystemctl("enable", "--now", SystemdUnitName); err != nil {
		return err
	}
	return nil
}

func Uninstall() error {
	path, err := systemdUnitPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return ErrNotInstalled
	}
	_ = runSystemctl("disable", "--now", SystemdUnitName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = runSystemctl("daemon-reload")
	return nil
}

func Status() (string, error) {
	path, err := systemdUnitPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err != nil {
		return "", ErrNotInstalled
	}
	return path, nil
}
