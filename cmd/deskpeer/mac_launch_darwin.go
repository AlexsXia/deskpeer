//go:build darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const macRelaunchFlag = "--deskpeer-launchservices-relaunch"

func macAppBundleFromExecutable(executable string) string {
	if strings.TrimSpace(executable) == "" {
		return ""
	}
	dir := filepath.Dir(filepath.Clean(executable))
	for {
		if strings.HasSuffix(strings.ToLower(dir), ".app") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func relaunchMacAppFromFinder() (bool, error) {
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	bundle := macAppBundleFromExecutable(executable)
	if bundle == "" {
		return false, errors.New("DeskPeer is not running from a macOS app bundle")
	}
	args := []string{"-n", bundle, "--args"}
	for _, arg := range os.Args[1:] {
		if arg != macRelaunchFlag {
			args = append(args, arg)
		}
	}
	args = append(args, macRelaunchFlag)
	if err := exec.Command("/usr/bin/open", args...).Run(); err != nil {
		return false, err
	}
	return true, nil
}

func macLaunchServicesRelaunchRequested() bool {
	for _, arg := range os.Args[1:] {
		if arg == macRelaunchFlag {
			return true
		}
	}
	return false
}
