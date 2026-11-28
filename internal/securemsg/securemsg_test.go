package securemsg

import (
	"bytes"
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
