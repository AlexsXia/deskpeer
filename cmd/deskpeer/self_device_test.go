package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestIsLocalDeviceRecognizesLiveGuestShareTargetIDAndSiblingIdentities(t *testing.T) {
	t.Run("live guestShare TargetID overrides stale localAgent", func(t *testing.T) {
		a := &app{
			user:       client.User{ID: "u-1", Email: "me@example.com"},
			localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "stale-old-id", Email: "me@example.com"},
			guestShare: guestcode.State{
				Code:       "123456789",
				DeviceCode: "987654321",
				TargetID:   "dev-self-live",
				ExpiresAt:  time.Now().Add(5 * time.Minute).Unix(),
			},
			devices: []client.Device{
				{ID: "dev-self-live", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: true},
				{ID: "dev-remote-same-name", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: true},
			},
		}
		if !a.isLocalDevice(a.devices[0]) {
			t.Fatal("expected live guestShare.TargetID device to be recognized as local")
		}
		if a.isLocalDevice(a.devices[1]) {
			t.Fatal("must not treat a different remote device with the same hostname as local")
		}
		remote, local := splitRemoteAndLocal(a.visibleDevices(), a.isLocalDevice)
		if len(local) != 1 || local[0].ID != "dev-self-live" {
			t.Fatalf("local = %+v, want [dev-self-live]", local)
		}
		if len(remote) != 1 || remote[0].ID != "dev-remote-same-name" {
			t.Fatalf("remote = %+v, want [dev-remote-same-name]", remote)
		}
	})

	t.Run("public key bundle matches even when DeviceID rotated", func(t *testing.T) {
		dir := t.TempDir()
		idPath := filepath.Join(dir, "managed-agent-identity.json")
		id, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		id.DeviceID = "old-id-before-re-register"
		if err := id.Save(idPath); err != nil {
			t.Fatal(err)
		}
		pub, err := id.PublicBundle()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH", idPath)

		a := &app{
			user:       client.User{ID: "u-1", Email: "me@example.com"},
			localAgent: loadLocalAgentState("me@example.com"),
		}
		selfByKey := client.Device{ID: "new-server-id", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", PublicKey: pub, Online: true}
		if !a.isLocalDevice(selfByKey) {
			t.Fatal("expected device carrying local agent's Ed25519/X25519 public key bundle to be recognized as local")
		}
	})

	t.Run("sibling agent-identity.json is discovered when managed identity is absent", func(t *testing.T) {
		dir := t.TempDir()
		managedPath := filepath.Join(dir, "managed-agent-identity.json")
		standalonePath := filepath.Join(dir, "agent-identity.json")
		id, err := identity.Generate()
		if err != nil {
			t.Fatal(err)
		}
		id.DeviceID = "standalone-self"
		if err := id.Save(standalonePath); err != nil {
			t.Fatal(err)
		}
		t.Setenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH", managedPath)

		a := &app{
			user:       client.User{ID: "u-1", Email: "me@example.com"},
			localAgent: loadLocalAgentState("me@example.com"),
		}
		dev := client.Device{ID: "standalone-self", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: true}
		if !a.isLocalDevice(dev) {
			t.Fatal("expected sibling agent-identity.json device ID to be recognized as local")
		}
	})

	t.Run("anonymous share target ID never hides real devices", func(t *testing.T) {
		a := &app{
			user:       client.User{ID: "u-1", Email: "me@example.com"},
			guestShare: guestcode.State{TargetID: "share-abc123", Code: "123456789"},
		}
		if a.isLocalDevice(client.Device{ID: "share-abc123", Name: "Remote"}) {
			t.Fatal("anonymous share-* target ID must not match account devices")
		}
	})
}

func TestN4FilteredDevicesExcludeLocalDevice(t *testing.T) {
	a := &app{
		user:       client.User{ID: "u-1", Email: "me@example.com"},
		localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "dev-self", Email: "me@example.com"},
		devices: []client.Device{
			{ID: "dev-self", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: true},
			{ID: "dev-mac", Name: "macmini.local", Platform: "darwin", Role: "target", Online: true},
			{ID: "dev-linux", Name: "ubuntu-box", Platform: "linux", Role: "target", Online: false},
		},
	}
	got := a.filteredN4Devices()
	if len(got) != 2 {
		t.Fatalf("filteredN4Devices returned %d devices (%+v), want 2 (excluding local device)", len(got), got)
	}
	for _, d := range got {
		if d.ID == "dev-self" {
			t.Fatalf("filteredN4Devices included local device %q", d.ID)
		}
	}
}

