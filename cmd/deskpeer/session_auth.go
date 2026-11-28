package main

import (
	"errors"
	"fmt"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
	"syngnat.top/deskpeer/internal/unattended"
)

var sessionCapabilities = []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic"}

func buildSessionRequestPayload(target client.Device, sessionID, localID, password string) (protocol.SessionRequestPayload, error) {
	payload := protocol.SessionRequestPayload{
		Mode:         protocol.SessionModeAttended,
		Capabilities: sessionCapabilities,
	}
	if password == "" {
		return payload, nil
	}
	if len(password) < unattended.MinPasswordLength {
		return protocol.SessionRequestPayload{}, fmt.Errorf("unattended password must be at least %d characters", unattended.MinPasswordLength)
	}
	if target.PublicKey == "" {
		return protocol.SessionRequestPayload{}, errors.New("target device has no encryption key")
	}
	encrypted, err := securemsg.Encrypt(target.PublicKey, []byte(password), securemsg.SessionContext(sessionID, localID, target.ID))
	if err != nil {
		return protocol.SessionRequestPayload{}, err
	}
	payload.Mode = protocol.SessionModeUnattended
	payload.Unattended = encrypted
	return payload, nil
}
