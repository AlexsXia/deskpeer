package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/natprobe"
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
	sessionKind           string
	initialCwd            string
	monitorIndex          int
	permissions           protocol.Permissions
	trusted               bool
	approved              bool
	expiresAt             time.Time
	offer                 *protocol.Envelope
	ice                   []protocol.Envelope
}

func isViewOnlyPermissions(p protocol.Permissions) bool {
	return p.Screen && !p.AgentCLI &&
		!p.Mouse && !p.Keyboard && !p.Clipboard && !p.ClipboardFiles &&
		!p.Files && !p.AudioSystem && !p.AudioMic && !p.Terminal
}

func intersectPermissions(base protocol.Permissions, requested *protocol.Permissions) protocol.Permissions {
	b := sanitizeClipboardFilesPermission(base.Normalized())
	b.Screen = true
	if requested == nil {
		return b
	}
	r := sanitizeClipboardFilesPermission(requested.Normalized())
	return protocol.Permissions{
		Screen:         true,
		Mouse:          b.Mouse && r.Mouse,
		Keyboard:       b.Keyboard && r.Keyboard,
		Clipboard:      b.Clipboard && r.Clipboard,
		Files:          b.Files && r.Files,
		AudioSystem:    b.AudioSystem && r.AudioSystem,
		AudioMic:       b.AudioMic && r.AudioMic,
		ClipboardFiles: b.ClipboardFiles && r.ClipboardFiles,
		Terminal:       b.Terminal && r.Terminal,
	}
}

func (a *agent) startAttendedApproval(env protocol.Envelope) error {
	return a.startAttendedApprovalWithPayload(env, protocol.SessionRequestPayload{})
}

