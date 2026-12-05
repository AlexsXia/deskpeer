//go:build !windows

package main

import "syngnat.top/deskpeer/internal/vdd"

func (a *app) refreshWindowsVDDStatus() vdd.Status {
	return vdd.Status{}
}

func (a *app) installWindowsVDD() {}

func (a *app) uninstallWindowsVDD() {}
