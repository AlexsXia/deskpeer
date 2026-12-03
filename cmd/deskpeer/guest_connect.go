package main

import (
	"context"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) connectGuestCode() {
	if a.busy || a.session != nil {
		return
	}
	code := guestCodeDigits(a.guestCodeInput)
	if code == "" {
		a.err = tr("Enter the 9-digit remote code or device code.")
		return
	}
	if len(code) != 9 {
		a.err = tr("Remote code must be 9 digits. For unattended access, enter the 9-digit device code and optional 6-digit PIN.")
		return
	}
	pin := unattended.NormalizePIN(a.guestUnattendedPIN)
	if pin != "" && len(pin) != unattended.PINLength {
		a.err = tr("Unattended PIN must be exactly 6 digits.")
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
		if pin != "" && !result.AllowUnattended {
			a.update(func() {
				a.busy = false
				a.clearGuestState()
				a.err = tr("This temporary guest code requires local approval. Use the target's permanent 9-digit device code with its unattended PIN.")
			})
			return
		}
		a.update(func() {
			a.finishGuestJoinWithCodeAndPIN(code, pin, result, a.startSession)
		})
	}()
}

func (a *app) finishGuestJoin(result client.GuestJoin, start func()) {
	a.finishGuestJoinWithCode(a.guestCodeInput, result, start)
}

func (a *app) finishGuestJoinWithCode(dialedCode string, result client.GuestJoin, start func()) {
	a.finishGuestJoinWithCodeAndPIN(dialedCode, "", result, start)
}

func (a *app) finishGuestJoinWithCodeAndPIN(dialedCode, pin string, result client.GuestJoin, start func()) {
	a.guestMode = true
	a.guestLocalID = result.DeviceID
	a.guestTarget = result.Target
	a.guestSessionPIN = unattended.NormalizePIN(pin)
	a.guestJoinAllowUnattended = result.AllowUnattended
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
	a.guestUnattendedPIN = ""
	a.activeNav = navQuickConnect
	a.busy = false
	a.err = ""
	a.status = "Connecting…"
	if start != nil {
		start()
	}
}
