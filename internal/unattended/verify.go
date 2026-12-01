package unattended

import (
	"errors"

	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/securemsg"
)

var ErrInvalidCredential = errors.New("unattended credentials are invalid")

// VerifyEncrypted decrypts a controller's PIN using the target device's
// X25519 identity, verifies it against the local Argon2id hash, and binds the
// ciphertext to the session and both device IDs.
func VerifyEncrypted(statePath string, target *identity.Identity, encrypted, sessionID, controllerID, targetID string) error {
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
	context := securemsg.SessionContext(sessionID, controllerID, targetID)
	plaintext, err := securemsg.Decrypt(target, encrypted, context)
	if err != nil {
		return ErrInvalidCredential
	}
	pin := string(plaintext)
	for i := range plaintext {
		plaintext[i] = 0
	}
	ok, err := Verify(statePath, pin)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidCredential
	}
	return nil
}
