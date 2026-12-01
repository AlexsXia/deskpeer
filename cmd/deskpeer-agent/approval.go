package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/unattended"
)

type pendingApproval struct {
	controllerID          string
	controllerName        string
	controllerOS          string
	controllerEmail       string
	controllerFingerprint string
	transportHint         string
	permissions           protocol.Permissions
	approved              bool
	expiresAt             time.Time
	offer                 *protocol.Envelope
	ice                   []protocol.Envelope
}

func (a *agent) startAttendedApproval(env protocol.Envelope) error {
	return a.startAttendedApprovalWithPayload(env, protocol.SessionRequestPayload{})
}

func (a *agent) startAttendedApprovalWithPayload(env protocol.Envelope, req protocol.SessionRequestPayload) error {
	if a.prompter == nil {
		a.sendReject(env, "Local approval is unavailable on this device.")
		return consent.ErrDialogUnavailable
	}
	if a.signalConn() == nil {
		a.sendReject(env, "Signaling connection is not ready.")
		return errors.New("signaling connection is not ready")
	}
	ctx, cancel := context.WithTimeout(context.Background(), consent.PromptTimeout+5*time.Second)
	a.approvalMu.Lock()
	if a.pending == nil {
		a.pending = make(map[string]*pendingApproval)
	}
	now := time.Now()
	for id, pending := range a.pending {
		if !now.Before(pending.expiresAt) {
			delete(a.pending, id)
			a.gate.Revoke(id)
		}
	}
	if a.approvalBusy {
		pendingSession := a.approvalSession
		pendingController := ""
		if pending := a.pending[pendingSession]; pending != nil {
			pendingController = pending.controllerID
		}
		a.approvalMu.Unlock()
		cancel()
		a.log.Warn("session request rejected; another approval is pending",
			"pending_session_id", pendingSession,
			"pending_controller_device_id", pendingController,
			"requested_session_id", env.SessionID,
			"requested_controller_device_id", env.DeviceID,
		)
		a.sendReject(env, "Another remote approval is already pending.")
		return errors.New("remote approval is already pending")
	}
	fp := ""
	if strings.TrimSpace(req.ControllerPublicKey) != "" {
		fp = client.FormatPublicKeyFingerprint(req.ControllerPublicKey)
	}
	defaultPerms := protocol.DefaultAttendedPermissions()
	if policy, err := guestcode.LoadPolicy(guestcode.PolicyPath()); err == nil {
		defaultPerms = policy.DefaultPermissions
	}
	a.approvalBusy = true
	a.approvalSession = env.SessionID
	a.approvalCancel = cancel
	a.pending[env.SessionID] = &pendingApproval{
		controllerID:          env.DeviceID,
		controllerName:        strings.TrimSpace(req.ControllerName),
		controllerOS:          strings.TrimSpace(req.ControllerOS),
		controllerEmail:       strings.TrimSpace(req.ControllerEmail),
		controllerFingerprint: fp,
		transportHint:         protocol.NormalizeSessionTransport(req.Transport),
		permissions:           defaultPerms,
		expiresAt:             time.Now().Add(consent.PromptTimeout + 5*time.Second),
	}
	a.approvalMu.Unlock()

	a.log.Info("awaiting local approval", "session_id", env.SessionID, "controller_device_id", env.DeviceID)
	go func() {
		decision, askErr := a.prompter.Ask(ctx, consent.Request{
			SessionID:             env.SessionID,
			ControllerID:          env.DeviceID,
			ControllerName:        strings.TrimSpace(req.ControllerName),
			ControllerOS:          strings.TrimSpace(req.ControllerOS),
			ControllerEmail:       strings.TrimSpace(req.ControllerEmail),
			ControllerFingerprint: fp,
			TransportHint:         protocol.NormalizeSessionTransport(req.Transport),
			TargetID:              a.localDeviceID(),
			Permissions:           defaultPerms,
		})
		a.finishAttendedApproval(env, ctx, decision, askErr)
		cancel()
	}()
	return nil
}

func (a *agent) finishAttendedApproval(env protocol.Envelope, ctx context.Context, decision consent.Decision, askErr error) {
	a.approvalMu.Lock()
	pending := a.pending[env.SessionID]
	if pending != nil && pending.controllerID != env.DeviceID {
		pending = nil
	}
	if a.approvalSession == env.SessionID {
		a.approvalBusy = false
		a.approvalSession = ""
		a.approvalCancel = nil
	}
	if pending != nil {
		if decision.Allowed && askErr == nil && ctx.Err() == nil {
			pending.approved = true
			pending.permissions = decision.Normalized().Permissions
			pending.expiresAt = time.Now().Add(consent.PromptTimeout - 5*time.Second)
		} else {
			delete(a.pending, env.SessionID)
			pending = nil
		}
	}
	var offer *protocol.Envelope
	approved := pending != nil && pending.approved
	if approved {
		if a.gate == nil {
			a.gate = unattended.NewGate()
		}
		a.gate.Approve(env.SessionID, env.DeviceID)
		offer = pending.offer
		pending.offer = nil
	}
	a.approvalMu.Unlock()

	if errors.Is(ctx.Err(), context.Canceled) {
		if approved {
			a.gate.Revoke(env.SessionID)
		}
		return
	}
	if !approved {
		reason := "The remote user declined the session."
		if askErr != nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "Remote approval timed out or is unavailable."
		}
		a.sendReject(env, reason)
		a.log.Info("session request denied", "session_id", env.SessionID, "reason", reason)
		return
	}

	if err := a.acceptApprovedRequest(env, protocol.SessionModeAttended); err != nil {
		a.gate.Revoke(env.SessionID)
		a.cancelApproval(env.SessionID)
		a.log.Error("send session approval", "session_id", env.SessionID, "err", err)
		return
	}
	if offer != nil {
		a.offerMu.Lock()
		aerr := a.handleOfferLocked(*offer)
		a.offerMu.Unlock()
		if aerr != nil {
			a.log.Error("handle approved offer", "session_id", env.SessionID, "err", aerr)
		}
	}
}