func TestStartSessionBlocksSelfControl(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	a := &app{
		client:     client.New(defaultServerURL),
		user:       client.User{ID: "u-1", Email: "me@example.com"},
		localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "dev-self", Email: "me@example.com"},
		devices: []client.Device{
			{ID: "dev-self", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: true},
		},
		selected: "dev-self",
	}
	a.quitting.Store(true)
	a.startSession()
	if a.busy {
		a.cancelPendingStart()
		t.Fatal("startSession proceeded for local device; expected self-control to be blocked")
	}
	if !strings.Contains(strings.ToLower(a.err), "itself") && !strings.Contains(strings.ToLower(a.toastText), "itself") {
		t.Fatalf("expected self-control rejection message, got err=%q toast=%q", a.err, a.toastText)
	}
}

func TestConnectGuestCodeBlocksLocalCodes(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	now := time.Now()
	for _, tc := range []struct {
		name string
		code string
	}{
		{name: "temporary guest code", code: "123 456 789"},
		{name: "permanent device code", code: "987 654 321"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{
				client:     client.New("http://127.0.0.1:1"),
				user:       client.User{ID: "u-1", Email: "me@example.com"},
				localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "dev-self", Email: "me@example.com"},
				guestShare: guestcode.State{
					Code:       "123456789",
					DeviceCode: "987654321",
					TargetID:   "dev-self",
					ExpiresAt:  now.Add(5 * time.Minute).Unix(),
				},
				guestCodeInput: tc.code,
			}
			a.quitting.Store(true)
			a.connectGuestCode()
			if a.busy {
				t.Fatalf("connectGuestCode started dialing local %s; expected immediate block", tc.name)
			}
			if !strings.Contains(strings.ToLower(a.err), "itself") {
				t.Fatalf("expected self-control error for local %s, got err=%q", tc.name, a.err)
			}
		})
	}
}

