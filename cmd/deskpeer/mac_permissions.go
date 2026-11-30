package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/permission"
)

func (a *app) loadMacPermissionReport() {
	if runtime.GOOS != "darwin" {
		return
	}
	report, err := permission.ReadReport(permission.StatusPath())
	if err != nil {
		if !os.IsNotExist(err) {
			a.update(func() {
				a.macPermissionsErr = err.Error()
			})
		}
		return
	}
	a.update(func() {
		a.macPermissions = report
		a.macPermissionsErr = ""
		a.macPermissionsLoaded = true
	})
}

func (a *app) checkMacPermissions(request bool) {
	if runtime.GOOS != "darwin" || a.macPermissionsBusy {
		return
	}
	executable, err := managedAgentExecutable()
	if err != nil {
		a.macPermissionsErr = err.Error()
		return
	}
	bundle, err := managedAgentAppBundle(executable)
	if err != nil {
		a.macPermissionsErr = err.Error()
		return
	}
	probePath, err := newPermissionProbePath()
	if err != nil {
		a.macPermissionsErr = err.Error()
		return
	}
	a.macPermissionsBusy = true
	a.macPermissionsErr = ""
	go func() {
		defer os.Remove(probePath)
		timeout := 10 * time.Second
		if request {
			timeout = 60 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		args := permissionDoctorArgs(request, probePath)
		commandArgs := append([]string{"-W", "-n", "-a", bundle, "--args"}, args...)
		output, commandErr := exec.CommandContext(ctx, "/usr/bin/open", commandArgs...).CombinedOutput()
		report, reportErr := permission.ReadReport(probePath)
		message := ""
		if reportErr != nil {
			message = strings.TrimSpace(string(output))
			if message == "" && commandErr != nil {
				message = commandErr.Error()
			}
			if message == "" {
				message = reportErr.Error()
			}
		}
		a.update(func() {
			a.macPermissionsBusy = false
			if reportErr == nil {
				a.macPermissions = report
				a.macPermissionsLoaded = true
				a.macPermissionsErr = ""
				_ = permission.WriteReport(permission.StatusPath(), report)
				return
			}
			a.macPermissionsErr = message
		})
	}()
}

func managedAgentAppBundle(executable string) (string, error) {
	bundle := filepath.Clean(filepath.Join(filepath.Dir(executable), "..", ".."))
	if !strings.HasSuffix(bundle, ".app") {
		return "", fmt.Errorf("DeskPeer Agent must run from DeskPeerAgent.app so macOS assigns permissions to the Agent")
	}
	info, err := os.Stat(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("DeskPeer Agent app bundle is incomplete: %s", bundle)
	}
	return bundle, nil
}

func permissionDoctorArgs(request bool, statusPath string) []string {
	args := []string{"doctor", "--json", "--capture=true", "--input=true", "--write-status", statusPath}
	if request {
		args = []string{"doctor", "--repair", "--request", "--json", "--capture=true", "--input=true", "--write-status", statusPath}
	}
	return args
}

func newPermissionProbePath() (string, error) {
	statusPath := permission.StatusPath()
	if statusPath == "" {
		return "", fmt.Errorf("macOS permission report path is unavailable")
	}
	dir := filepath.Dir(statusPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create permission report directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".permission-probe-*.json")
	if err != nil {
		return "", fmt.Errorf("create permission probe: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close permission probe: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("prepare permission probe: %w", err)
	}
	return path, nil
}

func macPermissionStatusLabel(status permission.Status) string {
	switch status {
	case permission.StatusGranted:
		return "Granted"
	case permission.StatusDenied:
		return "Not granted"
	case permission.StatusNotDetermined:
		return "Not requested"
	case permission.StatusRestricted:
		return "Restricted"
	case permission.StatusUnsupported:
		return "Unavailable"
	default:
		return "Unknown"
	}
}

func (a *app) macPermissionsReady() bool {
	return a.macPermissionsLoaded &&
		a.macScreenStatus() == permission.StatusGranted &&
		a.macInputStatus() == permission.StatusGranted
}

func (a *app) macScreenStatus() permission.Status {
	if a.macPermissions.CaptureOK {
		return permission.StatusGranted
	}
	return a.macPermissions.ScreenRecording
}

func (a *app) macInputStatus() permission.Status {
	if a.macPermissions.InputOK {
		return permission.StatusGranted
	}
	return a.macPermissions.Accessibility
}
