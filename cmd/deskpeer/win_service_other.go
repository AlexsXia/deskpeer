//go:build !windows

package main

import (
	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/winlock"
)

func windowsServiceConfigNeedsAccountSync(_ string) bool { return false }

func (a *app) syncWindowsServiceSession(_ sessionstore.Session) {}

func (a *app) syncWindowsServiceSessionWithForce(_ sessionstore.Session, _ bool) {}

func (a *app) repairWindowsServiceSession() {}

func (a *app) loadWindowsServiceSession() (sessionstore.Session, bool) {
	return sessionstore.Session{}, false
}

func (a *app) clearWindowsServiceSession() {}

func (a *app) isWindowsServiceRunning() bool { return false }

func (a *app) refreshWindowsServiceStatus() winlock.ServiceStatus {
	return winlock.ServiceNotInstalled
}

func (a *app) syncWindowsServiceConfig(_ string, _ bool) error { return nil }

func (a *app) syncWindowsServiceConfigIfRunning() {}

func (a *app) enableWindowsService() {}

func (a *app) uninstallWindowsService() {}

func (a *app) stopWindowsService() error { return nil }
