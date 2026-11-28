//go:build darwin

package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func launchdPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", LaunchdLabel+".plist"), nil
}

func launchdLogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "Logs", "DeskPeer"), nil
}

func runLaunchctl(args ...string) error {
	command := exec.Command("launchctl", args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func Install(executable, configPath string) error {
	if err := ValidatePaths(executable, configPath); err != nil {
		return err
	}
	logDir, err := launchdLogDir()
	if err != nil {
		return err
	}
	plist, err := RenderLaunchdPlist(executable, configPath, logDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return err
	}
	path, err := launchdPlistPath()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(plist), 0o644); err != nil {
		return err
	}
	uid := strconv.Itoa(os.Getuid())
	_ = runLaunchctl("bootout", "gui/"+uid, path)
	if err := runLaunchctl("bootstrap", "gui/"+uid, path); err != nil {
		return err
	}
	_ = runLaunchctl("enable", "gui/"+uid+"/"+LaunchdLabel)
	_ = runLaunchctl("kickstart", "-k", "gui/"+uid+"/"+LaunchdLabel)
	return nil
}

func Uninstall() error {
	path, err := launchdPlistPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return ErrNotInstalled
	}
	_ = runLaunchctl("bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+LaunchdLabel)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func Status() (string, error) {
	path, err := launchdPlistPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err != nil {
		return "", ErrNotInstalled
	}
	return path, nil
}