func (a *agent) startAttendedApprovalWithPayload(env protocol.Envelope, req protocol.SessionRequestPayload) error {
	isGuest := strings.HasPrefix(env.DeviceID, "guest-")
	if isGuest && a.isGuestCodeLocked() {
		a.sendReject(env, "Guest share code is locked; generate a new code on the host.")
		return errors.New("guest share code is locked")
	}
	if err := a.validateSessionKindRequest(env, req); err != nil {
		return err
	}
	sessionKind := protocol.NormalizeSessionKind(req.SessionKind)
	var initialPerms protocol.Permissions
	if sessionKind == protocol.SessionKindAgent {
		initialPerms = protocol.AgentOnlyPermissions()
	} else if sessionKind == protocol.SessionKindShell {
		initialPerms = protocol.ShellOnlyPermissions()
	} else if sessionKind == protocol.SessionKindFiles {
		initialPerms = protocol.FilesOnlyPermissions()
	} else {
		defaultPerms := protocol.DefaultAttendedPermissions()
		if isGuest {
			if policy, err := guestcode.LoadPolicy(guestcode.PolicyPathFor(a.guestCodePathOrDefault())); err == nil {
				defaultPerms = policy.DefaultPermissions
			}
		}
		initialPerms = intersectPermissions(defaultPerms, req.RequestedPermissions)
	}

	var fp string
	if !isGuest {
		verifyCtx, verifyCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if pubKey, ok := a.controllerPublicKey(verifyCtx, env.DeviceID, false); ok && strings.TrimSpace(pubKey) != "" {
			fp = client.FormatPublicKeyFingerprint(pubKey)
		}
		verifyCancel()
		if a.isTrustedController(env.DeviceID) {
			trustedReq := req
			trustedReq.RequestedPermissions = &initialPerms
			return a.acceptTrustedRequestWithPayload(env, protocol.SessionModeAttended, trustedReq)
		}
	}

	if a.prompter == nil {
		reason := "Local approval is unavailable on this device."
		if isHeadlessAgentMode() {
			reason = "Headless host has no display for local approval; connect with the same account or an unattended PIN."
		}
		a.sendReject(env, reason)
		return consent.ErrDialogUnavailable
	}
	if a.signalConn() == nil {
		a.sendReject(env, "Signaling connection is not ready.")
		return errors.New("signaling connection is not ready")
	}
	monitorIdx := -1
	if req.MonitorIndex != nil {
		monitorIdx = *req.MonitorIndex
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.approvalMu.Lock()
	if a.pending == nil {
		a.pending = make(map[string]*pendingApproval)
	}
	now := time.Now()
	for id, pending := range a.pending {
		if !pending.expiresAt.IsZero() && !now.Before(pending.expiresAt) {
			delete(a.pending, id)
			a.gate.Revoke(id)
		}
	}
	var replacedCancel context.CancelFunc
	if a.approvalBusy {
		pendingSession := a.approvalSession
		pending := a.pending[pendingSession]
		pendingController := ""
		if pending != nil {
			pendingController = pending.controllerID
		}
		if pending == nil || pendingController == env.DeviceID {
			replacedCancel = a.approvalCancel
			if pendingSession != "" {
				delete(a.pending, pendingSession)
				a.gate.Revoke(pendingSession)
			}
			a.approvalBusy = false
			a.approvalSession = ""
			a.approvalCancel = nil
			a.log.Info("replacing stale or same-controller pending approval",
				"previous_session_id", pendingSession,
				"controller_device_id", env.DeviceID,
				"new_session_id", env.SessionID,
			)
		} else {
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
		sessionKind:           sessionKind,
		initialCwd:            strings.TrimSpace(req.InitialCwd),
		monitorIndex:          monitorIdx,
		permissions:           initialPerms,
	}
	a.approvalMu.Unlock()
	if replacedCancel != nil {
		replacedCancel()
	}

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
			SessionKind:           sessionKind,
			TargetID:              a.localDeviceID(),
			Permissions:           initialPerms,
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
	viewOnlyRejected := false
	rejectedKind := protocol.SessionKindDesktop
	if pending != nil {
		if decision.Allowed && askErr == nil && ctx.Err() == nil {
			if (pending.sessionKind == protocol.SessionKindAgent || pending.sessionKind == protocol.SessionKindShell || pending.sessionKind == protocol.SessionKindFiles) && isViewOnlyPermissions(decision.Permissions) {
				viewOnlyRejected = true
				rejectedKind = pending.sessionKind
				delete(a.pending, env.SessionID)
				pending = nil
			} else {
				pending.approved = true
				switch pending.sessionKind {
				case protocol.SessionKindAgent:
					pending.permissions = protocol.AgentOnlyPermissions()
				case protocol.SessionKindShell:
					pending.permissions = protocol.ShellOnlyPermissions()
				case protocol.SessionKindFiles:
					pending.permissions = protocol.FilesOnlyPermissions()
				default:
					pending.permissions = sanitizeClipboardFilesPermission(decision.Normalized().Permissions)
				}
				pending.expiresAt = time.Now().Add(30 * time.Second)
			}
		} else {
			delete(a.pending, env.SessionID)
			pending = nil
		}
	}
	var offer *protocol.Envelope
	approved := pending != nil && pending.approved
	pendingKind := protocol.SessionKindDesktop
	if pending != nil {
		pendingKind = protocol.NormalizeSessionKind(pending.sessionKind)
	}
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
		if viewOnlyRejected {
			switch rejectedKind {
			case protocol.SessionKindShell:
				reason = "View-only approval is not supported for Remote Shell sessions."
			case protocol.SessionKindFiles:
				reason = "View-only approval is not supported for File Transfer sessions."
			default:
				reason = "View-only approval is not supported for Agent CLI sessions."
			}
		} else if askErr != nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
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
	if !strings.HasPrefix(env.DeviceID, "guest-") && decision.TrustController && pendingKind != protocol.SessionKindAgent && pendingKind != protocol.SessionKindShell && pendingKind != protocol.SessionKindFiles {
		a.markTrustedController(env.DeviceID)
	}
	if strings.HasPrefix(env.DeviceID, "guest-") {
		a.markGuestCodeLockedIfNeeded()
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
	if mode == protocol.SessionModeTrusted {
		if err := a.validateSessionKindRequest(env, req); err != nil {
			return err
		}
	}
	if a.signalConn() == nil {
		return errors.New("signaling connection is not ready")
	}
	if a.gate == nil {
		a.gate = unattended.NewGate()
	}
	fp := ""
	if !strings.HasPrefix(env.DeviceID, "guest-") {
		verifyCtx, verifyCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if pubKey, ok := a.controllerPublicKey(verifyCtx, env.DeviceID, false); ok && strings.TrimSpace(pubKey) != "" {
			fp = client.FormatPublicKeyFingerprint(pubKey)
		}
		verifyCancel()
	}
	sessionKind := protocol.NormalizeSessionKind(req.SessionKind)
	perms := intersectPermissions(protocol.DefaultAttendedPermissions(), req.RequestedPermissions)
	trusted := !strings.HasPrefix(env.DeviceID, "guest-")
	if sessionKind == protocol.SessionKindAgent {
		perms = protocol.AgentOnlyPermissions()
		// Preserve owner trust only for same-account SessionModeTrusted so
		// owner root management works, while never elevating locally-trusted
		// attended controllers and keeping auto-unlock disabled for agentOnly.
		trusted = trusted && mode == protocol.SessionModeTrusted
	} else if sessionKind == protocol.SessionKindShell {
		perms = protocol.ShellOnlyPermissions()
		trusted = trusted && mode == protocol.SessionModeTrusted
	} else if sessionKind == protocol.SessionKindFiles {
		perms = protocol.FilesOnlyPermissions()
		trusted = trusted && mode == protocol.SessionModeTrusted
	}
	monitorIdx := -1
	if req.MonitorIndex != nil {
		monitorIdx = *req.MonitorIndex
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
		sessionKind:           sessionKind,
		initialCwd:            strings.TrimSpace(req.InitialCwd),
		monitorIndex:          monitorIdx,
		permissions:           perms,
		trusted:               trusted,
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

func (a *agent) peekPendingSessionKind(sessionID, controllerID string) string {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return protocol.SessionKindDesktop
	}
	return protocol.NormalizeSessionKind(pending.sessionKind)
}

// peekPendingForOffer returns the approved session kind and permissions along
// with whether a matching pending approval exists, allowing handleOfferLocked
// to fail closed if approval metadata is missing.
func (a *agent) peekPendingForOffer(sessionID, controllerID string) (string, protocol.Permissions, bool) {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID || !pending.approved {
		return "", protocol.Permissions{}, false
	}
	kind := protocol.NormalizeSessionKind(pending.sessionKind)
	if kind == protocol.SessionKindAgent {
		return kind, protocol.AgentOnlyPermissions(), true
	}
	if kind == protocol.SessionKindShell {
		return kind, protocol.ShellOnlyPermissions(), true
	}
	if kind == protocol.SessionKindFiles {
		return kind, protocol.FilesOnlyPermissions(), true
	}
	return kind, sanitizeClipboardFilesPermission(pending.permissions.OrAllWhenEmpty()), true
}

func (a *agent) peekPendingPermissions(sessionID, controllerID string) protocol.Permissions {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return protocol.AllPermissions()
	}
	if pending.sessionKind == protocol.SessionKindAgent {
		return protocol.AgentOnlyPermissions()
	}
	if pending.sessionKind == protocol.SessionKindShell {
		return protocol.ShellOnlyPermissions()
	}
	if pending.sessionKind == protocol.SessionKindFiles {
		return protocol.FilesOnlyPermissions()
	}
	return sanitizeClipboardFilesPermission(pending.permissions.OrAllWhenEmpty())
}

func (a *agent) peekPendingMonitor(sessionID, controllerID string) int {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return -1
	}
	return pending.monitorIndex
}

func (a *agent) peekPendingInitialCwd(sessionID, controllerID string) string {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	pending := a.pending[sessionID]
	if pending == nil || pending.controllerID != controllerID {
		return ""
	}
	return pending.initialCwd
}

func (a *agent) markSessionAutoUnlockTrusted(sessionID, controllerID string) {
	if a == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(controllerID) == "" || strings.HasPrefix(controllerID, "guest-") {
		return
	}
	a.approvalMu.Lock()
	if a.autoUnlockTrusted == nil {
		a.autoUnlockTrusted = make(map[string]string)
	}
	a.autoUnlockTrusted[sessionID] = controllerID
	a.approvalMu.Unlock()
}

func (a *agent) clearSessionAutoUnlockTrusted(sessionID string) {
	if a == nil {
		return
	}
	a.approvalMu.Lock()
	if sessionID == "" {
		clear(a.autoUnlockTrusted)
	} else {
		delete(a.autoUnlockTrusted, sessionID)
	}
	a.approvalMu.Unlock()
}

func (a *agent) takeSessionAutoUnlockTrusted(sessionID, controllerID string) bool {
	if a == nil || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(controllerID) == "" || strings.HasPrefix(controllerID, "guest-") {
		return false
	}
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	trusted := false
	if pending := a.pending[sessionID]; pending != nil && pending.controllerID == controllerID && pending.trusted {
		trusted = true
	}
	if a.autoUnlockTrusted[sessionID] == controllerID {
		trusted = true
	}
	delete(a.autoUnlockTrusted, sessionID)
	return trusted
}

func (a *agent) isTrustedController(controllerID string) bool {
	if a == nil || strings.TrimSpace(controllerID) == "" {
		return false
	}
	a.trustedMu.RLock()
	defer a.trustedMu.RUnlock()
	return a.trustedControllers[controllerID]
}

func (a *agent) markTrustedController(controllerID string) {
	if a == nil || strings.TrimSpace(controllerID) == "" {
		return
	}
	a.trustedMu.Lock()
	if a.trustedControllers == nil {
		a.trustedControllers = make(map[string]bool)
	}
	a.trustedControllers[controllerID] = true
	a.trustedMu.Unlock()
}

func (a *agent) acceptApprovedRequest(env protocol.Envelope, mode string) error {
	if a.signalConn() == nil {
		return errors.New("signaling connection is not ready")
	}
	sessionKind := a.peekPendingSessionKind(env.SessionID, env.DeviceID)
	initialCwd := a.peekPendingInitialCwd(env.SessionID, env.DeviceID)
	agentOnly := sessionKind == protocol.SessionKindAgent
	shellOnly := sessionKind == protocol.SessionKindShell
	filesOnly := sessionKind == protocol.SessionKindFiles
	headless := isHeadlessAgentMode() || agentOnly || shellOnly || filesOnly
	var codecs []protocol.VideoCodec
	if !headless {
		support := detectVideoCodecSupportWithLogger(a.log)
		codecs = append([]protocol.VideoCodec(nil), support.codecs...)
		if len(codecs) == 0 && a.log != nil {
			a.log.Warn("session accepted with no RTP video codecs", "session_id", env.SessionID, "reason", support.probeErr)
		}
	}
	localNAT := natprobe.Default().Cached()
	if (localNAT.Type == "" || localNAT.Type == natprobe.TypeUnknown) && !a.forceRelay && a.client != nil {
		if stunURLs := natprobe.DefaultWarmUpSTUNURLs(a.client.BaseURL()); len(stunURLs) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
			localNAT = natprobe.Default().WaitOrCached(ctx, stunURLs, 1000*time.Millisecond)
			cancel()
		}
	}
	payload := protocol.SessionAcceptPayload{
		Accepted:     true,
		Headless:     headless,
		InitialCwd:   initialCwd,
		VideoCodecs:  codecs,
		Capabilities: a.sessionAcceptCapabilities(),
	}
	if agentOnly {
		payload.SessionKind = protocol.SessionKindAgent
	} else if shellOnly {
		payload.SessionKind = protocol.SessionKindShell
	} else if filesOnly {
		payload.SessionKind = protocol.SessionKindFiles
	}
	if localNAT.Type != "" && localNAT.Type != natprobe.TypeUnknown {
		payload.NATType = localNAT.Type
		payload.NATPortStep = localNAT.PortStep
	}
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
	if pending.approved && !pending.expiresAt.IsZero() && !time.Now().Before(pending.expiresAt) {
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
	if pending.approved && !pending.expiresAt.IsZero() && !time.Now().Before(pending.expiresAt) {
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
	var permissions protocol.Permissions
	if pending.sessionKind == protocol.SessionKindAgent {
		permissions = protocol.AgentOnlyPermissions()
	} else if pending.sessionKind == protocol.SessionKindShell {
		permissions = protocol.ShellOnlyPermissions()
	} else if pending.sessionKind == protocol.SessionKindFiles {
		permissions = protocol.FilesOnlyPermissions()
	} else {
		permissions = sanitizeClipboardFilesPermission(pending.permissions.OrAllWhenEmpty())
	}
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
		clear(a.autoUnlockTrusted)
	} else {
		delete(a.pending, sessionID)
		delete(a.autoUnlockTrusted, sessionID)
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
