package main

import (
	"errors"
	"strings"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
	"syngnat.top/deskpeer/internal/unattended"
)

var sessionCapabilities = []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic"}

func resolveSessionUnattended(guestMode bool, guestSessionPIN string, attempt int, unattendedOverride bool, pinOverride string, workbenchUnattended bool, workbenchPIN string) (useUnattended bool, pin string, normalizeWorkbench bool) {
	if attempt > 0 {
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

func formatSignalingError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.EqualFold(trimmed, "target device is offline") {
		return tr("Target device is offline (not connected to the signaling server). Check the remote PC's network, proxy, or DeskPeer status.")
	}
	return trimmed
}
