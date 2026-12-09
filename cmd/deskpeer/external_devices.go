package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) buildPostGuestPromptState() uibridge.PostGuestPromptState {
	if a == nil || a.postGuestPrompt == nil {
		return uibridge.PostGuestPromptState{}
	}
	return uibridge.PostGuestPromptState{
		Visible:    true,
		TargetID:   a.postGuestPrompt.TargetID,
		TargetName: a.postGuestPrompt.TargetName,
		Requesting: a.postGuestPrompt.Requesting,
		StatusText: a.postGuestPrompt.StatusText,
	}
}

func (a *app) buildBridgeIncomingGrants() []uibridge.IncomingGrantItem {
	if a == nil || len(a.incomingGrants) == 0 {
		return nil
	}
	out := make([]uibridge.IncomingGrantItem, 0, len(a.incomingGrants))
	for _, g := range a.incomingGrants {
		out = append(out, uibridge.IncomingGrantItem{
			ID:               g.ID,
			ControllerUserID: g.ControllerUserID,
			ControllerEmail:  g.ControllerEmail,
			TargetDeviceID:   g.TargetDeviceID,
			TargetName:       g.TargetName,
			GrantMode:        g.GrantMode,
		})
	}
	return out
}

type postGuestAddPrompt struct {
	TargetID   string
	TargetName string
	GuestToken string
	Requesting bool
	StatusText string
}

type externalDevicePINStore struct {
	PINs map[string]string `json:"pins"`
}

func externalPINsPath() string {
	if custom := strings.TrimSpace(os.Getenv("DESKPEER_EXTERNAL_PINS_PATH")); custom != "" {
		return custom
	}
	return filepath.Join(filepath.Dir(localPrefsPath()), "external-device-pins.json")
}

func loadExternalDevicePINs() map[string]string {
	data, err := os.ReadFile(externalPINsPath())
	if err != nil {
		return map[string]string{}
	}
	var st externalDevicePINStore
	if err := json.Unmarshal(data, &st); err != nil || st.PINs == nil {
		return map[string]string{}
	}
	return st.PINs
}

func saveExternalDevicePIN(deviceID, pin string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	pins := loadExternalDevicePINs()
	pin = unattended.NormalizePIN(pin)
	if pin == "" {
		delete(pins, deviceID)
	} else {
		pins[deviceID] = pin
	}
	path := externalPINsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(externalDevicePINStore{PINs: pins}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ext-pins-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (a *app) savedExternalDevicePIN(deviceID string) string {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return ""
	}
	pins := loadExternalDevicePINs()
	return unattended.NormalizePIN(pins[deviceID])
}

func (a *app) hasDeviceInList(deviceID string) bool {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return false
	}
	for _, d := range a.devices {
		if d.ID == deviceID {
			return true
		}
	}
	return false
}

func (a *app) canRequestAddGuestSession(cs *controllerSession) bool {
	if a == nil || cs == nil || !cs.guestMode || a.user.ID == "" {
		return false
	}
	if strings.TrimSpace(cs.targetID) == "" || a.hasDeviceInList(cs.targetID) {
		return false
	}
	if cs.guestClient == nil || strings.TrimSpace(cs.guestClient.AccessToken()) == "" {
		return false
	}
	return true
}

func (a *app) rememberPostGuestAddPrompt(cs *controllerSession) {
	if a == nil || cs == nil || !cs.guestMode || strings.TrimSpace(cs.targetID) == "" {
		return
	}
	if a.user.ID != "" && a.hasDeviceInList(cs.targetID) {
		return
	}
	tok := ""
	if cs.guestClient != nil {
		tok = strings.TrimSpace(cs.guestClient.AccessToken())
	}
	name := strings.TrimSpace(cs.targetName)
	if name == "" {
		name = cs.targetID
	}
	a.postGuestPrompt = &postGuestAddPrompt{
		TargetID:   cs.targetID,
		TargetName: name,
		GuestToken: tok,
	}
}

