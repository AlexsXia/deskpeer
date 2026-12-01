package securemsg

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/hkdf"

	"syngnat.top/deskpeer/internal/identity"
)

const Version = 1

// SessionContext binds an encrypted unattended credential to one session and
// the two participating devices. Both peers must derive the same value.
func SessionContext(sessionID, controllerID, targetID string) string {
	return sessionID + ":" + controllerID + ":" + targetID
}

type Envelope struct {
	Version    int    `json:"version"`
	Ephemeral  string `json:"ephemeral"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func Encrypt(publicBundle string, plaintext []byte, context string) (string, error) {
	var bundle identity.PublicBundle
	if err := json.Unmarshal([]byte(publicBundle), &bundle); err != nil {
		return "", errors.New("device public key is invalid")
	}
	publicBytes, err := base64.RawStdEncoding.DecodeString(bundle.X25519)
	if err != nil || len(publicBytes) != 32 {
		return "", errors.New("device X25519 public key is invalid")
	}
	remote, err := ecdh.X25519().NewPublicKey(publicBytes)
	if err != nil {
		return "", errors.New("device X25519 public key is invalid")
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	shared, err := ephemeral.ECDH(remote)
	if err != nil {
		return "", fmt.Errorf("derive shared secret: %w", err)
	}
	key, err := deriveKey(shared, context)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(context))
	envelope := Envelope{
		Version:    Version,
		Ephemeral:  base64.RawStdEncoding.EncodeToString(ephemeral.PublicKey().Bytes()),
		Nonce:      base64.RawStdEncoding.EncodeToString(nonce),
		Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext),
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(data), nil
}

func Decrypt(id *identity.Identity, encoded, context string) ([]byte, error) {
	if id == nil {
		return nil, errors.New("identity is required")
	}
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("encrypted message is invalid")
	}
	var envelope Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Version != Version {
		return nil, errors.New("encrypted message is invalid")
	}
	ephemeralBytes, err := base64.RawStdEncoding.DecodeString(envelope.Ephemeral)
	if err != nil || len(ephemeralBytes) != 32 {
		return nil, errors.New("encrypted message is invalid")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(envelope.Nonce)
	if err != nil {
		return nil, errors.New("encrypted message is invalid")
	}
	ciphertext, err := base64.RawStdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return nil, errors.New("encrypted message is invalid")
	}
	local, err := id.EncryptionKey()
	if err != nil {
		return nil, err
	}
	remote, err := ecdh.X25519().NewPublicKey(ephemeralBytes)
	if err != nil {
		return nil, errors.New("encrypted message is invalid")
	}
	shared, err := local.ECDH(remote)
	if err != nil {
		return nil, errors.New("encrypted message is invalid")
	}
	key, err := deriveKey(shared, context)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() || len(ciphertext) < gcm.Overhead() {
		return nil, errors.New("encrypted message is invalid")
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(context))
	if err != nil {
		return nil, errors.New("encrypted message authentication failed")
	}
	return plaintext, nil
}

func deriveKey(shared []byte, context string) ([]byte, error) {
	reader := hkdf.New(sha256.New, shared, nil, []byte("deskpeer-unattended-v1\x00"+context))
	key := make([]byte, 32)
	if _, err := reader.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}
