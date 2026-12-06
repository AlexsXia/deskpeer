package main

import (
	"errors"
	"strings"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
	"syngnat.top/deskpeer/internal/unattended"
)

var sessionCapabilities = []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic"}

func resolveSessionUnattended(guestMode bool, guestSessionPIN string, attempt int, unattendedOverride bool, pinOverride string, workbenchUnattended bool, workbenchPIN string) (useUnattended bool, pin string, normalizeWorkbench bool) {
	if attempt > 0 || unattendedOverride || strings.TrimSpace(pinOverride) != "" {
		return unattendedOverride, unattended.NormalizePIN(pinOverride), false
	}
	if guestMode {
		pin = unattended.NormalizePIN(guestSessionPIN)
		return pin != "", pin, false
	}
	return workbenchUnattended, unattended.NormalizePIN(workbenchPIN), true
}

func buildSessionRequestPayload(target client.Device, sessionID, localID, pin string, trusted bool) (protocol.SessionRequestPayload, error) {
	payload := protocol.SessionRequestPayload{
		Mode:         protocol.SessionModeAttended,
		Capabilities: sessionCapabilities,
	}
	if trusted {
		payload.Mode = protocol.SessionModeTrusted
	}
	if pin == "" {
		return payload, nil
	}
	if err := unattended.ValidatePIN(pin); err != nil {
		return protocol.SessionRequestPayload{}, err
	}
	if target.PublicKey == "" {
		return protocol.SessionRequestPayload{}, errors.New("target device has no encryption key")
	}
	encrypted, err := securemsg.Encrypt(target.PublicKey, []byte(pin), securemsg.SessionContext(sessionID, localID, target.ID))
	if err != nil {
		return protocol.SessionRequestPayload{}, err
	}
	payload.Mode = protocol.SessionModeUnattended
	payload.Unattended = encrypted
	return payload, nil
}

func formatIdentityOrSecurityError(err error) (string, bool) {
	if err == nil {
		return "", false
	}
	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, identity.ErrIncomplete),
		errors.Is(err, identity.ErrCorrupted),
		strings.Contains(lower, "identity is incomplete"),
		strings.Contains(lower, "identity is corrupted"),
		strings.Contains(lower, "decode identity"),
		strings.Contains(lower, "invalid ed25519 private key"),
		strings.Contains(lower, "invalid x25519 private key"),
		strings.Contains(lower, "identity is required"):
		return tr("Local device identity key is empty or corrupted. Restart DeskPeer to regenerate it automatically; if the issue persists, sign out and sign in again."), true
	case strings.Contains(lower, "read identity"),
		strings.Contains(lower, "create identity"),
		strings.Contains(lower, "write identity"),
		strings.Contains(lower, "sync identity"),
		strings.Contains(lower, "close identity"),
		strings.Contains(lower, "replace identity"),
		strings.Contains(lower, "chmod identity"),
		strings.Contains(lower, "save identity"):
		return tr("Could not read or save the local device identity file. Check disk permissions for the DeskPeer config folder, then restart DeskPeer."), true
	case strings.Contains(lower, "target device has no encryption key"),
		strings.Contains(lower, "target device is missing signing key"):
		return tr("The remote device's security key is missing or incomplete. Restart DeskPeer on the remote computer, then try connecting again."), true
	case strings.Contains(lower, "dtls fingerprint"),
		strings.Contains(lower, "session security verification failed"),
		strings.Contains(lower, "missing signing key"):
		return tr("Session security signature verification failed. Restart DeskPeer on both devices and try connecting again."), true
	case strings.Contains(lower, "remote device authentication expired"):
		return tr("Remote device authentication expired. Sign in again on the remote computer, then reconnect."), true
	default:
		return "", false
	}
}

func formatSessionAnswerError(err error) string {
	if err == nil {
		return ""
	}
	if msg, ok := formatIdentityOrSecurityError(err); ok {
		return msg
	}
	return tr("Could not apply the remote WebRTC answer: ") + sanitizeServerErrorText(err.Error())
}

func formatSessionSignOfferError(err error) string {
	if err == nil {
		return ""
	}
	if msg, ok := formatIdentityOrSecurityError(err); ok {
		return msg
	}
	return tr("Could not sign the video offer: ") + sanitizeServerErrorText(err.Error())
}

func formatSignalingError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.EqualFold(trimmed, "target device is offline") {
		return tr("Target device is offline (not connected to the signaling server). Check the remote PC's network, proxy, or DeskPeer status.")
	}
	if strings.Contains(trimmed, errSelfControlMsg) {
		return tr(errSelfControlMsg)
	}
	if strings.Contains(trimmed, "External unattended access is disabled on this device.") {
		return tr("External unattended access is disabled on this device.")
	}
	if strings.Contains(strings.ToLower(trimmed), "too many unattended attempts; try again later") {
		return tr("Too many unattended PIN attempts. Please wait and try again.")
	}
	if msg, ok := formatIdentityOrSecurityError(errors.New(trimmed)); ok {
		return msg
	}
	return sanitizeServerErrorText(trimmed)
}
