package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
)

func TestDispatchDeviceWakeHybridLocalAndRelay(t *testing.T) {
	dev := client.Device{ID: "pc-1", Name: "Home-WinPC", MACAddress: "AA:BB:CC:DD:EE:FF"}

	t.Run("local and relay both succeed", func(t *testing.T) {
		out := dispatchDeviceWake(context.Background(), dev,
			func(mac, _ string) error { return nil },
			func(_ context.Context, id string, req client.WakeDeviceRequest) (client.WakeDeviceResponse, error) {
				return client.WakeDeviceResponse{
					TargetDeviceID:  id,
					MACAddress:      req.MACAddress,
					RelaysTried:     1,
					RelaysSucceeded: 1,
					Results: []client.WakeRelayResult{
						{RelayDeviceID: "r-1", RelayDeviceName: "iStoreOS", OK: true, Method: "l2+udp"},
					},
				}, nil
			},
		)
		if !out.LocalOK || out.RelaysSucceeded != 1 || !out.Succeeded() {
			t.Fatalf("unexpected outcome: %+v", out)
		}
		msg, tone := formatWakeOutcomeToast(dev, out)
		if tone != badgeSuccess || !strings.Contains(msg, "iStoreOS") {
			t.Fatalf("toast = (%q, %v), expected success mentioning iStoreOS", msg, tone)
		}
	})

	t.Run("relay succeeds when local LAN fails (cross-network)", func(t *testing.T) {
		out := dispatchDeviceWake(context.Background(), dev,
			func(mac, _ string) error { return errors.New("no route to host") },
			func(_ context.Context, id string, req client.WakeDeviceRequest) (client.WakeDeviceResponse, error) {
				return client.WakeDeviceResponse{
					TargetDeviceID:  id,
					MACAddress:      req.MACAddress,
					RelaysTried:     1,
					RelaysSucceeded: 1,
					Results: []client.WakeRelayResult{
						{RelayDeviceID: "r-1", RelayDeviceName: "iStoreOS", OK: true, Method: "l2+udp"},
					},
				}, nil
			},
		)
		if out.LocalOK || out.RelaysSucceeded != 1 || !out.Succeeded() {
			t.Fatalf("unexpected outcome: %+v", out)
		}
		msg, tone := formatWakeOutcomeToast(dev, out)
		if tone != badgeSuccess || !strings.Contains(msg, "iStoreOS") {
			t.Fatalf("toast = (%q, %v), expected relay success", msg, tone)
		}
	})

	t.Run("legacy server 404 falls back to local LAN", func(t *testing.T) {
		out := dispatchDeviceWake(context.Background(), dev,
			func(mac, _ string) error { return nil },
			func(_ context.Context, _ string, _ client.WakeDeviceRequest) (client.WakeDeviceResponse, error) {
				return client.WakeDeviceResponse{}, &client.HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
			},
		)
		if !out.LocalOK || out.ServerErr != nil || !out.Succeeded() {
			t.Fatalf("unexpected outcome on legacy 404: %+v", out)
		}
		_, tone := formatWakeOutcomeToast(dev, out)
		if tone != badgeSuccess {
			t.Fatalf("expected success toast on local fallback, got tone %v", tone)
		}
	})
}

func TestWoLRelayDeviceNotRemoteControllable(t *testing.T) {
	router := client.Device{ID: "r-1", Name: "iStoreOS", Platform: "linux", Role: "wol_relay", Online: true}
	if !isWoLRelayDevice(router) {
		t.Fatal("expected isWoLRelayDevice=true")
	}
	if isRemoteControllableDevice(router) {
		t.Fatal("wol_relay device must not be remote controllable")
	}
}

