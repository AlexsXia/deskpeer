package main

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
)

func relativeLuminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		f := float64(v) / 255.0
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrastRatio(a, b ui.Color) float64 {
	la := relativeLuminance(a)
	lb := relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestPaletteContrast(t *testing.T) {
	cases := []struct {
		name string
		p    palette
	}{
		{"light", lightPalette(false, false)},
		{"light-hc", lightPalette(true, false)},
		{"dark", darkPalette(false, false)},
		{"dark-hc", darkPalette(true, false)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.p
			checks := []struct {
				label string
				fg    ui.Color
				bg    ui.Color
				min   float64
			}{
				{"text on opaque bg", p.Text, p.OpaqueBG, 4.5},
				{"text on card", p.Text, p.CardBG, 4.5},
				{"text on input", p.Text, p.InputBG, 4.5},
				{"text on flat nav active", p.Text, p.FlatNavActiveBG, 4.5},
				{"text on flat thumb", p.Text, p.FlatThumbBG, 4.5},
				{"text on flat button", p.Text, p.FlatButtonBG, 4.5},
				{"muted on opaque bg", p.TextMuted, p.OpaqueBG, 4.5},
				{"muted on card", p.TextMuted, p.CardBG, 4.5},
				{"muted on flat track", p.TextMuted, p.FlatTrackBG, 4.5},
				{"muted on neutral badge", p.TextMuted, p.NeutralBadgeBG, 4.5},
				{"accent button text", p.AccentText, p.Accent, 4.5},
				{"accent text on gradient top", p.AccentText, p.AccentTop, 4.5},
				{"accent text on gradient bottom", p.AccentText, p.AccentBottom, 4.5},
				{"brand text on top", p.BrandText, p.BrandTop, 4.5},
				{"brand text on bottom", p.BrandText, p.BrandBottom, 4.5},
				{"accent text on opaque bg", p.AccentOnSurface, p.OpaqueBG, 4.5},
				{"warning on warningSoft", p.Warning, p.WarningSoft, 4.5},
				{"danger on dangerSoft", p.Danger, p.DangerSoft, 4.5},
				{"control border on input", p.ControlBorder, p.InputBG, 3.0},
				{"control border on card", p.ControlBorder, p.CardBG, 3.0},
			}
			for _, chk := range checks {
				ratio := contrastRatio(chk.fg, chk.bg)
				if ratio < chk.min {
					t.Errorf("%s: contrast %.2f < %.1f", chk.label, ratio, chk.min)
				}
			}
		})
	}
}

func TestMicaPaletteUsesTransparentCanvas(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var micaP, opaqueP palette
		if dark {
			micaP = darkPalette(false, true)
			opaqueP = darkPalette(false, false)
		} else {
			micaP = lightPalette(false, true)
			opaqueP = lightPalette(false, false)
		}
		if micaP.WindowBG != ui.Transparent || micaP.TopBarBG != ui.Transparent {
			t.Fatalf("dark=%v mica expected transparent WindowBG/TopBarBG, got %+v / %+v", dark, micaP.WindowBG, micaP.TopBarBG)
		}
		if opaqueP.WindowBG != opaqueP.OpaqueBG {
			t.Fatalf("dark=%v opaque expected WindowBG == OpaqueBG (%+v), got %+v", dark, opaqueP.OpaqueBG, opaqueP.WindowBG)
		}
	}
}

func TestAppearanceSyncsNativeThemeSource(t *testing.T) {
	origSet := appSetThemeSource
	origSave := appSaveAppearance
	var got mygo.ThemeSource
	var savedMode int
	appSetThemeSource = func(s mygo.ThemeSource) { got = s }
	appSaveAppearance = func(mode int) error { savedMode = mode; return nil }
	t.Cleanup(func() {
		appSetThemeSource = origSet
		appSaveAppearance = origSave
	})

	for _, tc := range []struct {
		mode     int
		want     mygo.ThemeSource
		wantMode int
	}{
		{appearanceSystem, mygo.ThemeSystem, appearanceSystem},
		{appearanceLight, mygo.ThemeLight, appearanceLight},
		{appearanceDark, mygo.ThemeDark, appearanceDark},
		{99, mygo.ThemeSystem, appearanceSystem},
	} {
		if source := themeSourceForAppearance(tc.mode); source != tc.want {
			t.Fatalf("themeSourceForAppearance(%d) = %q, want %q", tc.mode, source, tc.want)
		}
		a := &app{}
		a.setAppearance(tc.mode)
		if got != tc.want {
			t.Fatalf("setAppearance(%d) synced %q, want %q", tc.mode, got, tc.want)
		}
		if savedMode != tc.wantMode {
			t.Fatalf("setAppearance(%d) saved %d, want %d", tc.mode, savedMode, tc.wantMode)
		}
	}
}

