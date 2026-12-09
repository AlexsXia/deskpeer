package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
)

func TestOnboardingGuideLifecycle12TAndN4(t *testing.T) {
	opts := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			a.guestShare = guestcode.State{
				DeviceCode: "477650277",
				Code:       "839204115",
				UpdatedAt:  time.Now().Unix(),
				ExpiresAt:  time.Now().Add(10 * time.Minute).Unix(),
			}

			tt := ui.NewTesterWith(a.view, 1280, 800, opts)
			if a.onboardingOpen {
				t.Fatalf("%s: expected onboarding closed initially in test harness", preset)
			}
			if err := tt.Click("使用指南"); err != nil {
				t.Fatalf("%s: click topbar Quick start guide (?): %v; texts=%v", preset, err, tt.Texts())
			}
			tt.Frame()
			if !a.onboardingOpen {
				t.Fatalf("%s: expected onboardingOpen=true after clicking ?", preset)
			}
			if !tt.HasText("欢迎使用 DeskPeer") {
				t.Fatalf("%s: onboarding modal missing title; texts=%v", preset, tt.Texts())
			}
			if !tt.HasText("477 650 277") {
				t.Fatalf("%s: onboarding modal missing formatted fixed device code; texts=%v", preset, tt.Texts())
			}
			if err := tt.Click("打开远控码"); err != nil {
				t.Fatalf("%s: click Open Remote code inside onboarding: %v", preset, err)
			}
			tt.Frame()
			if a.onboardingOpen {
				t.Fatalf("%s: onboarding modal should close after clicking Open Remote code", preset)
			}
			if a.activeNav != navQuickConnect {
				t.Fatalf("%s: activeNav=%d, want navQuickConnect (%d)", preset, a.activeNav, navQuickConnect)
			}
			reloaded := loadLocalPrefs()
			if !reloaded.OnboardingDismissed {
				t.Fatalf("%s: expected OnboardingDismissed=true persisted in local prefs", preset)
			}
		})
	}
}

func TestOnboardingEmptyStateAndLoginQuickConnect(t *testing.T) {
	opts := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset+"-login-guest-shortcut", func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			a.user = client.User{}
			a.devices = nil
			a.activeNav = navWorkspace

			// Verify even at narrow 900px width, the no-login Remote code shortcut is visible.
			tt := ui.NewTesterWith(a.view, 900, 760, opts)
			if !tt.HasText("不想登录？直接用远控码连接") {
				t.Fatalf("%s: missing prominent guest remote-code card at 900px; texts=%v", preset, tt.Texts())
			}
			if preset == PresetID12T {
				if tt.HasText("测速") {
					t.Fatalf("12T login should collapse custom signaling server by default; texts=%v", tt.Texts())
				}
				if err := tt.Click("自定义信令服务器"); err != nil {
					t.Fatalf("12T expand custom signaling server: %v", err)
				}
				tt.Frame()
				if !tt.HasText("测速") {
					t.Fatalf("12T custom signaling server failed to expand; texts=%v", tt.Texts())
				}
			}
		})

		t.Run(preset+"-empty-dual-path", func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			a.devices = nil
			a.selected = ""
			a.guestShare = guestcode.State{
				DeviceCode: "477650277",
				Code:       "628194503",
				UpdatedAt:  time.Now().Unix(),
				ExpiresAt:  time.Now().Add(10 * time.Minute).Unix(),
			}

			tt := ui.NewTesterWith(a.view, 1280, 800, opts)
			for _, want := range []string{"方式一：连接自己的电脑", "方式二：用远控码连接", "628 194 503", "输入对方远控码连接"} {
				if !tt.HasText(want) {
					t.Fatalf("%s empty state missing %q; texts=%v", preset, want, tt.Texts())
				}
			}
			if err := tt.Click("输入对方远控码连接"); err != nil {
				t.Fatalf("%s click Enter remote code to connect: %v", preset, err)
			}
			tt.Frame()
			if a.activeNav != navQuickConnect {
				t.Fatalf("%s activeNav=%d, want navQuickConnect", preset, a.activeNav)
			}
		})
	}
}

