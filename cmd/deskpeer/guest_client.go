package main

import "syngnat.top/deskpeer/internal/client"

func (a *app) guestAPI() *client.Client {
	if a.guestClient == nil {
		a.guestClient = client.New(a.client.BaseURL())
	}
	return a.guestClient
}

func (a *app) sessionClient() *client.Client {
	if a.guestMode && a.guestClient != nil {
		return a.guestClient
	}
	return a.client
}

func (a *app) selectNav(nav int) {
	if nav != navQuickConnect {
		a.guestMode = false
		a.guestLocalID = ""
		a.guestTarget = client.Device{}
	}
	a.activeNav = nav
	if nav == navLocalHost {
		a.loadMacPermissionReport()
	}
}
