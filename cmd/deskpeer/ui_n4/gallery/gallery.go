package gallery

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/ui_n4/devices"
	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// State holds interactive preview controls for the standalone DESKPEER_UI_GALLERY=1 window.
type State struct {
	Dark         bool
	HighContrast bool
	SelectedID   string
	Mode         uibridge.DevicesViewMode
	BitrateMbps  int
	ToggleDemo   bool
}

// NewState creates a populated sample gallery with 5 devices to preview the D01 spring carousel live.
func NewState() *State {
	return &State{
		SelectedID:  "mac-studio",
		BitrateMbps: 18,
		ToggleDemo:  true,
	}
}

// Render draws the standalone N4 Ceramic component & carousel calibration gallery.
func (s *State) Render(c *ui.Context) {
	tok := styles.Resolve(s.Dark, s.HighContrast)
	ui.Themed(c, styles.UITheme(tok, c.Preferences())).Fill().Background(tok.ColorCanvasBG).Children(func() {
		ui.Column(c).Fill().Children(func() {
			kit.TopBar(c, tok, kit.TopBarConfig{
				Version:      "Gallery",
				Subtitle:     "N4 Ceramic Kit",
				SignalLabel:  "Design Tokens",
				SignalOnline: true,
				SignalRTTMs:  12,
				Tabs: []kit.SegmentItem{
					{Label: "Carousel (D01)", Icon: icons.GridCarousel},
					{Label: "List (D02)", Icon: icons.ListInspector},
				},
				ActiveTab: int(s.Mode),
				OnSelectTab: func(i int) {
					s.Mode = uibridge.DevicesViewMode(i)
				},
				RightSlot: func() {
					themeIdx := 0
					if s.Dark {
						themeIdx = 1
					}
					kit.SegmentedGroove(c, tok, []kit.SegmentItem{
						{Label: "Light"},
						{Label: "Dark"},
					}, themeIdx, false, true, false, func(i int) {
						s.Dark = i == 1
					})
				},
			})

			sample := s.sampleAppState()
			act := uibridge.Actions{
				SelectDevice: func(id string) { s.SelectedID = id },
				SetDevicesViewMode: func(m uibridge.DevicesViewMode) {
					s.Mode = m
				},
			}.Safe()
			devices.Render(c, tok, sample, act, false)
		})
	})
}

func (s *State) sampleAppState() uibridge.AppState {
	devs := []uibridge.DeviceSummary{
		{ID: "mac-studio", Name: "Studio MacBook Pro", Platform: "darwin", DeviceCode: "839 204 617", Online: true, Controllable: true, Favorite: true, Group: "Studio", AuthPolicy: "unattended", PreferredCodec: "VP9", LastIP: "192.168.1.24", LastSeenLabel: "Online"},
		{ID: "win-rig", Name: "Render Rig · RTX", Platform: "windows", DeviceCode: "402 915 703", Online: true, Controllable: true, Group: "Lab", AuthPolicy: "attended", PreferredCodec: "AV1", LastIP: "192.168.1.48", LastSeenLabel: "Online"},
		{ID: "linux-box", Name: "Build Node Linux", Platform: "linux", DeviceCode: "309 418 220", Online: true, Controllable: true, Group: "Server", AuthPolicy: "trusted", PreferredCodec: "VP8", LastIP: "10.0.4.12", LastSeenLabel: "Online"},
		{ID: "office-pc", Name: "Office ThinkPad", Platform: "windows", DeviceCode: "518 773 109", Online: false, Controllable: true, Group: "Office", AuthPolicy: "attended", WakeMAC: "AA:BB:CC:11:22:33", LastSeenLabel: "2h ago"},
		{ID: "mini-m4", Name: "Mac mini M4", Platform: "darwin", DeviceCode: "774 290 641", Online: true, Controllable: true, Group: "Home", AuthPolicy: "unattended", PreferredCodec: "VP9", LastSeenLabel: "Online"},
	}
	for i := range devs {
		devs[i].Selected = devs[i].ID == s.SelectedID
	}
	return uibridge.AppState{
		Version:           "0.0.45",
		Dark:              s.Dark,
		HighContrast:      s.HighContrast,
		SignedIn:          true,
		UserEmail:         "designer@deskpeer.dev",
		ActiveTab:         uibridge.TabPrimary,
		DevicesMode:       s.Mode,
		Devices:           devs,
		TotalDeviceCount:  len(devs),
		OnlineDeviceCount: 4,
		SelectedDeviceID:  s.SelectedID,
		Signal: uibridge.SignalTelemetry{
			ServerLabel:    "Default server",
			Online:         true,
			RTTMs:          14,
			TransportLabel: "P2P Direct",
		},
	}
}