func TestWorkbenchOptionsCollapsedByDefault(t *testing.T) {
	opts := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	a := newTestWorkbenchApp(t, "zh-Hans")
	a.accountPrefs.ThemePreset = PresetID12T

	tt := ui.NewTesterWith(a.view, 1280, 800, opts)
	if tt.HasText("建连前通道权限") {
		t.Fatalf("workbench should hide Pre-connect Channels by default until Options is clicked; texts=%v", tt.Texts())
	}
	if !tt.HasText("接入桌面") || !tt.HasText("远程设备") {
		t.Fatalf("workbench missing core simplified labels; texts=%v", tt.Texts())
	}
	if err := tt.Click("连接选项"); err != nil {
		t.Fatalf("click Connect options: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("建连前通道权限") || !tt.HasText("TURN") {
		t.Fatalf("expanding Connect options should reveal channels and P2P/TURN; texts=%v", tt.Texts())
	}
}

func makeShowcasePreviewBitmap() *ui.Bitmap {
	const w, h = 640, 400
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{244, 246, 250, 255}
			if y < 34 {
				c = color.RGBA{234, 237, 243, 255}
			} else if y > h-32 {
				c = color.RGBA{226, 231, 240, 255}
			} else if x < 140 {
				c = color.RGBA{238, 241, 247, 255}
			} else if x > 170 && x < 590 && y > 62 && y < 340 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(img)
}

func TestRenderOnboardingRedesignShowcase(t *testing.T) {
	outDir := os.Getenv("DESKPEER_RENDER_ONBOARDING_DIR")
	if outDir == "" {
		t.Skip("set DESKPEER_RENDER_ONBOARDING_DIR to render visual showcase PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	previewBmp := makeShowcasePreviewBitmap()
	renderShot := func(filename string, preset string, dark bool, setup func(a *app)) {
		t.Helper()
		a := newTestWorkbenchApp(t, "zh-Hans")
		a.accountPrefs.ThemePreset = preset
		if dark {
			a.appearance = appearanceDark
		} else {
			a.appearance = appearanceLight
		}
		a.signalOnline = true
		a.signalRTTMs = 9
		a.localAgent = localAgentState{Configured: true, Registered: true, Email: "owner@example.com", DeviceID: "local-mac"}
		a.guestShare = guestcode.State{
			DeviceCode: "477650277",
			Code:       "839204115",
			UpdatedAt:  time.Now().Unix(),
			ExpiresAt:  time.Now().Add(9 * time.Minute).Unix(),
		}
		a.devices = []client.Device{
			{ID: "local-mac", Name: "MacBook Pro", Platform: "darwin", Online: true, DeviceCode: "477650277"},
			{ID: "dev-win-1", Name: "暗影精灵 8Pro", Platform: "windows", Online: true, GroupName: "租房", LastIP: "192.168.1.42", PreferredCodec: "auto", PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
			{ID: "dev-lin-2", Name: "NN1000", Platform: "linux", Online: true, GroupName: "租房", PublicKey: "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB="},
			{ID: "dev-and-3", Name: "OPPO Find X9s Pro", Platform: "android", Online: false, GroupName: "租房", PublicKey: "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC="},
		}
		a.selected = "dev-win-1"
		a.devicePreviews = map[string]devicePreviewState{
			"dev-win-1": {Bitmap: previewBmp, CapturedAt: time.Now()},
		}
		if setup != nil {
			setup(a)
		}
		img := ui.Render(a.view, 1280, 800, 2)
		f, err := os.Create(filepath.Join(outDir, filename))
		if err != nil {
			t.Fatalf("create %s: %v", filename, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", filename, err)
		}
	}

	renderShot("01_12t_light_login.png", PresetID12T, false, func(a *app) {
		a.user = client.User{}
		a.devices = nil
	})
	renderShot("02_12t_light_onboarding_modal.png", PresetID12T, false, func(a *app) {
		a.onboardingOpen = true
	})
	renderShot("03_12t_light_empty_dualpath.png", PresetID12T, false, func(a *app) {
		a.devices = a.devices[:1]
		a.selected = ""
	})
	renderShot("04_12t_light_workbench_clean.png", PresetID12T, false, nil)
	renderShot("05_12t_light_workbench_options_open.png", PresetID12T, false, func(a *app) {
		a.workbenchOptionsOpen = true
	})
	renderShot("06_12t_dark_workbench_clean.png", PresetID12T, true, nil)
	renderShot("07_n4_light_onboarding_modal.png", PresetIDN4, false, func(a *app) {
		a.onboardingOpen = true
	})
	renderShot("08_n4_light_empty_dualpath.png", PresetIDN4, false, func(a *app) {
		a.devices = a.devices[:1]
		a.selected = ""
	})
	renderShot("09_n4_dark_empty_dualpath.png", PresetIDN4, true, func(a *app) {
		a.devices = a.devices[:1]
		a.selected = ""
	})
	renderShot("10_n4_light_login.png", PresetIDN4, false, func(a *app) {
		a.user = client.User{}
		a.devices = nil
	})
}
