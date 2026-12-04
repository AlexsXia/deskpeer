package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
)

func TestBuildSessionRequestPayload(t *testing.T) {
	target, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := target.PublicBundle()
	if err != nil {
		t.Fatal(err)
	}
	device := client.Device{ID: "target-1", PublicKey: bundle}

	attended, err := buildSessionRequestPayload(device, "session-1", "controller-1", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if attended.Mode != protocol.SessionModeAttended || attended.Unattended != "" {
		t.Fatalf("attended payload = %+v", attended)
	}

	trusted, err := buildSessionRequestPayload(device, "session-1", "controller-1", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if trusted.Mode != protocol.SessionModeTrusted || trusted.Unattended != "" {
		t.Fatalf("trusted payload = %+v", trusted)
	}

	const pin = "012345"
	payload, err := buildSessionRequestPayload(device, "session-1", "controller-1", pin, true)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Mode != protocol.SessionModeUnattended || payload.Unattended == "" {
		t.Fatalf("unattended payload = %+v", payload)
	}
	context := securemsg.SessionContext("session-1", "controller-1", "target-1")
	plaintext, err := securemsg.Decrypt(target, payload.Unattended, context)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plaintext, []byte(pin)) {
		t.Fatalf("decrypted PIN = %q", plaintext)
	}

	for _, invalid := range []string{"12345", "1234567", "12345a"} {
		if _, err := buildSessionRequestPayload(device, "session-1", "controller-1", invalid, false); err == nil {
			t.Fatalf("invalid PIN %q accepted", invalid)
		}
	}
	if _, err := buildSessionRequestPayload(client.Device{ID: "target-2"}, "session-1", "controller-1", pin, false); err == nil {
		t.Fatal("device without public key accepted")
	}
}

func TestFormatSignalingError(t *testing.T) {
	origLocale := appLocale
	t.Cleanup(func() { appLocale = origLocale })

	appLocale = func() string { return "zh-Hans" }
	gotZh := formatSignalingError(" target device is offline ")
	if gotZh == "target device is offline" || gotZh == "" {
		t.Fatalf("expected localized zh offline guidance, got %q", gotZh)
	}

	appLocale = func() string { return "en" }
	gotEn := formatSignalingError("target device is offline")
	if gotEn != "Target device is offline (not connected to the signaling server). Check the remote PC's network, proxy, or DeskPeer status." {
		t.Fatalf("unexpected en offline guidance: %q", gotEn)
	}

	if other := formatSignalingError(" some other error "); other != "some other error" {
		t.Fatalf("unexpected passthrough error: %q", other)
	}
}

func TestClearLocalDeviceIdentityPreservesDiskWhenIncomplete(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "identity.json")
	t.Setenv("DESKPEER_CONTROLLER_IDENTITY_PATH", idPath)

	valid, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	valid.DeviceID = "dev-valid"
	if err := valid.Save(idPath); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(idPath)
	if err != nil {
		t.Fatal(err)
	}

	a := &app{
		identity: &identity.Identity{DeviceID: "dev-controller-0000"},
	}
	a.clearLocalDeviceIdentity()

	after, err := os.ReadFile(idPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("clearLocalDeviceIdentity overwrote valid identity.json on disk")
	}
}

func TestLoadIdentityAutoRecoversCorruptedFile(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "identity.json")
	t.Setenv("DESKPEER_CONTROLLER_IDENTITY_PATH", idPath)

	zeroJSON := "{\n  \"ed25519_private\": \"\",\n  \"ed25519_public\": \"\",\n  \"x25519_private\": \"\",\n  \"x25519_public\": \"\",\n  \"created_at\": \"0001-01-01T00:00:00Z\"\n}"
	if err := os.WriteFile(idPath, []byte(zeroJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	id, err := loadIdentity()
	if err != nil {
		t.Fatalf("loadIdentity failed to recover: %v", err)
	}
	if err := id.Validate(); err != nil {
		t.Fatalf("recovered identity is invalid: %v", err)
	}
	if _, err := os.Stat(idPath + ".corrupt"); err != nil {
		t.Fatalf("expected .corrupt quarantine file: %v", err)
	}
}

func TestActionableIdentityAndSecurityErrorsLocalized(t *testing.T) {
	origLocale := appLocale
	t.Cleanup(func() { appLocale = origLocale })

	cases := []struct {
		name      string
		fn        func() string
		wantEnSub string
		wantZhSub string
	}{
		{
			name:      "readable_identity_incomplete",
			fn:        func() string { return readableError(identity.ErrIncomplete) },
			wantEnSub: "Restart DeskPeer to regenerate it automatically",
			wantZhSub: "重启 DeskPeer 即可自动重建",
		},
		{
			name:      "readable_identity_io",
			fn:        func() string { return readableError(errors.New("read identity: permission denied")) },
			wantEnSub: "Check disk permissions for the DeskPeer config folder",
			wantZhSub: "检查 DeskPeer 配置目录的读写权限",
		},
		{
			name:      "readable_target_missing_key",
			fn:        func() string { return readableError(errors.New("target device has no encryption key")) },
			wantEnSub: "Restart DeskPeer on the remote computer",
			wantZhSub: "请重启对方电脑上的 DeskPeer 后重试连接",
		},
		{
			name:      "answer_missing_signing_key",
			fn:        func() string { return formatSessionAnswerError(errors.New("verify DTLS fingerprint: target device is missing signing key")) },
			wantEnSub: "Restart DeskPeer on the remote computer",
			wantZhSub: "请重启对方电脑上的 DeskPeer 后重试连接",
		},
		{
			name:      "answer_dtls_mismatch",
			fn:        func() string { return formatSessionAnswerError(fmt.Errorf("verify DTLS fingerprint: %w", errors.New("DTLS fingerprint signature mismatch"))) },
			wantEnSub: "Restart DeskPeer on both devices",
			wantZhSub: "请重启本机和目标电脑上的 DeskPeer 后重新连接",
		},
		{
			name:      "sign_offer_invalid_identity",
			fn:        func() string { return formatSessionSignOfferError(errors.New("invalid ed25519 private key")) },
			wantEnSub: "Restart DeskPeer to regenerate it automatically",
			wantZhSub: "重启 DeskPeer 即可自动重建",
		},
		{
			name:      "signaling_reject_dtls_mismatch",
			fn:        func() string { return formatSignalingError("Session security verification failed (DTLS fingerprint mismatch).") },
			wantEnSub: "Restart DeskPeer on both devices",
			wantZhSub: "请重启本机和目标电脑上的 DeskPeer 后重新连接",
		},
		{
			name:      "signaling_reject_remote_auth_expired",
			fn:        func() string { return formatSignalingError("Remote device authentication expired. Sign in again on the target PC.") },
			wantEnSub: "Sign in again on the remote computer",
			wantZhSub: "请在目标电脑上重新登录 DeskPeer 后再连接",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			appLocale = func() string { return "en" }
			gotEn := tc.fn()
			if !strings.Contains(gotEn, tc.wantEnSub) {
				t.Fatalf("en = %q, want substring %q", gotEn, tc.wantEnSub)
			}
			appLocale = func() string { return "zh-Hans" }
			gotZh := tc.fn()
			if !strings.Contains(gotZh, tc.wantZhSub) {
				t.Fatalf("zh-Hans = %q, want substring %q", gotZh, tc.wantZhSub)
			}
		})
	}
}
