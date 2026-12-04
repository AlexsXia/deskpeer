package main

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	uin4 "syngnat.top/deskpeer/cmd/deskpeer/ui_n4"
	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func isolateThemeHooksForTest(t *testing.T) {
	t.Helper()
	t.Setenv("DESKPEER_UI_PREFS_PATH", filepath.Join(t.TempDir(), "ui-prefs.json"))
	origSave, origSource := appSaveAppearance, appSetThemeSource
	appSaveAppearance = func(int) error { return nil }
	appSetThemeSource = func(mygo.ThemeSource) {}
	t.Cleanup(func() {
		appSaveAppearance = origSave
		appSetThemeSource = origSource
	})
}

func sampleN4Devices() []client.Device {
	return []client.Device{
		{ID: "dev-mac-1", Name: "Studio MacBook Pro", Platform: "darwin", DeviceCode: "839204617", Online: true, Favorite: true, GroupName: "Studio", AuthPolicy: "unattended", PreferredCodec: "vp9", LastIP: "192.168.1.24"},
		{ID: "dev-win-2", Name: "Render Rig · RTX", Platform: "windows", DeviceCode: "402915703", Online: true, GroupName: "Lab", AuthPolicy: "attended", PreferredCodec: "av1", LastIP: "192.168.1.48"},
		{ID: "dev-lin-3", Name: "Build Node Linux", Platform: "linux", DeviceCode: "309418220", Online: true, GroupName: "Server", AuthPolicy: "trusted", PreferredCodec: "vp8", LastIP: "10.0.4.12"},
		{ID: "dev-win-4", Name: "Office ThinkPad", Platform: "windows", DeviceCode: "518773109", Online: false, GroupName: "Office", AuthPolicy: "attended", MACAddress: "AA:BB:CC:11:22:33"},
		{ID: "dev-mac-5", Name: "Mac mini M4", Platform: "darwin", DeviceCode: "774290641", Online: true, GroupName: "Home", AuthPolicy: "unattended", PreferredCodec: "vp9"},
	}
}

func TestBidirectionalLiveSwitchBetweenLegacyAndN4(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/account/preferences" && r.Method == http.MethodPut {
			var body client.AccountPreferences
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"preferences": body,
				"available_presets": []map[string]any{
					{"id": "12t"}, {"id": "classic"}, {"id": "n4"},
				},
			})
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	a := newSettingsTestApp(appearanceDark)
	a.setAPIClient(client.New(srv.URL))
	a.devices = sampleN4Devices()
	a.selected = "dev-mac-1"
	a.signalOnline = true
	a.signalRTTMs = 18
	a.guestShare = guestcode.State{
		DeviceCode: "309418220",
		Code:       "615802941",
		ExpiresAt:  time.Now().Add(8 * time.Minute).Unix(),
		UpdatedAt:  time.Now().Unix(),
	}

	var updateMu sync.Mutex
	var pending []func()
	a.updateFn = func(fn func()) {
		updateMu.Lock()
		pending = append(pending, fn)
		updateMu.Unlock()
	}
	view := func(c *ui.Context) {
		for {
			updateMu.Lock()
			batch := pending
			pending = nil
			updateMu.Unlock()
			if len(batch) == 0 {
				break
			}
			for _, fn := range batch {
				fn()
			}
		}
		a.view(c)
	}
	t.Cleanup(func() { a.quitting.Store(true) })

	tt := ui.NewTester(view, 1280, 800)
	if a.isN4Active() {
		t.Fatal("expected legacy 12T preset active initially")
	}
	if !tt.HasText("Android auto-follows account preset changes.") {
		t.Fatal("expected legacy settings copy before switching to N4")
	}

	if err := tt.Click("N4 Ceramic Neumorphism"); err != nil {
		t.Fatalf("click N4 preset chip in legacy UI: %v", err)
	}
	if !a.isN4Active() {
		t.Fatal("expected N4 preset active after clicking N4 chip")
	}
	if a.appearance != appearanceLight {
		t.Fatalf("appearance = %d, want appearanceLight (%d) for N4 default", a.appearance, appearanceLight)
	}
	if tt.HasText("Android auto-follows account preset changes.") {
		t.Fatal("expected legacy settings view to unmount once N4 shell is active")
	}

	// Switch to My devices (D01 5-card carousel) & test click-to-center on wing card!
	if err := tt.Click("My devices"); err != nil {
		t.Fatalf("click My devices tab in N4 topbar: %v", err)
	}
	if !tt.HasText("Studio MacBook Pro") || !tt.HasText("List inspector") {
		t.Fatal("expected D01 carousel and bottom dock in N4 primary stage")
	}
	if err := tt.Click("Render Rig · RTX"); err != nil {
		t.Fatalf("click wing card Render Rig · RTX to center: %v", err)
	}
	if a.selected != "dev-win-2" {
		t.Fatalf("selected = %q, want dev-win-2 after clicking right wing card", a.selected)
	}

	// Switch to D02 List inspector
	if err := tt.Click("List inspector"); err != nil {
		t.Fatalf("click List inspector in N4 bottom dock: %v", err)
	}
	if !a.fleetListView {
		t.Fatal("expected fleetListView=true after selecting List inspector")
	}

	// Switch to D03 Remote code
	if err := tt.Click("Remote code"); err != nil {
		t.Fatalf("click Remote code tab in N4 topbar: %v", err)
	}
	if !tt.HasText("309 418 220") {
		t.Fatal("expected formatted fixed device code in N4 Remote code tab")
	}

	// Switch to D04 Settings -> switch back to legacy 12T
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings tab in N4 topbar: %v", err)
	}
	if err := tt.Click("12T Optical Workbench"); err != nil {
		t.Fatalf("click 12T preset button in N4 Settings to switch back: %v", err)
	}
	if a.isN4Active() {
		t.Fatal("expected N4 preset to deactivate after switching back to 12T")
	}
	if a.appearance != appearanceDark {
		t.Fatalf("appearance = %d, want appearanceDark (%d) after switching back to 12T", a.appearance, appearanceDark)
	}
	if !tt.HasText("Android auto-follows account preset changes.") {
		t.Fatal("expected legacy settings UI restored intact")
	}
}

