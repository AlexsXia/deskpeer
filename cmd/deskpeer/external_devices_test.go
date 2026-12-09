package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestAddExternalDeviceModalAndPostGuestBannerIn12TAndN4(t *testing.T) {
	opts := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			a.postGuestPrompt = &postGuestAddPrompt{
				TargetID:   "share-parent-pc",
				TargetName: "爸妈电脑",
				GuestToken: "tok-guest-1",
			}

			tt := ui.NewTesterWith(a.view, 1280, 800, opts)
			if !tt.HasText("请求添加") {
				t.Fatalf("%s: expected post-guest add banner with 请求添加; texts=%v", preset, tt.Texts())
			}
			if err := tt.Click("暂不"); err != nil {
				t.Fatalf("%s: click dismiss post-guest banner: %v", preset, err)
			}
			tt.Frame()
			if a.postGuestPrompt != nil {
				t.Fatalf("%s: postGuestPrompt should be cleared after clicking 暂不", preset)
			}

			// Open Add External Device modal
			openLabel := "添加外部设备"
			if preset == PresetIDN4 {
				openLabel = "添加设备"
			}
			if err := tt.Click(openLabel); err != nil {
				t.Fatalf("%s: click %q: %v; texts=%v", preset, openLabel, err, tt.Texts())
			}
			tt.Frame()
			if !a.addExternalModalOpen {
				t.Fatalf("%s: expected addExternalModalOpen=true", preset)
			}
			if !tt.HasText("9 位固定设备码") || !tt.HasText("6 位无人值守 PIN（可选）") {
				t.Fatalf("%s: add external modal missing expected fields; texts=%v", preset, tt.Texts())
			}
		})
	}
}

func TestHostDeviceGrantApprovalModalIn12TAndN4(t *testing.T) {
	opts := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			a.hostApprovalOpen = true
			a.hostApproval = hostsession.ApprovalState{
				Version:         hostsession.Version,
				RequestKind:     "device_grant",
				SessionID:       "greq-test-1",
				ControllerName:  "Alice MacBook",
				ControllerEmail: "alice@example.com",
				ExpiresAt:       time.Now().Add(45 * time.Second).Unix(),
			}

			tt := ui.NewTesterWith(a.view, 1280, 800, opts)
			for _, want := range []string{"对方请求将本机添加到设备列表", "alice@example.com", "允许免确认直连（以后直接连）", "允许添加，但每次连接仍需我同意"} {
				if !tt.HasText(want) {
					t.Fatalf("%s host grant modal missing %q; texts=%v", preset, want, tt.Texts())
				}
			}
		})
	}
}

func TestExternalDevicePINPersistenceAndSessionMode(t *testing.T) {
	t.Setenv("DESKPEER_EXTERNAL_PINS_PATH", filepath.Join(t.TempDir(), "external-device-pins.json"))
	a := &app{}
	if got := a.savedExternalDevicePIN("dev-ext-1"); got != "" {
		t.Fatalf("expected empty PIN initially, got %q", got)
	}
	if err := saveExternalDevicePIN("dev-ext-1", "123 456"); err != nil {
		t.Fatalf("saveExternalDevicePIN: %v", err)
	}
	if got := a.savedExternalDevicePIN("dev-ext-1"); got != "123456" {
		t.Fatalf("savedExternalDevicePIN = %q, want 123456", got)
	}
	if err := saveExternalDevicePIN("dev-ext-1", ""); err != nil {
		t.Fatalf("clear external PIN: %v", err)
	}
	if got := a.savedExternalDevicePIN("dev-ext-1"); got != "" {
		t.Fatalf("expected cleared PIN, got %q", got)
	}

	// Verify session request mode logic for external devices.
	owned := client.Device{ID: "d-own"}
	extApproval := client.Device{ID: "d-ext-a", AccessScope: protocol.AccessScopeExternal, GrantMode: protocol.GrantModeApproval}
	extTrusted := client.Device{ID: "d-ext-t", AccessScope: protocol.AccessScopeExternal, GrantMode: protocol.GrantModeTrusted}
	if owned.IsExternal() || !extApproval.IsExternal() || extApproval.IsTrustedExternal() || !extTrusted.IsTrustedExternal() {
		t.Fatalf("unexpected device external helper flags")
	}
}

func TestRenderExternalDevicesShowcase(t *testing.T) {
	outDir := os.Getenv("DESKPEER_RENDER_EXTERNAL_DIR")
	if outDir == "" {
		t.Skip("set DESKPEER_RENDER_EXTERNAL_DIR to render external device showcase PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}
	save := func(name, preset string, setup func(*app)) {
		a := newTestWorkbenchApp(t, "zh-Hans")
		a.accountPrefs.ThemePreset = preset
		a.appearance = appearanceLight
		a.signalOnline = true
		a.signalRTTMs = 9
		a.devices = []client.Device{
			{ID: "dev-win-1", Name: "暗影精灵 8Pro", Platform: "windows", Online: true, GroupName: "租房", PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
			{ID: "share-mom", Name: "爸妈电脑", Platform: "windows", Online: true, AccessScope: protocol.AccessScopeExternal, GrantMode: protocol.GrantModeTrusted, DeviceCode: "582910443", PublicKey: "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB="},
			{ID: "dev-friend", Name: "同事工作站", Platform: "darwin", Online: true, AccessScope: protocol.AccessScopeExternal, GrantMode: protocol.GrantModeApproval, DeviceCode: "719204811", PublicKey: "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC="},
		}
		a.selected = "share-mom"
		if setup != nil {
			setup(a)
		}
		img := ui.Render(a.view, 1280, 800, 2)
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	save("01_12t_post_guest_banner_and_external_badge.png", PresetID12T, func(a *app) {
		a.postGuestPrompt = &postGuestAddPrompt{
			TargetID:   "share-new-pc",
			TargetName: "朋友的 MacBook",
			GuestToken: "tok",
		}
	})
	save("02_12t_add_external_modal.png", PresetID12T, func(a *app) {
		a.addExternalModalOpen = true
		a.addExternalCode = "582 910 443"
		a.addExternalAlias = "爸妈电脑"
	})
	save("03_12t_host_grant_approval_modal.png", PresetID12T, func(a *app) {
		a.hostApprovalOpen = true
		a.hostApproval = hostsession.ApprovalState{
			Version:         hostsession.Version,
			RequestKind:     "device_grant",
			SessionID:       "greq-demo",
			ControllerName:  "Alice MacBook Pro",
			ControllerEmail: "alice@example.com",
			ExpiresAt:       time.Now().Add(48 * time.Second).Unix(),
		}
	})
	save("04_n4_add_external_modal.png", PresetIDN4, func(a *app) {
		a.addExternalModalOpen = true
		a.addExternalCode = "582 910 443"
		a.addExternalAlias = "爸妈电脑"
	})
	save("05_n4_host_grant_approval_modal.png", PresetIDN4, func(a *app) {
		a.hostApprovalOpen = true
		a.hostApproval = hostsession.ApprovalState{
			Version:         hostsession.Version,
			RequestKind:     "device_grant",
			SessionID:       "greq-demo",
			ControllerName:  "Alice MacBook Pro",
			ControllerEmail: "alice@example.com",
			ExpiresAt:       time.Now().Add(48 * time.Second).Unix(),
		}
	})
}