func TestThemePreservesBrandAccentWithSystemPreferences(t *testing.T) {
	prefs := ui.Preferences{
		Accent:       ui.Hex("#3B8D99"), // e.g., Windows teal system accent
		TextScale:    1.25,
		HighContrast: true,
	}
	for _, p := range []palette{lightPalette(true, false), darkPalette(true, false)} {
		theme := p.uiTheme(prefs)
		if theme.Accent != p.Accent {
			t.Fatalf("system accent overwrote brand accent: got %+v, want %+v", theme.Accent, p.Accent)
		}
		if theme.InactiveAccent != p.Accent {
			t.Fatalf("inactive accent mismatch: got %+v, want %+v", theme.InactiveAccent, p.Accent)
		}
		if theme.FontSize <= 13 {
			t.Fatalf("expected TextScale 1.25 to scale FontSize > 13, got %v", theme.FontSize)
		}
	}
}

func TestLogoSVG(t *testing.T) {
	icons := map[string]*ui.SVG{
		"deskpeerLogoSVG": deskpeerLogoSVG,
		"monitorSVG":      monitorSVG,
		"laptopSVG":       laptopSVG,
		"shieldSVG":       shieldSVG,
		"keySVG":          keySVG,
		"linkSVG":         linkSVG,
		"alertSVG":        alertSVG,
		"infoSVG":         infoSVG,
		"chevronRightSVG": chevronRightSVG,
		"settingsSVG":     settingsSVG,
		"refreshSVG":      refreshSVG,
		"logOutSVG":       logOutSVG,
		"mailSVG":         mailSVG,
		"lockSVG":         lockSVG,
		"eyeSVG":          eyeSVG,
		"eyeOffSVG":       eyeOffSVG,
		"arrowRightSVG":   arrowRightSVG,
		"playSVG":         playSVG,
		"searchSVG":       searchSVG,
		"serverSVG":       serverSVG,
		"plusSVG":         plusSVG,
		"closeSVG":        closeSVG,
		"copySVG":         copySVG,
		"checkSVG":        checkSVG,
	}
	for name, icon := range icons {
		if unsupported := icon.Unsupported(); len(unsupported) > 0 {
			t.Fatalf("%s has unsupported SVG features: %v", name, unsupported)
		}
	}
}

func TestLocalDeviceSelectionAndTimestamp(t *testing.T) {
	a := &app{
		user:       client.User{ID: "u-1", Email: "user@example.com"},
		identity:   &identity.Identity{DeviceID: "dev-controller"},
		localAgent: localAgentState{Configured: true, Registered: true, DeviceID: "dev-local", Email: "user@example.com"},
		devices: []client.Device{
			{ID: "dev-local", Name: "This-PC"},
			{ID: "dev-remote", Name: "Office-PC"},
		},
	}
	if !a.isLocalDevice(a.devices[0]) || a.isLocalDevice(a.devices[1]) {
		t.Fatalf("unexpected local device match")
	}
	if got := a.preferredDeviceID(a.devices); got != "dev-remote" {
		t.Fatalf("preferredDeviceID = %q, want dev-remote", got)
	}
	if got := a.preferredDeviceID(a.devices[:1]); got != "dev-local" {
		t.Fatalf("preferredDeviceID(local only) = %q, want dev-local", got)
	}
	if got := formatTimestamp(""); got != "—" {
		t.Fatalf("formatTimestamp(\"\") = %q, want —", got)
	}
	if got := formatTimestamp("2026-11-29T04:55:56Z"); len(got) != 16 || got[10] != ' ' {
		t.Fatalf("formatTimestamp(RFC3339) = %q, want YYYY-MM-DD HH:MM", got)
	}
}

