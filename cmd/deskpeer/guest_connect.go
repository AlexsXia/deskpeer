package main

import (
	"context"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) isGuestConnectCurrent(seq uint64, guestAPI *client.Client) bool {
	return !a.quitting.Load() && seq == a.guestConnectSeq && a.guestClient == guestAPI && a.session == nil
}

func (a *app) connectGuestCode() {
	if a.busy || a.session != nil {
		return
	}
	code := guestCodeDigits(a.guestCodeInput)
	if code == "" {
		if a.quickConnectMode == 1 {
			a.err = tr("Enter the target's 9-digit permanent device code.")
		} else {
			a.err = tr("Enter a 9-digit guest code or permanent device code.")
		}
		return
	}
	if len(code) != 9 {
		if a.quickConnectMode == 1 {
			a.err = tr("Enter the target's 9-digit permanent device code.")
		} else {
			a.err = tr("Enter a 9-digit guest code or permanent device code.")
		}
		return
	}
	if a.isLocalRemoteCode(code) {
		msg := tr(errSelfControlMsg)
		a.err = msg
		a.showToast(msg, badgeAccent)
		return
	}
	pin := ""
	if a.quickConnectMode == 1 {
		pin = unattended.NormalizePIN(a.guestUnattendedPIN)
		if pin == "" {
			a.err = tr("Enter the 6-digit unattended PIN, or switch to Manual approval.")
			return
		}
		if len(pin) != unattended.PINLength {
			a.err = tr("Unattended PIN must be exactly 6 digits.")
			return
		}
	}
	guestAPI := a.guestAPI()
	dialSessionKind := a.selectedQuickConnectSessionKind()
	a.guestConnectSeq++
	seq := a.guestConnectSeq
	a.busy = true
	a.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		result, err := guestAPI.JoinGuest(ctx, code)
		if err != nil {
			a.update(func() {
				if !a.isGuestConnectCurrent(seq, guestAPI) {
					return
				}
				a.busy = false
				a.err = readableError(err)
			})
			return
		}
		if pin != "" && !result.AllowUnattended {
			a.update(func() {
				if !a.isGuestConnectCurrent(seq, guestAPI) {
					return
				}
				guestAPI.SetTokens("", "")
				a.busy = false
				a.clearGuestState()
				a.err = tr("That is a temporary guest code and does not support PIN. Use their permanent device code, or switch to Manual approval.")
			})
			return
		}
		a.update(func() {
			if !a.isGuestConnectCurrent(seq, guestAPI) {
				if a.guestClient != guestAPI {
					guestAPI.SetTokens("", "")
				}
				return
			}
			if a.isLocalDevice(result.Target) {
				guestAPI.SetTokens("", "")
				a.busy = false
				a.clearGuestState()
				msg := tr(errSelfControlMsg)
				a.err = msg
				a.showToast(msg, badgeAccent)
				return
			}
			a.finishGuestJoinWithCodeAndPIN(code, pin, result, func() {
				a.startSessionWithKind(dialSessionKind)
			})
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
