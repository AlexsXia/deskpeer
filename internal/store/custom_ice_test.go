package store

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

func TestUserCustomICEEncryptedRoundTripAndIsolation(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "deskpeer.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	u1, err := st.CreateUser(ctx, "alice@example.com", "hash-1", "user")
	if err != nil {
		t.Fatalf("create user 1: %v", err)
	}
	u2, err := st.CreateUser(ctx, "bob@example.com", "hash-2", "user")
	if err != nil {
		t.Fatalf("create user 2: %v", err)
	}

	def, err := st.GetUserCustomICE(ctx, u1.ID, "server-master-key")
	if err != nil {
		t.Fatalf("default get: %v", err)
	}
	if def.Mode != CustomICEModeOff {
		t.Fatalf("default mode = %q, want off", def.Mode)
	}

	secret := "super-secret-coturn-hmac-key-2026"
	want := CustomICEConfig{
		Mode:     CustomICEModeCustomOnly,
		STUNURLs: []string{"stun:203.0.113.10:3478"},
		TurnNodes: []CustomTURNNode{{
			Host:       "203.0.113.10",
			Label:      "HK 200M",
			URLs:       []string{"turn:203.0.113.10:3478?transport=udp", "turn:203.0.113.10:3478?transport=tcp"},
			MaxKbps:    160000,
			AuthType:   CustomTURNAuthSecret,
			AuthSecret: secret,
		}},
	}
	saved, err := st.SetUserCustomICE(ctx, u1.ID, want, "server-master-key")
	if err != nil {
		t.Fatalf("set custom ICE: %v", err)
	}
	if saved.UpdatedAt.IsZero() {
		t.Fatal("expected UpdatedAt to be populated")
	}

	// Verify ciphertext stored in SQLite does not contain plaintext secret.
	var rawEnc []byte
	if err := st.db.QueryRowContext(ctx, `SELECT payload_enc FROM user_custom_ice WHERE user_id = ?`, u1.ID).Scan(&rawEnc); err != nil {
		t.Fatalf("read raw ciphertext: %v", err)
	}
	if bytes.Contains(rawEnc, []byte(secret)) {
		t.Fatal("stored payload_enc must not contain plaintext TURN secret")
	}

	// Round-trip decrypt with right key.
	got, err := st.GetUserCustomICE(ctx, u1.ID, "server-master-key")
	if err != nil {
		t.Fatalf("get custom ICE: %v", err)
	}
	if got.Mode != want.Mode || len(got.TurnNodes) != 1 || got.TurnNodes[0].AuthSecret != secret || got.TurnNodes[0].MaxKbps != 160000 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}

	// Wrong encryption key must fail decryption.
	if _, err := st.GetUserCustomICE(ctx, u1.ID, "wrong-master-key"); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}

	// Swapping ciphertext to another user's row must fail AAD verification.
	if _, err := decryptCustomICEPayload(u2.ID, rawEnc, "server-master-key"); err == nil {
		t.Fatal("expected AAD verification failure for mismatched user ID")
	}

	// Delete resets back to off.
	if err := st.DeleteUserCustomICE(ctx, u1.ID); err != nil {
		t.Fatalf("delete custom ICE: %v", err)
	}
	after, err := st.GetUserCustomICE(ctx, u1.ID, "server-master-key")
	if err != nil || after.Mode != CustomICEModeOff || len(after.TurnNodes) != 0 {
		t.Fatalf("expected off after delete, got %+v (err=%v)", after, err)
	}
}