func TestRenderUIViews(t *testing.T) {
	origLocale, origChosen, origSet, origVersion, origIsDev := appLocale, appChosenLocale, appSetLocale, appVersion, appIsDev
	t.Cleanup(func() {
		appLocale = origLocale
		appChosenLocale = origChosen
		appSetLocale = origSet
		appVersion = origVersion
		appIsDev = origIsDev
	})
	appLocale = func() string { return "zh-Hans" }
	appChosenLocale = func() string { return "zh-Hans" }
	appSetLocale = func(string) {}
	appVersion = func() string { return "0.0.2" }
	appIsDev = func() bool { return false }

	outDir := os.Getenv("DESKPEER_UI_PREVIEW_DIR")

	newSampleApp := func(appearance int) *app {
		return &app{
			client:                 client.New(defaultServerURL),
			appearance:             appearance,
			status:                 "已登录：yangguofeng919@gmail.com",
			settingsStatus:         "Unattended access is on for this PC's Agent.",
			localUnattendedEnabled: true,
			closeBehavior:          0,
			email:                  "yangguofeng919@gmail.com",
			user:                   client.User{ID: "u-1", Email: "yangguofeng919@gmail.com"},
			identity:               &identity.Identity{DeviceID: "dev-controller-0000"},
			localAgent:             localAgentState{Configured: true, Registered: true, DeviceID: "dev-local-1111", Email: "yangguofeng919@gmail.com"},
			devices: []client.Device{
				{ID: "dev-local-1111", Name: "DESKTOP-P68O8P6", Platform: "windows", CreatedAt: "2026-11-29T04:55:56Z", LastSeenAt: ""},
				{ID: "dev-9a8b7c6d-1001", Name: "Office-Workstation", Platform: "windows", CreatedAt: "2026-11-28T09:10:00Z", LastSeenAt: "2026-11-29T05:10:00Z"},
				{ID: "dev-4f3e2d1c-2222", Name: "MacBook-Pro-14", Platform: "darwin", CreatedAt: "2026-11-27T13:40:00Z", LastSeenAt: "2026-11-29T04:50:00Z"},
				{ID: "dev-7b6a5c4d-3333", Name: "Ubuntu-Build-Box", Platform: "linux", CreatedAt: "2026-11-25T06:05:00Z", LastSeenAt: "2026-11-29T02:15:00Z"},
			},
			selected: "dev-9a8b7c6d-1001",
		}
	}

	renderAndSave := func(name string, view func(*ui.Context), w, h int) {
		img := ui.Render(view, w, h, 2)
		if img == nil || img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
			t.Fatalf("render %s produced empty image", name)
		}
		if outDir == "" {
			return
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", outDir, err)
		}
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	for _, mode := range []struct {
		suffix string
		mode   int
	}{{"light", appearanceLight}, {"dark", appearanceDark}} {
		wsApp := newSampleApp(mode.mode)
		wsApp.user = client.User{}
		wsApp.activeNav = navWorkspace
		renderAndSave("workspace_"+mode.suffix, wsApp.view, 1060, 700)

		devApp := newSampleApp(mode.mode)
		devApp.activeNav = navWorkspace
		renderAndSave("devices_"+mode.suffix, devApp.view, 1060, 700)

		settingsApp := newSampleApp(mode.mode)
		settingsApp.activeNav = navSettings
		renderAndSave("settings_"+mode.suffix, settingsApp.view, 1060, 700)
	}

	regApp := newSampleApp(appearanceLight)
	regApp.user = client.User{}
	regApp.authMode = authModeRegister
	regApp.availableUpdateVersion = "v0.0.7"
	renderAndSave("register_light", regApp.view, 1060, 700)

	hostApp := newSampleApp(appearanceLight)
	hostApp.user = client.User{}
	hostApp.activeNav = navLocalHost
	renderAndSave("localhost_light", hostApp.view, 1060, 700)

	localOnlyApp := newSampleApp(appearanceLight)
	localOnlyApp.devices = localOnlyApp.devices[:1]
	localOnlyApp.selected = "dev-local-1111"
	localOnlyApp.copyStatus = "copied"
	localOnlyApp.copiedDeviceID = "dev-local-1111"
	renderAndSave("devices_local_light", localOnlyApp.view, 1060, 700)

	unattendedApp := newSampleApp(appearanceDark)
	unattendedApp.unattendedConnect = true
	unattendedApp.expandedDeviceID = "dev-4f3e2d1c-2222"
	unattendedApp.availableUpdateVersion = "v0.0.7"
	renderAndSave("devices_unattended_dark", unattendedApp.view, 1060, 700)

	// Session dark stage
	sessApp := newSampleApp(appearanceLight)
	cs := &controllerSession{
		app:    sessApp,
		status: "60 fps · 1920x1080 · P2P",
		monitors: []protocol.MonitorInfo{
			{ID: 0, Width: 2560, Height: 1440, RefreshRate: 165, Primary: true},
			{ID: 1, Width: 1920, Height: 1080, RefreshRate: 60},
		},
		selectedMonitor: 0,
		resolutionPresets: []protocol.ResolutionPreset{
			{Name: "Native (2560x1440)", Width: 2560, Height: 1440},
			{Name: "1080p", Width: 1920, Height: 1080},
			{Name: "720p", Width: 1280, Height: 720},
		},
		videoFPSIndex:        1,
		videoResolutionIndex: 0,
		filesReady:           true,
	}
	cs.audioSystemOn.Store(true)
	sessApp.session = cs
	renderAndSave("session_dark", sessApp.sessionView, 1120, 720)
}