func Test12TAndN4DevicesViewShowMACInputAndWoLGatewayNotice(t *testing.T) {
	setupSettingsTestLocale(t, "zh-Hans")

	t.Run("12t", func(t *testing.T) {
		a := newTestWorkbenchApp(t, "zh-Hans")
		a.accountPrefs.ThemePreset = "12t"
		a.activeNav = navFleet
		a.devices = []client.Device{
			{
				ID:         "pc-1",
				Name:       "Home-WinPC",
				Platform:   "windows",
				Role:       "target",
				Online:     false,
				MACAddress: "70:85:C2:11:22:33",
			},
			{
				ID:       "r-1",
				Name:     "iStoreOS",
				Platform: "linux",
				Role:     "wol_relay",
				Online:   true,
			},
		}
		a.selected = "pc-1"

		tt := ui.NewTesterWith(a.view, 1280, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		if _, ok := tt.Find(tr("Wake-on-LAN MAC")); !ok {
			t.Fatal("12T device inspector is missing Wake-on-LAN MAC input")
		}
		if _, ok := tt.Find("70:85:C2:11:22:33"); !ok {
			t.Fatal("12T device inspector telemetry box did not display MAC address")
		}
		if _, ok := tt.Find(tr("WoL Gateway")); !ok {
			t.Fatal("12T device grid did not render WoL Gateway badge for wol_relay device")
		}

		// Selecting wol_relay shows relay notice rather than phone/tablet unsupported notice.
		a.selected = "r-1"
		a.fleetInspectorEditing = ""
		tt.Frame()
		if _, ok := tt.Find(tr("Wake-on-LAN relay node for remote LAN wake")); !ok {
			t.Fatal("12T inspector missing Wake-on-LAN relay node notice")
		}
		if _, ok := tt.Find(tr("Phone / tablet remote control is not supported yet")); ok {
			t.Fatal("12T inspector incorrectly showed phone/tablet notice for wol_relay device")
		}
	})

	t.Run("n4", func(t *testing.T) {
		a := newTestWorkbenchApp(t, "zh-Hans")
		a.accountPrefs.ThemePreset = "n4"
		a.activeNav = navFleet
		a.fleetListView = true
		a.devices = []client.Device{
			{
				ID:         "pc-1",
				Name:       "Home-WinPC",
				Platform:   "windows",
				Role:       "target",
				Online:     false,
				MACAddress: "70:85:C2:11:22:33",
			},
			{
				ID:       "r-1",
				Name:     "iStoreOS",
				Platform: "linux",
				Role:     "wol_relay",
				Online:   true,
			},
		}
		a.selected = "r-1"

		tt := ui.NewTesterWith(a.view, 1280, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		if _, ok := tt.Find(tr("WoL Gateway")); !ok {
			t.Fatal("N4 device list did not render WoL Gateway pill/CTA for wol_relay device")
		}
	})
}

func TestInspectorSwitchAndAutoMACRefreshSafety(t *testing.T) {
	a := newTestWorkbenchApp(t, "zh-Hans")
	a.devices = []client.Device{
		{ID: "r-1", Name: "iStoreOS", Platform: "linux", Role: "wol_relay", Online: true},
		{ID: "pc-a", Name: "PC-A", Platform: "windows", Role: "target", Online: false, GroupName: "Home", MACAddress: "AA:BB:CC:DD:EE:01"},
		{ID: "pc-b", Name: "PC-B", Platform: "windows", Role: "target", Online: true, GroupName: "Office", MACAddress: ""},
	}

	// preferredDeviceID & selectedRemoteDevice must prefer controllable PCs over 24/7 wol_relay.
	if got := a.preferredDeviceID(a.devices); got != "pc-a" {
		t.Fatalf("preferredDeviceID() = %q, want pc-a", got)
	}
	if sel, ok := selectedRemoteDevice(a.devices, ""); !ok || sel.ID != "pc-a" {
		t.Fatalf("selectedRemoteDevice() = (%q, %v), want pc-a", sel.ID, ok)
	}

	// P0: switching device while N4 inspector is editing Device A must exit edit mode and resync to Device B.
	actions := a.buildN4BridgeActions()
	a.selected = "pc-a"
	actions.StartEditInspector("pc-a")
	if a.fleetInspectorEditing != "pc-a" || a.fleetInspectorMAC != "AA:BB:CC:DD:EE:01" {
		t.Fatalf("expected inspector editing pc-a with MAC, got editing=%q mac=%q", a.fleetInspectorEditing, a.fleetInspectorMAC)
	}
	actions.SelectDevice("pc-b")
	if a.fleetInspectorEditing != "" {
		t.Fatalf("switching device left fleetInspectorEditing=%q", a.fleetInspectorEditing)
	}
	if a.fleetInspectorMAC != "" || a.fleetInspectorGroup != "Office" {
		t.Fatalf("switching to pc-b leaked pc-a metadata: group=%q mac=%q", a.fleetInspectorGroup, a.fleetInspectorMAC)
	}

	// P1: auto-reported MAC on refresh updates unmodified 12T inspector field so saving Group never wipes MAC.
	a.syncFleetInspectorFields(a.devices[2])
	a.fleetInspectorGroup = "Studio" // user edits Group only
	refreshedB := a.devices[2]
	refreshedB.MACAddress = "70:85:C2:AA:BB:CC"
	a.syncFleetInspectorFields(refreshedB)
	if a.fleetInspectorMAC != "70:85:C2:AA:BB:CC" {
		t.Fatalf("expected unmodified MAC to pick up auto-reported server MAC, got %q", a.fleetInspectorMAC)
	}
	if a.fleetInspectorGroup != "Studio" {
		t.Fatalf("expected user's unsaved Group edit preserved, got %q", a.fleetInspectorGroup)
	}

	// P1: local LAN broadcast succeeding while remote relay failed must NOT report green local-only success.
	msg, tone := formatWakeOutcomeToast(a.devices[1], wakeOutcome{
		LocalOK:         true,
		RelaysTried:     1,
		RelaysSucceeded: 0,
	})
	if tone == badgeSuccess || !strings.Contains(msg, tr("Sent local LAN wake only (remote relay failed)")) {
		t.Fatalf("expected warning/accent toast on relay failure, got tone=%v msg=%q", tone, msg)
	}
}
