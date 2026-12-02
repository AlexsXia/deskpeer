package main

import (
	"context"
	"time"

	"syngnat.top/deskpeer/internal/client"
)

func (a *app) connectGuestCode() {
	if a.busy || a.session != nil {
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
			a.finishGuestJoinWithCode(code, result, a.startSession)
		})
	}()
}

func (a *app) finishGuestJoin(result client.GuestJoin, start func()) {
	a.finishGuestJoinWithCode(a.guestCodeInput, result, start)
}

func (a *app) finishGuestJoinWithCode(dialedCode string, result client.GuestJoin, start func()) {
	a.guestMode = true
	a.guestLocalID = result.DeviceID
	a.guestTarget = result.Target
	if digits := guestCodeDigits(dialedCode); len(digits) == 9 {
		mode := "full"
		if a.quickPermissionMode == 1 {
			mode = "view"
		} else if a.quickPermissionMode == 2 {
			mode = "files"
		}
		a.localPrefs.RecentDialCodes = recordRecentDial(a.localPrefs.RecentDialCodes, digits, result.Target.Name, mode)
		if err := saveLocalPrefs(a.localPrefs); err != nil {
			a.showToast(readableError(err), badgeDanger)
		}
	}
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
