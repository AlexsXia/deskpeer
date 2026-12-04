package kit_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/motion"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func TestSegmentedGrooveAndToggleSwitchInteraction(t *testing.T) {
	selected := 0
	toggled := false
	tok := styles.Resolve(false, false)

	view := func(c *ui.Context) {
		ui.Themed(c, styles.UITheme(tok, c.Preferences())).Fill().Background(tok.ColorCanvasBG).Padding(24).Gap(16).Children(func() {
			kit.SegmentedGroove(c, tok, []kit.SegmentItem{
				{Label: "My devices", Icon: icons.Monitor, Badge: "3"},
				{Label: "Remote code", Icon: icons.Link},
				{Label: "Settings", Icon: icons.Settings},
			}, selected, false, true, true, func(idx int) {
				selected = idx
			})
			kit.ToggleRow(c, tok, "Clipboard sync", "Share text seamlessly", toggled, false, true, func(v bool) {
				toggled = v
			})
		})
	}

	tt := ui.NewTester(view, 800, 400)
	if err := tt.Click("Remote code"); err != nil {
		t.Fatalf("click Remote code: %v", err)
	}
	if selected != 1 {
		t.Fatalf("selected = %d, want 1", selected)
	}
	if err := tt.Click("Clipboard sync"); err != nil {
		t.Fatalf("click Clipboard sync toggle: %v", err)
	}
	if !toggled {
		t.Fatal("expected toggle to flip true")
	}
}

func TestDeviceCarouselClickToCenterAndRenderLightDark(t *testing.T) {
	names := []string{"Alpha Mac", "Bravo Win", "Charlie Linux", "Delta Mini", "Echo Rig"}
	active := 0

	for _, dark := range []bool{false, true} {
		tok := styles.Resolve(dark, false)
		active = 0
		view := func(c *ui.Context) {
			ui.Themed(c, styles.UITheme(tok, c.Preferences())).Fill().Background(tok.ColorCanvasBG).Children(func() {
				kit.DeviceCarousel(c, tok, len(names), active, true, func(idx int) {
					active = idx
				}, func(idx int, pose motion.CarouselSlotPose) {
					name := names[idx]
					btn := ui.ButtonBase(c).Label(name).Fill().Radius(styles.RadiusXL).Padding(16)
					kind := styles.SurfaceRaised
					if pose.Role == motion.SlotCenterHero {
						kind = styles.SurfaceHero
					}
					styles.ApplySurface(btn, tok, kind, btn.Hovered(), false).Children(func() {
						ui.Text(c, name).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary)
					})
					if btn.Clicked() && pose.Role != motion.SlotCenterHero {
						active = idx
					}
				})
			})
		}

		tt := ui.NewTester(view, 1280, 720)
		if err := tt.Click("Bravo Win"); err != nil {
			t.Fatalf("dark=%v click right wing card Bravo Win: %v", dark, err)
		}
		if active != 1 {
			t.Fatalf("dark=%v active = %d, want 1 after clicking wing card", dark, active)
		}
		img := ui.Render(view, 1280, 720, 1)
		if img == nil || img.Bounds().Dx() != 1280 || img.Bounds().Dy() != 720 {
			t.Fatalf("dark=%v unexpected render bounds: %v", dark, img)
		}
	}
}

func TestBitrateSliderExitTransitionRepaintDoesNotPanic(t *testing.T) {
	tok := styles.Resolve(false, false)
	showSlider := true
	bitrate := 12

	view := func(c *ui.Context) {
		ui.Themed(c, styles.UITheme(tok, c.Preferences())).Fill().Background(tok.ColorCanvasBG).Padding(16).Children(func() {
			kit.KeycapButton(c, tok, "Switch pane", kit.ButtonOpts{Height: 32}, func() {
				showSlider = !showSlider
			})
			pane := ui.Column(c).WidthPercent(100)
			key := "slider"
			if !showSlider {
				key = "other"
			}
			motion.ApplyPageTransition(pane, key, false).Children(func() {
				if showSlider {
					kit.BitrateSlider(c, tok, "Bitrate", bitrate, 2, 50, 20, func(v int) {
						bitrate = v
					}, nil)
				} else {
					ui.Text(c, "Other tab")
				}
			})
		})
	}

	tt := ui.NewTester(view, 600, 300)
	if err := tt.Click("Switch pane"); err != nil {
		t.Fatalf("click Switch pane: %v", err)
	}
	if showSlider {
		t.Fatal("expected showSlider to toggle false")
	}
	if err := tt.Click("Switch pane"); err != nil {
		t.Fatalf("second click Switch pane: %v", err)
	}
}
