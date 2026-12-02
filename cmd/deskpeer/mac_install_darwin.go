//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func resolvedMacExecutablePath() string {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil && strings.TrimSpace(real) != "" {
		exe = real
	}
	return exe
}

func currentInstallIssue() macInstallIssue {
	exe := resolvedMacExecutablePath()
	bundle := macAppBundleFromExecutable(exe)
	targetDir := filepath.Dir(exe)
	if bundle != "" {
		targetDir = filepath.Dir(bundle)
	}
	return classifyMacInstallPath("darwin", exe, mygo.IsDev(), dirIsWritable(targetDir))
}

func canMoveMacAppToApplications() bool {
	if mygo.IsDev() {
		return false
	}
	exe := resolvedMacExecutablePath()
	if macAppBundleFromExecutable(exe) == "" {
		return false
	}
	switch currentInstallIssue() {
	case macInstallFromDMG, macInstallTranslocated:
		return true
	default:
		return false
	}
}

func chooseWritableApplicationsDir() (string, error) {
	if dirIsWritable("/Applications") {
		return "/Applications", nil
	}
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" {
		userApps := filepath.Join(home, "Applications")
		if err := os.MkdirAll(userApps, 0o755); err == nil && dirIsWritable(userApps) {
			return userApps, nil
		}
	}
	return "", errors.New("Applications folder is not writable; drag DeskPeer.app into Applications in Finder")
}

func installMacAppToApplications() (string, error) {
	exe := resolvedMacExecutablePath()
	srcBundle := macAppBundleFromExecutable(exe)
	if srcBundle == "" {
		return "", errors.New("DeskPeer is not running from a macOS app bundle")
	}
	destDir, err := chooseWritableApplicationsDir()
	if err != nil {
		return "", err
	}
	destBundle := filepath.Join(destDir, "DeskPeer.app")
	if filepath.Clean(srcBundle) == filepath.Clean(destBundle) {
		return destBundle, nil
	}

	stageDir, err := os.MkdirTemp(destDir, ".deskpeer-install-")
	if err != nil {
		return "", fmt.Errorf("create staging directory in %s: %w", destDir, err)
	}
	defer os.RemoveAll(stageDir)

	stageBundle := filepath.Join(stageDir, "DeskPeer.app")
	if out, err := exec.Command("/usr/bin/ditto", "--noclone", srcBundle, stageBundle).CombinedOutput(); err != nil {
		return "", fmt.Errorf("copy DeskPeer.app to %s: %w (%s)", destDir, err, strings.TrimSpace(string(out)))
	}
	// Clear quarantine xattr on the installed copy so Gatekeeper does not re-translocate it.
	_ = exec.Command("/usr/bin/xattr", "-dr", "com.apple.quarantine", stageBundle).Run()

	backupBundle := ""
	if _, err := os.Stat(destBundle); err == nil {
		backupBundle = filepath.Join(stageDir, "DeskPeer.backup.app")
		if err := os.Rename(destBundle, backupBundle); err != nil {
			return "", fmt.Errorf("replace existing %s: %w", destBundle, err)
		}
	}
	if err := os.Rename(stageBundle, destBundle); err != nil {
		if backupBundle != "" {
			_ = os.Rename(backupBundle, destBundle)
		}
		return "", fmt.Errorf("install %s: %w", destBundle, err)
	}
	if err := exec.Command("/usr/bin/open", "-n", destBundle).Run(); err != nil {
		return "", fmt.Errorf("launch installed DeskPeer.app: %w", err)
	}
	return destBundle, nil
}
