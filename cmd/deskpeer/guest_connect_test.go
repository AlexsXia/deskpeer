package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
)

func withGuestTestLocale(t *testing.T, locale string) {
	t.Helper()
	origLocale := appLocale
	appLocale = func() string { return locale }
	t.Cleanup(func() { appLocale = origLocale })
}

func TestFinishGuestJoinClearsBusyBeforeStartingSession(t *testing.T) {
	a := &app{
		busy:               true,
		guestCodeInput:     "123456789",
		guestCodeSelection: textInputSelection{Caret: 5, Pending: true},
	}
	started := false
	a.finishGuestJoin(client.GuestJoin{
		DeviceID: "guest-1",
		Target:   client.Device{ID: "target-1"},
	}, func() {
		if a.busy {
			t.Fatal("session started while connect was still busy")
		}
		started = true
	})

	if !started {
		t.Fatal("session was not started")
	}
	if a.busy {
		t.Fatal("connect remained busy")
	}
	if !a.guestMode || a.guestLocalID != "guest-1" || a.guestTarget.ID != "target-1" {
		t.Fatalf("guest state = mode:%v local:%q target:%q", a.guestMode, a.guestLocalID, a.guestTarget.ID)
	}
	if a.guestCodeInput != "" || a.guestCodeSelection.Pending {
		t.Fatalf("remote code was not cleared: input=%q selection=%+v", a.guestCodeInput, a.guestCodeSelection)
	}
	if a.status != "Connecting…" {
		t.Fatalf("status = %q", a.status)
	}
}

func TestConnectGuestCodeRejectsShortCodeWithoutServerCall(t *testing.T) {
	withGuestTestLocale(t, "en")
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := &app{
		client:         client.New(srv.URL),
		guestClient:    client.New(srv.URL),
		guestCodeInput: "123 456",
	}
	a.connectGuestCode()

	if called {
		t.Fatal("expected connectGuestCode not to call server for 6-digit code")
	}
	if a.busy {
		t.Fatal("expected busy=false after validation failure")
	}
	if want := tr("Remote code must be 9 digits. For unattended access, enter the 9-digit device code and optional 6-digit PIN."); a.err != want {
		t.Fatalf("err = %q, want %q", a.err, want)
	}
}

