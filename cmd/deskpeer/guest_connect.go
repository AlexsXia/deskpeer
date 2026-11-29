package main

import (
	"context"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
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
		result, err := a.client.JoinGuest(ctx, code)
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
			a.guestCodeInput = ""
			a.devices = []client.Device{result.Target}
			a.selected = result.Target.ID
			a.busy = false
			a.err = ""
			a.status = "Connecting…"
		})
		a.startSession()
	}()
}
