package main

import (
	"context"
	"time"

	"syngnat.top/deskpeer/internal/client"
)

func (a *app) connectGuestCode() {
	if a.busy {
		return
	}
	code := guestCodeDigits(a.guestCodeInput)
	if code == "" {
		a.err = tr("Enter the remote code.")
		return
	}
	guestAPI := a.guestAPI()
	a.busy = true
	a.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		result, err := guestAPI.JoinGuest(ctx, code)
		if err != nil {
			a.update(func() {
				a.busy = false
				a.err = readableError(err)
			})
			return
		}
		a.update(func() {
			a.finishGuestJoin(result, a.startSession)
		})
	}()
}

func (a *app) finishGuestJoin(result client.GuestJoin, start func()) {
	a.guestMode = true
	a.guestLocalID = result.DeviceID
	a.guestTarget = result.Target
	a.guestCodeInput = ""
	a.guestCodeSelection = textInputSelection{}
	a.activeNav = navQuickConnect
	a.busy = false
	a.err = ""
	a.status = "Connecting…"
	if start != nil {
		start()
	}
}
