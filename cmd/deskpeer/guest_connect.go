package main

import (
	"context"
	"strings"
	"time"
)

func (a *app) connectGuestCode() {
	if a.busy {
		return
	}
	code := strings.TrimSpace(a.guestCodeInput)
	if code == "" {
		a.err = tr("Enter the remote code.")
		return
	}
	a.busy = true
	a.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		result, err := a.guestAPI().JoinGuest(ctx, code)
		if err != nil {
			a.update(func() {
				a.busy = false
				a.err = readableError(err)
			})
			return
		}
		a.update(func() {
			a.guestMode = true
			a.guestLocalID = result.DeviceID
			a.guestTarget = result.Target
			a.guestCodeInput = ""
			a.activeNav = navQuickConnect
			a.busy = false
			a.err = ""
			a.status = "Connecting…"
		})
		a.startSession()
	}()
}