func (a *agent) acceptTrustedRequest(env protocol.Envelope, mode string) error {
	return a.acceptTrustedRequestWithPayload(env, mode, protocol.SessionRequestPayload{})
}

func (a *agent) acceptTrustedRequestWithPayload(env protocol.Envelope, mode string, req protocol.SessionRequestPayload) error {
	if a.signalConn() == nil {
		return errors.New("signaling connection is not ready")
	}
	if a.gate == nil {
		a.gate = unattended.NewGate()
	}
	fp := ""
	if strings.TrimSpace(req.ControllerPublicKey) != "" {
		fp = client.FormatPublicKeyFingerprint(req.ControllerPublicKey)
	}
	a.approvalMu.Lock()
	if a.pending == nil {
		a.pending = make(map[string]*pendingApproval)
	}
	a.pending[env.SessionID] = &pendingApproval{
		controllerID:          env.DeviceID,
		controllerName:        strings.TrimSpace(req.ControllerName),
		controllerOS:          strings.TrimSpace(req.ControllerOS),
		controllerEmail:       strings.TrimSpace(req.ControllerEmail),
		controllerFingerprint: fp,
		transportHint:         protocol.NormalizeSessionTransport(req.Transport),
		permissions:           protocol.DefaultAttendedPermissions(),
		approved:              true,
		expiresAt:             time.Now().Add(30 * time.Second),
	}
	a.approvalMu.Unlock()

	a.gate.Approve(env.SessionID, env.DeviceID)
	if err := a.acceptApprovedRequest(env, mode); err != nil {
		a.gate.Revoke(env.SessionID)
		a.cancelApproval(env.SessionID)
		return err
	}
	return nil
}

func (a *agent) peekPendingMeta(sessionID, controllerID string) (name, osName, email, fingerprint string) {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return "", "", "", ""
	}
	return pending.controllerName, pending.controllerOS, pending.controllerEmail, pending.controllerFingerprint
}

func (a *agent) acceptApprovedRequest(env protocol.Envelope, mode string) error {
	if a.signalConn() == nil {
		return errors.New("signaling connection is not ready")
	}
	codecs := a.videoCodecCapabilities()
	payload := protocol.SessionAcceptPayload{Accepted: true, VideoCodecs: codecs}
	if len(codecs) > 0 {
		payload.VideoCodec = codecs[0]
	}
	reply, err := protocol.NewEnvelope(protocol.TypeSessionAccept, env.SessionID, a.localDeviceID(), env.DeviceID, payload)
	if err != nil {
		return err
	}
	if err := a.sendSignal(reply); err != nil {
		a.gate.Revoke(env.SessionID)
		return err
	}
	a.log.Info("session request approved", "session_id", env.SessionID, "mode", mode, "controller_device_id", env.DeviceID)
	a.startICEPrefetch(env.SessionID)
	return nil
}

func (a *agent) holdOfferForApproval(env protocol.Envelope) bool {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[env.SessionID]
	if pending == nil || pending.controllerID != env.DeviceID {
		return false
	}
	if pending.approved && !time.Now().Before(pending.expiresAt) {
		delete(a.pending, env.SessionID)
		a.gate.Revoke(env.SessionID)
		return false
	}
	copyEnv := env
	pending.offer = &copyEnv
	return true
}

func (a *agent) holdICEForApproval(env protocol.Envelope) bool {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[env.SessionID]
	if pending == nil || pending.controllerID != env.DeviceID {
		return false
	}
	if pending.approved && !time.Now().Before(pending.expiresAt) {
		delete(a.pending, env.SessionID)
		a.gate.Revoke(env.SessionID)
		return false
	}
	pending.ice = append(pending.ice, env)
	return true
}

func (a *agent) takePendingForOffer(sessionID, controllerID string) ([]protocol.Envelope, protocol.Permissions) {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return nil, protocol.AllPermissions()
	}
	permissions := pending.permissions.OrAllWhenEmpty()
	delete(a.pending, sessionID)
	return append([]protocol.Envelope(nil), pending.ice...), permissions
}

func (a *agent) cancelApproval(sessionID string) {
	a.approvalMu.Lock()
	var cancel context.CancelFunc
	if sessionID == "" || a.approvalSession == sessionID {
		cancel = a.approvalCancel
		a.approvalSession = ""
		a.approvalCancel = nil
		a.approvalBusy = false
	}
	if sessionID == "" {
		clear(a.pending)
	} else {
		delete(a.pending, sessionID)
	}
	a.approvalMu.Unlock()
	if sessionID != "" {
		a.clearSessionTransport(sessionID)
	} else {
		a.clearSessionTransport("")
	}
	if cancel != nil {
		cancel()
	}
}
