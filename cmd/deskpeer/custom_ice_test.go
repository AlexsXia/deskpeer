package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	uin4 "syngnat.top/deskpeer/cmd/deskpeer/ui_n4"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func TestCustomICEStateAutoCommitsDraftAndPreservesSecretOnEdit(t *testing.T) {
	st := &customICEState{
		mode:         1, // custom_only
		stunInput:    "203.0.113.10:3478",
		draftHost:    "203.0.113.10:3478",
		draftLabel:   "HK 200M",
		draftMaxMbps: "160",
		draftSecret:  "my-super-secret-key",
	}
	req, err := st.buildRequest()
	if err != nil {
		t.Fatalf("buildRequest failed: %v", err)
	}
	if req.Mode != client.CustomICEModeCustomOnly || len(req.STUNURLs) != 1 || len(req.TurnNodes) != 1 {
		t.Fatalf("unexpected request: %+v", req)
	}
	if req.TurnNodes[0].MaxKbps != 160000 || req.TurnNodes[0].AuthSecret != "my-super-secret-key" {
		t.Fatalf("unexpected node: %+v", req.TurnNodes[0])
	}

	// Simulate masked server response, then edit label without re-entering secret.
	st.applyResponse(client.CustomICEResponse{
		Mode:     client.CustomICEModeMerge,
		STUNURLs: []string{"stun:203.0.113.10:3478"},
		TurnNodes: []client.CustomTURNNodeView{{
			Host:      "203.0.113.10",
			Label:     "HK 200M",
			URLs:      []string{"turn:203.0.113.10:3478?transport=udp"},
			MaxKbps:   160000,
			AuthType:  client.CustomTURNAuthSecret,
			HasSecret: true,
		}},
	})
	if st.savedMode != 2 || st.mode != 2 {
		t.Fatalf("expected savedMode=2 mode=2 after applyResponse, got saved=%d mode=%d", st.savedMode, st.mode)
	}
	st.editNode("203.0.113.10")
	st.draftLabel = "HK 200M Updated"
	req2, err := st.buildRequest()
	if err != nil {
		t.Fatalf("edit without re-entering secret should succeed: %v", err)
	}
	if req2.Mode != client.CustomICEModeMerge || len(req2.TurnNodes) != 1 || req2.TurnNodes[0].Label != "HK 200M Updated" || req2.TurnNodes[0].AuthSecret != "" {
		t.Fatalf("unexpected edit request: %+v", req2)
	}

	// Switching back to Server default (mode=0) with an incomplete hidden draft must still build cleanly.
	st.mode = 0
	st.draftHost = "198.51.100.10:3478"
	st.draftSecret = ""
	reqOff, err := st.buildRequest()
	if err != nil {
		t.Fatalf("buildRequest in Server default mode must ignore hidden incomplete draft: %v", err)
	}
	if reqOff.Mode != client.CustomICEModeOff {
		t.Fatalf("expected mode=off, got %q", reqOff.Mode)
	}
}

func TestCustomICESettingsUXClassicAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	const (
		hintDefault = "Uses official server STUN / TURN relays automatically. No fields required."
		hintCustom  = "Replaces official relays — only your custom TURN nodes below will be used."
		hintMerge   = "Combines your custom TURN nodes with official relays and auto-picks the lowest latency."
	)
	secretLabels := []string{
		"Signaling Server URL (Optional)",
		"TURN Server Address (Required)",
		"Node Name (Optional)",
		"Bandwidth Cap · Mbps (Optional)",
		"Authentication Method",
		"Shared Secret (Required)",
		"Custom STUN Address (Optional)",
	}
	staticLabels := []string{
		"Username (Required)",
		"Password (Required)",
	}

	runCase := func(t *testing.T, name string, preset string, render func(*app, *ui.Context)) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			a := newSettingsTestApp(appearanceLight)
			a.accountPrefs.ThemePreset = preset
			a.user = client.User{ID: "u-ice", Email: "owner@example.com"}
			a.activeNav = navSettings
			a.settingsCategory = settingsCatNetwork
			a.customICE = &customICEState{loaded: true, mode: 0, savedMode: 0}

			// Tall viewport ensures every label/button in the scrollable Network column is laid out & inspectable.
			tt := ui.NewTester(func(c *ui.Context) { render(a, c) }, 1280, 1400)

			hasExact := func(want string) bool {
				for _, txt := range tt.Texts() {
					if txt == want {
						return true
					}
				}
				return false
			}

			// 1. Clean Server default: shows default hint, hides form fields AND Save & Probe / Reset.
			if !tt.HasText("Signaling Server URL (Optional)") {
				t.Fatalf("%s: missing visible Signaling Server URL (Optional) label; texts=%v", name, tt.Texts())
			}
			if !tt.HasText(hintDefault) {
				t.Fatalf("%s: missing Server default hint", name)
			}
			for _, absent := range []string{"Save & Probe", "Reset", "TURN Server Address (Required)", hintCustom, hintMerge} {
				if hasExact(absent) {
					t.Fatalf("%s: clean Server default must hide %q", name, absent)
				}
			}

			// L-028 anchor check on card header & segmented switch across mode toggles.
			hdrRect, ok := tt.Find("Custom STUN / TURN Relay")
			if !ok {
				t.Fatalf("%s: Custom STUN / TURN Relay header not found", name)
			}
			segRect, ok := tt.Find("Merge with server")
			if !ok {
				t.Fatalf("%s: Merge with server segment not found", name)
			}

			// 2. Switch to Custom only: distinct hint + all required/optional labels + action buttons.
			if err := tt.Click("Custom only"); err != nil {
				t.Fatalf("%s: click Custom only: %v", name, err)
			}
			tt.Frame()
			if afterHdr, ok := tt.Find("Custom STUN / TURN Relay"); !ok || afterHdr.Y < hdrRect.Y-0.5 || afterHdr.Y > hdrRect.Y+0.5 {
				t.Fatalf("%s: L-028 header moved from %.1f to %.1f on mode switch", name, hdrRect.Y, afterHdr.Y)
			}
			if afterSeg, ok := tt.Find("Merge with server"); !ok || afterSeg.Y < segRect.Y-0.5 || afterSeg.Y > segRect.Y+0.5 {
				t.Fatalf("%s: L-028 segment moved from %.1f to %.1f on mode switch", name, segRect.Y, afterSeg.Y)
			}
			if !tt.HasText(hintCustom) || tt.HasText(hintMerge) || tt.HasText(hintDefault) {
				t.Fatalf("%s: expected Custom only hint exclusively", name)
			}
			for _, want := range append([]string{"Save & Probe", "Reset"}, secretLabels...) {
				if !tt.HasText(want) {
					t.Fatalf("%s: Custom only missing visible text %q", name, want)
				}
			}

			// Switch auth method to Username / Password and verify explicit required labels.
			if err := tt.Click("Username / Password"); err != nil {
				t.Fatalf("%s: click Username / Password: %v", name, err)
			}
			tt.Frame()
			for _, want := range staticLabels {
				if !tt.HasText(want) {
					t.Fatalf("%s: static auth mode missing %q", name, want)
				}
			}

			// 3. Switch to Merge with server: distinct hint from Custom only.
			if err := tt.Click("Merge with server"); err != nil {
				t.Fatalf("%s: click Merge with server: %v", name, err)
			}
			tt.Frame()
			if !tt.HasText(hintMerge) || tt.HasText(hintCustom) {
				t.Fatalf("%s: expected Merge with server hint exclusively", name)
			}

			// 4. Simulate savedMode == 2, then switch back to Server default: Save & Probe + Reset MUST remain visible.
			a.customICE.savedMode = 2
			if err := tt.Click("Server default"); err != nil {
				t.Fatalf("%s: click Server default when savedMode=2: %v", name, err)
			}
			tt.Frame()
			if !tt.HasText(hintDefault) {
				t.Fatalf("%s: missing default hint after switching back", name)
			}
			if !hasExact("Save & Probe") || !hasExact("Reset") {
				t.Fatalf("%s: Save & Probe and Reset must stay visible when switching back from savedMode=2 to Server default", name)
			}
		})
	}

	runCase(t, "Classic12T", "12t", func(a *app, c *ui.Context) {
		a.view(c)
	})
	runCase(t, "N4", PresetIDN4, func(a *app, c *ui.Context) {
		a.view(c)
	})
}