func TestPresenceUpdateRefreshesLocalAgentAndMovesSelectionOffLocal(t *testing.T) {
	dir := t.TempDir()
	idPath := filepath.Join(dir, "managed-agent-identity.json")
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	id.DeviceID = "dev-self"
	if err := id.Save(idPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESKPEER_MANAGED_AGENT_IDENTITY_PATH", idPath)

	a := &app{
		user:       client.User{ID: "u-1", Email: "me@example.com"},
		localAgent: localAgentState{Configured: true, Registered: false, Email: "me@example.com"},
		devices: []client.Device{
			{ID: "dev-self", Name: "DESKTOP-P68O8P6", Platform: "windows", Role: "target", Online: false},
			{ID: "dev-mac", Name: "macmini.local", Platform: "darwin", Role: "target", Online: true},
		},
		selected: "dev-self",
		updateFn: func(fn func()) { fn() },
	}
	env, err := protocol.NewEnvelope(protocol.TypePresenceUpdate, "", "", "", protocol.PresencePayload{
		DeviceID: "dev-self",
		Online:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.handleAccountSyncEnvelope(env)

	if !a.isLocalDevice(a.devices[0]) {
		t.Fatalf("expected presence update to refresh localAgent from disk; got localAgent=%+v", a.localAgent)
	}
	if a.selected != "dev-mac" {
		t.Fatalf("selected = %q, want dev-mac after recognizing dev-self as local", a.selected)
	}
}

func TestN4BridgeStateAndClassicWorkbenchExcludeLocalDevice(t *testing.T) {
	setupSettingsTestLocale(t, "zh-Hans")
	a := &app{
		client:     client.New(defaultServerURL),
		user:       client.User{ID: "u-1", Email: "me@example.com"},
		localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "stale-old", Email: "me@example.com"},
		guestShare: guestcode.State{
			Code:       "123456789",
			DeviceCode: "987654321",
			TargetID:   "dev-self",
			ExpiresAt:  time.Now().Add(5 * time.Minute).Unix(),
		},
		devices: []client.Device{
			{ID: "dev-self", Name: "SELF-WIN-PC", Platform: "windows", Role: "target", Online: true},
			{ID: "dev-mac", Name: "macmini.local", Platform: "darwin", Role: "target", Online: true},
			{ID: "dev-linux", Name: "ubuntu-box", Platform: "linux", Role: "target", Online: false},
		},
		selected:  "dev-mac",
		activeNav: navWorkspace,
	}

	var n4Count, n4Online int
	var n4Names []string
	ui.Render(func(c *ui.Context) {
		st := a.buildN4BridgeState(c)
		n4Count = st.TotalDeviceCount
		n4Online = st.OnlineDeviceCount
		for _, d := range st.Devices {
			n4Names = append(n4Names, d.Name)
		}
	}, 1060, 700, 1)
	if n4Count != 2 || n4Online != 1 {
		t.Fatalf("N4 counts = total:%d online:%d, want total:2 online:1", n4Count, n4Online)
	}
	for _, name := range n4Names {
		if name == "SELF-WIN-PC" {
			t.Fatalf("N4 device summaries unexpectedly included local device: %v", n4Names)
		}
	}

	tt := ui.NewTester(a.view, 1280, 800)
	if tt.HasText("SELF-WIN-PC") {
		t.Fatal("Classic 12T workbench unexpectedly rendered local device SELF-WIN-PC in fleet list")
	}
	if !tt.HasText("macmini.local") {
		t.Fatal("expected remote device macmini.local to remain visible")
	}
}

func TestConnectGuestCodeBlocksLocalTargetReturnedByServer(t *testing.T) {
	setupSettingsTestLocale(t, "zh-Hans")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/guest/join" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(client.GuestJoin{
				DeviceID:        "guest-1",
				Token:           "guest-tok",
				AllowUnattended: true,
				Target: client.Device{
					ID:       "dev-self",
					Name:     "DESKTOP-P68O8P6",
					Platform: "windows",
					Role:     "target",
					Online:   true,
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	done := make(chan struct{}, 1)
	a := &app{
		client:         client.New(srv.URL),
		user:           client.User{ID: "u-1", Email: "me@example.com"},
		localAgent:     localAgentState{Configured: true, Registered: true, DeviceID: "dev-self", Email: "me@example.com"},
		guestCodeInput: "555 666 777",
		updateFn: func(fn func()) {
			fn()
			select {
			case done <- struct{}{}:
			default:
			}
		},
	}
	a.connectGuestCode()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for connectGuestCode callback")
	}
	if a.busy || a.guestMode {
		t.Fatalf("expected post-join self target to be blocked: busy=%v guestMode=%v", a.busy, a.guestMode)
	}
	if a.err != "不能在本机远程控制本机。" {
		t.Fatalf("err = %q, want localized Chinese self-control error", a.err)
	}
}

func TestMergeLocalAgentStatePreservesKnownIdentityAndTranslatesSelfError(t *testing.T) {
	prev := localAgentState{
		Configured:      true,
		Registered:      true,
		DeviceID:        "dev-self",
		PublicKey:       `{"ed25519":"abc","x25519":"def"}`,
		ExtraDeviceIDs:  []string{"dev-extra"},
		ExtraPublicKeys: []string{`{"ed25519":"123","x25519":"456"}`},
		Email:           "me@example.com",
	}
	transientMiss := localAgentState{Configured: true, Managed: true, Email: "me@example.com"}
	merged := mergeLocalAgentState(prev, transientMiss)
	if !merged.Registered || merged.DeviceID != "dev-self" || merged.PublicKey != prev.PublicKey {
		t.Fatalf("mergeLocalAgentState lost prior identity on transient read failure: %+v", merged)
	}

	setupSettingsTestLocale(t, "zh-Hans")
	if got := formatSignalingError(errSelfControlMsg); got != "不能在本机远程控制本机。" {
		t.Fatalf("formatSignalingError = %q", got)
	}
}
