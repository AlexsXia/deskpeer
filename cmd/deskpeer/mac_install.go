package main

import (
	"os"
	"path/filepath"
	"strings"
)

type macInstallIssue uint8

const (
	macInstallOK macInstallIssue = iota
	macInstallDev
	macInstallFromDMG
	macInstallTranslocated
	macInstallReadOnly
)

func classifyMacInstallPath(goos, exePath string, isDev, parentWritable bool) macInstallIssue {
	if isDev {
		return macInstallDev
	}
	cleaned := strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(exePath)), "//", "/")
	if goos != "darwin" {
		if !parentWritable {
			return macInstallReadOnly
		}
		return macInstallOK
	}
	if strings.Contains(cleaned, "/AppTranslocation/") {
		return macInstallTranslocated
	}
	if strings.HasPrefix(cleaned, "/Volumes/") {
		return macInstallFromDMG
	}
	if !parentWritable {
		return macInstallReadOnly
	}
	return macInstallOK
}

func disabledUpdateMessage(issue macInstallIssue) string {
	switch issue {
	case macInstallDev:
		return tr("Development builds cannot update themselves.")
	case macInstallFromDMG:
		return tr("DeskPeer is running directly from the installer disk image. Drag DeskPeer into Applications (or click Move to Applications below) and reopen it to enable in-app updates.")
	case macInstallTranslocated:
		return tr("macOS is running DeskPeer from a temporary read-only location (App Translocation). Move DeskPeer into Applications and reopen it to enable in-app updates.")
	case macInstallReadOnly:
		return tr("DeskPeer cannot write to its install folder to update itself. Move DeskPeer into Applications or a writable folder.")
	default:
		return tr("This build cannot update itself.")
	}
}

func dirIsWritable(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	probe, err := os.MkdirTemp(dir, ".deskpeer-write-probe-")
	if err != nil {
		return false
	}
	_ = os.RemoveAll(probe)
	return true
}