func TestDumpCustomICENetworkScreenshots(t *testing.T) {
	dumpDir := strings.TrimSpace(os.Getenv("DESKPEER_DUMP_CUSTOM_ICE_PNG_DIR"))
	if dumpDir == "" {
		t.Skip("set DESKPEER_DUMP_CUSTOM_ICE_PNG_DIR to export Custom STUN/TURN preview PNGs")
	}
	setupSettingsTestLocale(t, "zh-Hans")
	isolateThemeHooksForTest(t)

	savePNG := func(name string, view func(*ui.Context), w, h int) {
		img := ui.Render(view, w, h, 2)
		if img == nil || img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
			t.Fatalf("empty render for %s", name)
		}
		_ = os.MkdirAll(dumpDir, 0o755)
		outPath := filepath.Join(dumpDir, name+".png")
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create %s: %v", outPath, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", outPath, err)
		}
	}

	makePreviewApp := func(preset string) *app {
		a := newSettingsTestApp(appearanceLight)
		a.accountPrefs.ThemePreset = preset
		a.user = client.User{ID: "u-preview", Email: "dev@syngnat.top"}
		a.signalOnline = true
		a.signalRTTMs = 18
		a.activeNav = navSettings
		a.settingsCategory = settingsCatNetwork
		a.customICE = &customICEState{
			loaded:        true,
			mode:          2, // Merge with server
			savedMode:     2,
			draftHost:     "203.0.113.10:3478",
			draftLabel:    "香港自建 200M",
			draftMaxMbps:  "200",
			draftAuthType: 0,
		}
		return a
	}

	// Render Classic 12T Settings shell (sidebar + Custom STUN/TURN card in Merge mode) at 1280x800 light theme.
	classicApp := makePreviewApp("12t")
	savePNG("classic_settings_network_custom_ice_light", func(c *ui.Context) {
		p := classicApp.resolvePalette(c, false)
		ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Background(p.WindowBG).Children(func() {
			ui.Row(c).Fill().Children(func() {
				classicApp.settingsSidebar(c, p, settingsCatNetwork, "67CE·FEB6·A215·3FBB")
				ui.Box(c).Width(1).HeightPercent(100).Background(p.Border)
				ui.Column(c).Grow(1).MinWidth(0).HeightPercent(100).Padding(20, 28).Gap(12).Children(func() {
					classicApp.renderLegacyCustomICESection(c, p)
				})
			})
		})
	}, 1280, 800)

	// Render full N4 Settings chrome (TopBar + sidebar + Custom STUN/TURN card in Merge mode) at 1280x800 light theme.
	n4App := makePreviewApp(PresetIDN4)
	savePNG("n4_settings_network_custom_ice_light", func(c *ui.Context) {
		st := n4App.buildN4BridgeState(c)
		act := n4App.buildN4BridgeActions()
		tok := styles.Resolve(st.Dark, st.HighContrast)
		ui.Themed(c, styles.UITheme(tok, c.Preferences())).Fill().Background(tok.ColorCanvasBG).Children(func() {
			uin4.RenderMainWindowCustomICEPreview(c, st, act)
		})
	}, 1280, 800)
}