func TestConnectGuestCodeRejectsInvalidOptionalPINWithoutServerCall(t *testing.T) {
	withGuestTestLocale(t, "en")
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		http.Error(w, "unexpected call", http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := &app{
		client:             client.New(srv.URL),
		guestClient:        client.New(srv.URL),
		guestCodeInput:     "123 456 789",
		guestUnattendedPIN: "1234",
	}
	a.connectGuestCode()

	if called {
		t.Fatal("expected connectGuestCode not to call server for 4-digit PIN")
	}
	if a.busy {
		t.Fatal("expected busy=false after PIN validation failure")
	}
	if want := tr("Unattended PIN must be exactly 6 digits."); a.err != want {
		t.Fatalf("err = %q, want %q", a.err, want)
	}
}

func TestFinishGuestJoinWithCodeIgnoresWorkbenchUnattendedLeftover(t *testing.T) {
	a := &app{
		busy:               true,
		unattendedConnect:  true,
		unattendedPassword: "999 888",
		guestCodeInput:     "123 456 789",
	}
	started := false
	a.finishGuestJoinWithCode("123456789", client.GuestJoin{
		DeviceID: "guest-1",
		Target:   client.Device{ID: "target-1", Role: "target", Online: true},
	}, func() {
		started = true
		useUnattended, pin, normalizeWB := resolveSessionUnattended(
			a.guestMode, a.guestSessionPIN, 0, false, "", a.unattendedConnect, a.unattendedPassword,
		)
		if useUnattended || pin != "" || normalizeWB {
			t.Fatalf("resolveSessionUnattended = (%v, %q, %v), want (false, \"\", false)", useUnattended, pin, normalizeWB)
		}
		payload, err := buildSessionRequestPayload(a.guestTarget, "sess-1", a.guestLocalID, pin, !a.guestMode && a.user.ID != "")
		if err != nil {
			t.Fatalf("buildSessionRequestPayload failed: %v", err)
		}
		if payload.Mode != protocol.SessionModeAttended {
			t.Fatalf("payload.Mode = %q, want %q", payload.Mode, protocol.SessionModeAttended)
		}
	})

	if !started {
		t.Fatal("expected session starter to run")
	}
	if a.guestSessionPIN != "" {
		t.Fatalf("guestSessionPIN = %q, want empty", a.guestSessionPIN)
	}
}

func TestFinishGuestJoinWithCodeAndPINStoresSessionPINAndClearsInput(t *testing.T) {
	target, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	pub, err := target.PublicBundle()
	if err != nil {
		t.Fatalf("PublicBundle: %v", err)
	}
	a := &app{
		busy:               true,
		guestCodeInput:     "987 654 321",
		guestUnattendedPIN: "123 456",
	}
	started := false
	a.finishGuestJoinWithCodeAndPIN("987654321", "123456", client.GuestJoin{
		DeviceID:        "guest-2",
		AllowUnattended: true,
		Target: client.Device{
			ID:        "target-2",
			Name:      "Office-PC",
			Role:      "target",
			Online:    true,
			PublicKey: pub,
		},
	}, func() {
		started = true
		useUnattended, pin, _ := resolveSessionUnattended(
			a.guestMode, a.guestSessionPIN, 0, false, "", a.unattendedConnect, a.unattendedPassword,
		)
		if !useUnattended || pin != "123456" {
			t.Fatalf("resolveSessionUnattended = (%v, %q), want (true, \"123456\")", useUnattended, pin)
		}
		payload, err := buildSessionRequestPayload(a.guestTarget, "sess-2", a.guestLocalID, pin, !a.guestMode && a.user.ID != "")
		if err != nil {
			t.Fatalf("buildSessionRequestPayload: %v", err)
		}
		if payload.Mode != protocol.SessionModeUnattended || payload.Unattended == "" {
			t.Fatalf("payload = %+v, want unattended with encrypted PIN", payload)
		}
	})

	if !started {
		t.Fatal("expected session starter to run")
	}
	if a.guestSessionPIN != "123456" {
		t.Fatalf("guestSessionPIN = %q, want 123456", a.guestSessionPIN)
	}
	if a.guestUnattendedPIN != "" {
		t.Fatalf("guestUnattendedPIN = %q, want cleared", a.guestUnattendedPIN)
	}
	if !a.guestJoinAllowUnattended {
		t.Fatal("guestJoinAllowUnattended = false, want true")
	}
}

func TestLocalFixedDeviceCodeAndReadableErrors(t *testing.T) {
	withGuestTestLocale(t, "en")
	a := &app{
		user:       client.User{Email: "me@example.com"},
		localAgent: localAgentState{Registered: true, DeviceID: "dev-local", Email: "me@example.com"},
		devices: []client.Device{
			{ID: "dev-other", DeviceCode: "111222333"},
			{ID: "dev-local", DeviceCode: "444555666"},
		},
	}
	if got := a.localFixedDeviceCode(); got != "444555666" {
		t.Fatalf("localFixedDeviceCode from devices = %q, want 444555666", got)
	}
	a.guestShare = guestcode.State{DeviceCode: "777 888 999"}
	if got := a.localFixedDeviceCode(); got != "777888999" {
		t.Fatalf("localFixedDeviceCode from guestShare = %q, want 777888999", got)
	}

	if got := readableError(errors.New("External unattended access is disabled on this device.")); got != tr("External unattended access is disabled on this device.") {
		t.Fatalf("readableError(external disabled) = %q", got)
	}
	if got := readableError(errors.New("too many unattended attempts; try again later")); got != tr("Too many unattended PIN attempts. Please wait and try again.") {
		t.Fatalf("readableError(rate limited) = %q", got)
	}
}

func TestLoadLocalUnattendedReadsAllowExternal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "unattended.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"allow_external":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_UNATTENDED_PATH", path)
	a := &app{}
	a.loadLocalUnattended()
	if !a.localUnattendedEnabled || a.localUnattendedAllowExternal {
		t.Fatalf("loaded state = enabled:%v allowExternal:%v, want true/false", a.localUnattendedEnabled, a.localUnattendedAllowExternal)
	}
}
