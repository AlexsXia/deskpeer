package main

import (
	"context"
	"os"
	"os/exec"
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
	a.macPermissionsBusy = true
	a.macPermissionsErr = ""
	path := permission.StatusPath()
	go func() {
		timeout := 10 * time.Second
		if request {
			timeout = 60 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		args := []string{"doctor", "--json", "--capture=true", "--input=true", "--write-status", path}
		if request {
			args = []string{"doctor", "--request", "--capture=true", "--input=true", "--write-status", path}
		}
		output, commandErr := exec.CommandContext(ctx, executable, args...).CombinedOutput()
		report, reportErr := permission.ReadReport(path)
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
				return
			}
			a.macPermissionsErr = message
		})
	}()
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
