package unattended

import (
	"errors"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/securemsg"
)

var (
	ErrInvalidCredential = errors.New("unattended credentials are invalid")
	ErrExternalDisabled  = errors.New("external unattended access is disabled")
)

// VerifyEncrypted decrypts a controller's PIN using the target device's
// X25519 identity, verifies it against the local Argon2id hash, and binds the
// ciphertext to the session and both device IDs.
func VerifyEncrypted(statePath string, target *identity.Identity, encrypted, sessionID, controllerID, targetID string) error {
	return VerifyEncryptedForController(statePath, target, encrypted, sessionID, controllerID, targetID, false)
}

// VerifyEncryptedForController verifies an encrypted unattended PIN for either
// a same-account controller (external=false) or an external guest controller
// (external=true).
func VerifyEncryptedForController(statePath string, target *identity.Identity, encrypted, sessionID, controllerID, targetID string, external bool) error {
	if target == nil {
		return ErrInvalidCredential
	}
	state, err := Load(statePath)
	if err != nil {
		return err
	}
	if !state.Enabled || state.PasswordHash == "" {
		return ErrInvalidCredential
	}
	if external && !state.ExternalAllowed() {
		return ErrExternalDisabled
	}
	context := securemsg.SessionContext(sessionID, controllerID, targetID)
	plaintext, err := securemsg.Decrypt(target, encrypted, context)
	if err != nil {
		return ErrInvalidCredential
	}
	defer func() {
		for i := range plaintext {
			plaintext[i] = 0
		}
	}()
	pin := string(plaintext)
	if err := ValidatePIN(pin); err != nil {
		return ErrInvalidCredential
	}
	ok, err := auth.VerifyPassword(state.PasswordHash, pin)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidCredential
	}
	return nil
}