func (a *app) dismissPostGuestPrompt() {
	a.postGuestPrompt = nil
}

func (a *app) openAddExternalModal() {
	a.addExternalModalOpen = true
	a.addExternalErr = ""
}

func (a *app) closeAddExternalModal() {
	a.addExternalModalOpen = false
	a.addExternalBusy = false
	a.addExternalErr = ""
}

func (a *app) submitAddExternalDevice() {
	if a.addExternalBusy {
		return
	}
	if a.user.ID == "" {
		a.addExternalErr = tr("Sign in first to save external devices to your account.")
		return
	}
	code := guestCodeDigits(a.addExternalCode)
	if len(code) != 9 {
		a.addExternalErr = tr("Enter a valid 9-digit permanent device code.")
		return
	}
	if a.isLocalRemoteCode(code) {
		a.addExternalErr = tr(errSelfControlMsg)
		return
	}
	pin := unattended.NormalizePIN(a.addExternalPIN)
	if strings.TrimSpace(a.addExternalPIN) != "" && len(pin) != unattended.PINLength {
		a.addExternalErr = tr("Unattended PIN must be exactly 6 digits, or leave blank.")
		return
	}
	alias := strings.TrimSpace(a.addExternalAlias)
	a.addExternalBusy = true
	a.addExternalErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		dev, err := a.apiClient().AddExternalDevice(ctx, code, alias)
		if err != nil {
			a.update(func() {
				a.addExternalBusy = false
				a.addExternalErr = readableError(err)
			})
			return
		}
		if pin != "" {
			_ = saveExternalDevicePIN(dev.ID, pin)
		}
		a.update(func() {
			a.addExternalBusy = false
			a.addExternalModalOpen = false
			a.addExternalCode = ""
			a.addExternalAlias = ""
			a.addExternalPIN = ""
			a.addExternalShowPIN = false
			a.addExternalErr = ""
			a.selected = dev.ID
			a.showToast(trf("Added external device: %s", dev.Name), badgeSuccess)
			a.refreshDevices()
		})
	}()
}

func (a *app) requestAddExternalGrant(targetID, targetName, guestToken string, sessionToast func(string, badgeTone)) {
	if a.user.ID == "" {
		a.showToast(tr("Sign in first to add this device to your account."), badgeAccent)
		return
	}
	if a.grantRequestBusy {
		return
	}
	a.grantRequestBusy = true
	if a.postGuestPrompt != nil && a.postGuestPrompt.TargetID == targetID {
		a.postGuestPrompt.Requesting = true
		a.postGuestPrompt.StatusText = tr("Waiting for the remote host to approve…")
	}
	notify := func(msg string, tone badgeTone) {
		a.showToast(msg, tone)
		if sessionToast != nil {
			sessionToast(msg, tone)
		}
	}
	notify(tr("Add-device request sent — waiting for confirmation on the remote PC…"), badgeAccent)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		started, err := a.apiClient().RequestDeviceGrant(ctx, targetID, "", guestToken, "")
		cancel()
		if err != nil {
			a.update(func() {
				a.grantRequestBusy = false
				if a.postGuestPrompt != nil && a.postGuestPrompt.TargetID == targetID {
					a.postGuestPrompt.Requesting = false
					a.postGuestPrompt.StatusText = readableError(err)
				}
				notify(readableError(err), badgeDanger)
			})
			return
		}

		// Poll up to 65 seconds for host decision.
		deadline := time.Now().Add(65 * time.Second)
		for time.Now().Before(deadline) && !a.quitting.Load() {
			time.Sleep(1200 * time.Millisecond)
			pollCtx, pollCancel := context.WithTimeout(context.Background(), 8*time.Second)
			st, pollErr := a.apiClient().PollDeviceGrantRequest(pollCtx, started.RequestID)
			pollCancel()
			if pollErr != nil {
				continue
			}
			if st.Status == "pending" {
				continue
			}
			a.update(func() {
				a.grantRequestBusy = false
				if st.Status == "approved" {
					a.postGuestPrompt = nil
					modeNote := tr("Added to My devices (approval required on connect)")
					if st.GrantMode == protocol.GrantModeTrusted {
						modeNote = tr("Added to My devices (unattended direct connect approved)")
					}
					notify(modeNote, badgeSuccess)
					a.refreshDevices()
				} else {
					msg := tr("Remote host declined the add-device request.")
					if st.Status == "expired" {
						msg = tr("Add-device request timed out on the remote host.")
					}
					if a.postGuestPrompt != nil && a.postGuestPrompt.TargetID == targetID {
						a.postGuestPrompt.Requesting = false
						a.postGuestPrompt.StatusText = msg
					}
					notify(msg, badgeWarningOrAccent())
				}
			})
			return
		}
		a.update(func() {
			a.grantRequestBusy = false
			if a.postGuestPrompt != nil && a.postGuestPrompt.TargetID == targetID {
				a.postGuestPrompt.Requesting = false
				a.postGuestPrompt.StatusText = tr("Add-device request timed out on the remote host.")
			}
		})
	}()
}