func TestLegacyServerN4PresetFallbackAndPreservation(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			ThemePreset string `json:"theme_preset"`
			ColorMode   string `json:"color_mode"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.ThemePreset == PresetIDN4 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"invalid_theme_preset","message":"unsupported theme preset"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"preferences": map[string]any{
				"theme_preset": body.ThemePreset,
				"color_mode":   body.ColorMode,
			},
			"available_presets": []map[string]any{
				{"id": "12t"}, {"id": "classic"},
			},
		})
	}))
	defer srv.Close()

	c := client.New(srv.URL)
	c.SetTokens("tok", "")
	resp, err := c.UpdatePreferences(t.Context(), client.AccountPreferences{
		ThemePreset: PresetIDN4,
		ColorMode:   "light",
	})
	if err != nil {
		t.Fatalf("UpdatePreferences against legacy server failed: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2 (initial n4 + 12t fallback)", calls)
	}
	if resp.Preferences.ThemePreset != PresetIDN4 {
		t.Fatalf("resp ThemePreset = %q, want %q preserved locally", resp.Preferences.ThemePreset, PresetIDN4)
	}

	local := defaultLocalUIPrefs()
	local.AccountPrefs.ThemePreset = PresetIDN4
	legacyAvail := []client.ThemePresetDescriptor{{ID: "12t"}, {ID: "classic"}}
	preserved := preserveLegacyPreferences(client.AccountPreferences{ThemePreset: "12t"}, local, legacyAvail)
	if preserved.ThemePreset != PresetIDN4 {
		t.Fatalf("legacy server overwrote local N4 preset: got %q", preserved.ThemePreset)
	}

	upgradedAvail := []client.ThemePresetDescriptor{{ID: "12t"}, {ID: "classic"}, {ID: "n4"}}
	remoteChanged := preserveLegacyPreferences(client.AccountPreferences{ThemePreset: "12t"}, local, upgradedAvail)
	if remoteChanged.ThemePreset != "12t" {
		t.Fatalf("upgraded server remote switch to 12t should be honored, got %q", remoteChanged.ThemePreset)
	}
}

func TestTrayHiddenPausesUIVisibilityAndShowRestores(t *testing.T) {
	hid := 0
	a := &app{
		closeToTray:  true,
		hideToTrayFn: func() { hid++ },
	}
	if !a.isUIVisible() {
		t.Fatal("expected UI visible before hiding to tray")
	}
	a.hideToTray()
	if hid != 1 || a.isUIVisible() {
		t.Fatalf("after hideToTray: hid=%d isUIVisible=%v, want 1 & false", hid, a.isUIVisible())
	}
	a.showMainWindow()
	if !a.isUIVisible() {
		t.Fatal("expected UI visible again after showMainWindow")
	}
}

func TestN4ViewRendersCleanlyLightAndDark(t *testing.T) {
	isolateThemeHooksForTest(t)
	dumpDir := os.Getenv("DESKPEER_DUMP_N4_PNG_DIR")
	savePNG := func(name string, view func(*ui.Context), w, h int) {
		img := ui.Render(view, w, h, 2)
		if img == nil || img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
			t.Fatalf("empty N4 render for %s", name)
		}
		if dumpDir != "" {
			_ = os.MkdirAll(dumpDir, 0o755)
			f, err := os.Create(filepath.Join(dumpDir, name+".png"))
			if err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}

	setupSettingsTestLocale(t, "zh-Hans")
	a := newSettingsTestApp(appearanceLight)
	a.accountPrefs.ThemePreset = PresetIDN4
	a.signalOnline = true
	a.signalRTTMs = 14
	a.devices = sampleN4Devices()
	a.selected = "dev-mac-1"
	a.guestShare = guestcode.State{
		DeviceCode: "839204617",
		Code:       "402915703",
		ExpiresAt:  time.Now().Add(7 * time.Minute).Unix(),
		UpdatedAt:  time.Now().Unix(),
	}

	// D01 Light & Dark Carousel
	a.activeNav = navWorkspace
	a.fleetListView = false
	savePNG("d01_carousel_light", a.view, 1280, 800)

	a.appearance = appearanceDark
	savePNG("d01_carousel_dark", a.view, 1280, 800)

	// D02 List Inspector
	a.appearance = appearanceLight
	a.fleetListView = true
	a.activeNav = navFleet
	savePNG("d02_list_light", a.view, 1280, 800)

	// D03 Remote Code Dual Wing
	a.activeNav = navQuickConnect
	a.guestCodeInput = "309 418 220"
	savePNG("d03_remotecode_light", a.view, 1280, 800)

	// D04 Settings
	a.activeNav = navSettings
	a.settingsCategory = settingsCatAppearance
	savePNG("d04_settings_light", a.view, 1280, 800)

	// D06 Auth (signed out)
	a.user = client.User{}
	a.activeNav = navWorkspace
	savePNG("d06_auth_light", a.view, 1280, 800)

	// D09 Approval Modal
	a.user = client.User{ID: "u1", Email: "designer@deskpeer.dev"}
	a.hostApprovalOpen = true
	a.hostApproval = hostsession.ApprovalState{
		SessionID:       "sess-1",
		ControllerName:  "Studio MacBook Pro",
		ControllerOS:    "macOS",
		ControllerEmail: "designer@deskpeer.dev",
		ExpiresAt:       time.Now().Add(45 * time.Second).Unix(),
	}
	a.hostApprovalPermissions = protocol.DefaultAttendedPermissions()
	savePNG("d09_approval_light", a.view, 1280, 800)
	a.hostApprovalOpen = false

	// D07 Session Window + Diagnostics + File Transfer Card
	savePNG("d07_session_light", func(c *ui.Context) {
		uin4.RenderSessionWindow(c, uibridge.SessionState{
			Dark:            false,
			DeviceName:      "Studio MacBook Pro",
			CompactMeta:     "1440p · 60fps · P2P",
			Connected:       true,
			HasVideoFrame:   true,
			AudioEnabled:    true,
			UIPIWarningText: "Remote elevated window active (UAC / Admin)",
			Diagnostics: uibridge.SessionDiagnosticsState{
				Open:        true,
				RTTMs:       14.2,
				FPS:         60,
				PacketLoss:  0.02,
				BitrateMbps: 18.4,
				CodecLabel:  "VP9",
				Resolution:  "2560x1440",
				PathLabel:   "P2P",
				DecodeMode:  "Hardware / Adaptive",
				RTTHistory:  []float64{12, 14, 15, 13, 18, 14, 13, 12, 16, 14, 13, 14},
			},
			FileTransfer: uibridge.FileTransferCardState{
				Visible:    true,
				Active:     true,
				FileName:   "release-bundle.zip",
				Detail:     "48.2 MB / 80.0 MB · 14.2 MB/s",
				SentBytes:  482,
				TotalBytes: 800,
				Tone:       uibridge.ToastSuccess,
			},
		}, uibridge.SessionActions{Tr: tr}, nil)
	}, 1280, 800)
}

func TestN4CloseBehaviorPromptFlow(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)
	t.Setenv("DESKPEER_LOCAL_PREFS_PATH", filepath.Join(t.TempDir(), "local-prefs.json"))
	origTrayPref := appSetCloseToTrayPref
	origHide := appGetCloseToTrayPref
	appSetCloseToTrayPref = func(bool) error { return nil }
	t.Cleanup(func() {
		appSetCloseToTrayPref = origTrayPref
		appGetCloseToTrayPref = origHide
	})

	hid := 0
	a := newSettingsTestApp(appearanceLight)
	a.accountPrefs.ThemePreset = PresetIDN4
	a.hideToTrayFn = func() { hid++ }
	a.closePromptOpen = true

	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("When closing DeskPeer") {
		t.Fatal("expected N4 first-close prompt modal when closePromptOpen=true")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if a.closePromptOpen {
		t.Fatal("expected Cancel to close closePromptOpen")
	}

	a.closePromptOpen = true
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Minimize to tray"); err != nil {
		t.Fatalf("click Minimize to tray: %v", err)
	}
	if a.closePromptOpen || !a.closeToTray || !a.closeBehaviorChosen || hid != 1 {
		t.Fatalf("unexpected close choice state: prompt=%v tray=%v chosen=%v hid=%d",
			a.closePromptOpen, a.closeToTray, a.closeBehaviorChosen, hid)
	}
}

func TestN4SettingsOmitsCodecAndBitrateAndSessionDisplayHasBoth(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceLight)
	a.quitting.Store(true)
	a.accountPrefs.ThemePreset = PresetIDN4
	a.activeNav = navSettings
	a.settingsCategory = settingsCatMedia

	settingsTT := ui.NewTester(a.view, 1280, 800)
	if !settingsTT.HasText("Session Channels & Display") {
		t.Fatal("expected N4 Settings media panel heading")
	}
	for _, forbidden := range []string{"Preferred codec", "Bitrate cap"} {
		if settingsTT.HasText(forbidden) {
			t.Fatalf("unexpected %q inside N4 Settings panel; should live in session Display menu", forbidden)
		}
	}

	cs := &controllerSession{
		app:             a,
		targetName:      "Studio-Mac",
		monitors:        []protocol.MonitorInfo{{ID: 0, Width: 2560, Height: 1440, RefreshRate: 60, Primary: true}},
		selectedMonitor: 0,
		resolutionPresets: []protocol.ResolutionPreset{
			{Name: "Native", Width: 2560, Height: 1440},
			{Name: "1080p", Width: 1920, Height: 1080},
			{Name: "720p", Width: 1280, Height: 720},
		},
		videoFPSIndex:          1,
		videoResolutionIndex:   0,
		videoCodecChoices:      []protocol.VideoCodec{protocol.VideoCodecAuto, protocol.VideoCodecAV1, protocol.VideoCodecVP9, protocol.VideoCodecVP8},
		videoCodecIndex:        0,
		displayPopoverOpen:     true,
		permissions:            protocol.AllPermissions(),
		heldKeys:               make(map[heldKey]bool),
		suppressedShortcutKeys: make(map[uint32]bool),
	}
	cs.firstFrameReady.Store(true)
	a.session = cs

	sessTT := ui.NewTester(a.renderN4SessionView, 1280, 800)
	for _, want := range []string{"Display & quality", "Codec", "Bitrate cap", "24M", "VP9"} {
		if !sessTT.HasText(want) {
			t.Fatalf("expected %q in N4 session Display popover", want)
		}
	}
	if err := sessTT.Click("24M"); err != nil {
		t.Fatalf("click 24M in N4 session popover: %v", err)
	}
	if a.accountPrefs.BitrateCapMbps != 24 {
		t.Fatalf("N4 session bitrate commit = %d, want 24", a.accountPrefs.BitrateCapMbps)
	}
	if err := sessTT.Click("VP9"); err != nil {
		t.Fatalf("click VP9 in N4 session popover: %v", err)
	}
	if a.accountPrefs.DefaultCodec != "vp9" {
		t.Fatalf("N4 session codec commit = %q, want vp9", a.accountPrefs.DefaultCodec)
	}
}
