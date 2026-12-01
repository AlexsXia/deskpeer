package securemsg

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"

	"syngnat.top/deskpeer/internal/identity"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := id.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	context := "session-1:device-1"
	encoded, err := Encrypt(bundle, []byte("correct horse battery staple"), context)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := Decrypt(id, encoded, context)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plaintext, []byte("correct horse battery staple")) {
		t.Fatalf("plaintext = %q", plaintext)
	}
	if _, err := Decrypt(id, encoded, "different-context"); err == nil {
		t.Fatal("context mismatch was accepted")
	}
}

func TestEncryptDecryptWrongIdentity(t *testing.T) {
	first, _ := identity.Generate()
	second, _ := identity.Generate()
	bundle, _ := first.PublicBundle()
	encoded, err := Encrypt(bundle, []byte("secret"), "ctx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(second, encoded, "ctx"); err == nil {
		t.Fatal("wrong identity decrypted message")
	}
}

func TestDecryptRejectsMalformedNonceAndShortCiphertextWithoutPanic(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := id.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	valid, err := Encrypt(bundle, []byte("012345"), "ctx")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawStdEncoding.DecodeString(valid)
	if err != nil {
		t.Fatal(err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	for _, badNonce := range []string{"", base64.RawStdEncoding.EncodeToString([]byte{1, 2, 3}), base64.RawStdEncoding.EncodeToString(make([]byte, 32))} {
		bad := env
		bad.Nonce = badNonce
		data, _ := json.Marshal(bad)
		encoded := base64.RawStdEncoding.EncodeToString(data)
		if _, err := Decrypt(id, encoded, "ctx"); err == nil {
			t.Fatalf("expected error for malformed nonce %q", badNonce)
		}
	}
	shortCT := env
	shortCT.Ciphertext = base64.RawStdEncoding.EncodeToString([]byte{1, 2, 3})
	data, _ := json.Marshal(shortCT)
	if _, err := Decrypt(id, base64.RawStdEncoding.EncodeToString(data), "ctx"); err == nil {
		t.Fatal("expected error for short ciphertext")
	}
}
