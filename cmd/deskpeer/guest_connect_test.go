package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	if want := tr("Enter a 9-digit guest code or permanent device code."); a.err != want {
		t.Fatalf("mode 0 err = %q, want %q", a.err, want)
	}

	a.quickConnectMode = 1
	a.err = ""
	a.connectGuestCode()
	if called {
		t.Fatal("expected connectGuestCode not to call server for 6-digit device code")
	}
	if want := tr("Enter the target's 9-digit permanent device code."); a.err != want {
		t.Fatalf("mode 1 err = %q, want %q", a.err, want)
	}
}

func TestConnectGuestCodeRequiresValidPINOnlyInUnattendedMode(t *testing.T) {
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
		quickConnectMode:   1,
		guestCodeInput:     "123 456 789",
		guestUnattendedPIN: "",
	}
	a.connectGuestCode()
	if called {
		t.Fatal("expected connectGuestCode not to call server when unattended PIN is missing")
	}
	if want := tr("Enter the 6-digit unattended PIN, or switch to Manual approval."); a.err != want {
		t.Fatalf("empty PIN err = %q, want %q", a.err, want)
	}

	a.guestUnattendedPIN = "1234"
	a.err = ""
	a.connectGuestCode()
	if called {
		t.Fatal("expected connectGuestCode not to call server for 4-digit PIN")
	}
	if a.busy {
		t.Fatal("expected busy=false after PIN validation failure")
	}
	if want := tr("Unattended PIN must be exactly 6 digits."); a.err != want {
		t.Fatalf("short PIN err = %q, want %q", a.err, want)
	}

	// Switching to Manual approval (mode 0) must ignore any leftover PIN in memory
	// and must not reject or send it.
	a.quickConnectMode = 0
	a.err = ""
	joinedCh := make(chan struct{}, 1)
	manualSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case joinedCh <- struct{}{}:
		default:
		}
		http.Error(w, "stop", http.StatusBadRequest)
	}))
	defer manualSrv.Close()
	a.client = client.New(manualSrv.URL)
	a.guestClient = client.New(manualSrv.URL)
	a.connectGuestCode()
	select {
	case <-joinedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected Manual approval mode to proceed past client validation despite leftover PIN")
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
	if got := readableError(&url.Error{Op: "Get", URL: "https://43.139.148.5/api/v1/devices", Err: context.DeadlineExceeded}); got != tr("Request timed out. Check your network and try again.") || strings.Contains(got, "43.139.148.5") {
		t.Fatalf("readableError(url deadline) = %q", got)
	}
	if got := readableError(&url.Error{Op: "Get", URL: "https://43.139.148.5/api/v1/devices", Err: errors.New("connection refused")}); got != tr("Could not reach the signaling server. Check your network and try again.") || strings.Contains(got, "43.139.148.5") {
		t.Fatalf("readableError(url connect) = %q", got)
	}
	if got := readableError(&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}); got != tr("Could not reach the signaling server. Check your network and try again.") {
		t.Fatalf("readableError(net op) = %q", got)
	}
	if got := readableError(errors.New(`wrapped Get "https://43.139.148.5/api/v1/devices": dial tcp 43.139.148.5:443: failure`)); strings.Contains(got, "43.139.148.5") || strings.Contains(got, "https://") {
		t.Fatalf("readableError(fallback) leaked server IP/URL: %q", got)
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

func TestQuickConnectViewShareCodeCardsMatchDimensions(t *testing.T) {
	now := time.Now().Unix()
	assertClose := func(name string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > 0.5 {
			t.Fatalf("%s = %.2f, want %.2f (diff=%.2f)", name, got, want, got-want)
		}
	}
	mustRect := func(tt *ui.Tester, label string) ui.Rect {
		t.Helper()
		if r, ok := tt.Find(label); ok {
			return r
		}
		if info, ok := tt.Access(label); ok {
			return info.Bounds
		}
		t.Fatalf("element %q not found in tester", label)
		return ui.Rect{}
	}

	for _, tc := range []struct {
		locale string
		mode   int
		input  string
	}{
		{locale: "en", mode: 0, input: ""},
		{locale: "en", mode: 0, input: "987654321"},
		{locale: "en", mode: 1, input: ""},
		{locale: "en", mode: 1, input: "987654321"},
		{locale: "zh-Hans", mode: 0, input: ""},
		{locale: "zh-Hans", mode: 0, input: "987654321"},
		{locale: "zh-Hans", mode: 1, input: ""},
		{locale: "zh-Hans", mode: 1, input: "987654321"},
	} {
		t.Run(fmt.Sprintf("%s/mode=%d/input=%q", tc.locale, tc.mode, tc.input), func(t *testing.T) {
			setupSettingsTestLocale(t, tc.locale)
			a := &app{
				user:                         client.User{ID: "user-1", Email: "me@example.com"},
				signalOnline:                 true,
				localUnattendedEnabled:       true,
				localUnattendedAllowExternal: true,
				quickConnectMode:             tc.mode,
				guestCodeInput:               tc.input,
				guestShare: guestcode.State{
					Code:       "382904003",
					DeviceCode: "477650277",
					ExpiresAt:  now + 600,
					UpdatedAt:  now,
				},
			}

			tt := ui.NewTester(func(c *ui.Context) {
				p := lightPalette(false, false)
				a.quickConnectView(c, p)
			}, 1180, 820)
			tt.Frame()

			fixedRect := mustRect(tt, "Fixed device code well")
			guestRect := mustRect(tt, "One-time guest handshake code well")
			seg1Rect := mustRect(tt, "Remote code segment 1")
			seg2Rect := mustRect(tt, "Remote code segment 2")
			seg3Rect := mustRect(tt, "Remote code segment 3")

			assertClose("fixedRect.H", fixedRect.H, shareCodeWellHeight)
			assertClose("guestRect.H", guestRect.H, shareCodeWellHeight)
			assertClose("seg1Rect.H", seg1Rect.H, shareCodeWellHeight)
			assertClose("seg2Rect.H", seg2Rect.H, shareCodeWellHeight)
			assertClose("seg3Rect.H", seg3Rect.H, shareCodeWellHeight)

			assertClose("fixedRect.Y vs seg1Rect.Y", fixedRect.Y, seg1Rect.Y)
			assertClose("fixedRect bottom vs seg1 bottom", fixedRect.Y+fixedRect.H, seg1Rect.Y+seg1Rect.H)
			assertClose("seg2Rect.Y vs seg1Rect.Y", seg2Rect.Y, seg1Rect.Y)
			assertClose("seg3Rect.Y vs seg1Rect.Y", seg3Rect.Y, seg1Rect.Y)
		})
	}
}

func TestGuestConnectSequenceGuard(t *testing.T) {
	a := &app{client: client.New("https://signal.syngnat.top")}
	g1 := a.guestAPI()
	a.guestConnectSeq = 1
	if !a.isGuestConnectCurrent(1, g1) {
		t.Fatal("expected current seq and guestClient to match")
	}

	// Clearing guest state (e.g. navigation away / signOut) invalidates in-flight seq.
	a.clearGuestState()
	if a.isGuestConnectCurrent(1, g1) {
		t.Fatal("expected clearGuestState to invalidate previous connect seq")
	}

	// Quitting invalidates in-flight connect callbacks, while an existing
	// concurrent session tab does NOT block opening another guest tab.
	a.guestConnectSeq = 2
	a.quitting.Store(true)
	if a.isGuestConnectCurrent(2, g1) {
		t.Fatal("expected quitting to invalidate connect callback")
	}
	a.quitting.Store(false)
	a.session = &controllerSession{id: "existing-tab"}
	if !a.isGuestConnectCurrent(2, g1) {
		t.Fatal("expected concurrent guest dial to remain valid while another session tab is open")
	}
}