func badgeWarningOrAccent() badgeTone {
	return badgeAccent
}

func (a *app) submitHostGrantDecision(allowed bool, grantMode string) {
	if !a.hostApprovalOpen || !a.hostApproval.IsDeviceGrant() || a.hostApprovalSubmitting {
		return
	}
	action := hostsession.ActionReject
	if allowed {
		action = hostsession.ActionAllow
	}
	a.hostApprovalSubmitting = true
	a.hostApprovalError = ""
	reqID := a.hostApproval.SessionID
	go func() {
		err := hostsession.RequestGrantDecision(hostsession.ApprovalCommandPath(), reqID, action, grantMode)
		a.update(func() {
			if err != nil {
				a.hostApprovalSubmitting = false
				a.hostApprovalError = readableError(err)
				return
			}
			a.hostApprovalOpen = false
			a.hostApprovalSubmitting = false
			if allowed {
				a.showToast(tr("External device access granted"), badgeSuccess)
				a.loadIncomingGrantsAsync()
			} else {
				a.showToast(tr("External device request declined"), badgeNeutral)
			}
		})
	}()
}

func (a *app) loadIncomingGrantsAsync() {
	if a.incomingGrantsBusy {
		return
	}
	a.incomingGrantsBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var grants []client.DeviceGrantInfo
		var err error
		if a.user.ID != "" {
			localID := ""
			if dev, ok := a.localDevice(); ok {
				localID = dev.ID
			}
			grants, err = a.apiClient().ListIncomingGrants(ctx, localID)
		} else if sh, loadErr := hostsession.LoadShareState(""); loadErr == nil && sh.Token != "" {
			shareCli := client.New(effectiveServerURL(a.localPrefs.ServerURL))
			shareCli.SetTokens(sh.Token, "")
			grants, err = shareCli.ListShareIncomingGrants(ctx)
		}
		a.update(func() {
			a.incomingGrantsBusy = false
			a.incomingGrantsLoaded = true
			if err == nil {
				a.incomingGrants = grants
			}
		})
	}()
}

func (a *app) revokeIncomingGrant(grantID, controllerUserID string) {
	grantID = strings.TrimSpace(grantID)
	if grantID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var err error
		if a.user.ID != "" {
			err = a.apiClient().RevokeGrant(ctx, grantID)
		} else if sh, loadErr := hostsession.LoadShareState(""); loadErr == nil && sh.Token != "" {
			shareCli := client.New(effectiveServerURL(a.localPrefs.ServerURL))
			shareCli.SetTokens(sh.Token, "")
			err = shareCli.RevokeShareGrant(ctx, grantID)
		}
		if err == nil && strings.TrimSpace(controllerUserID) != "" {
			_ = hostsession.RemoveTrustedExternalGrant("", controllerUserID)
		}
		a.update(func() {
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			a.showToast(tr("External device access revoked"), badgeSuccess)
			a.loadIncomingGrantsAsync()
		})
	}()
}
