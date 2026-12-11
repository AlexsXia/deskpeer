package main

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit/theme"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func TestFlatPaletteThemesRenderSharedComponents(t *testing.T) {
	cases := []struct {
		name string
		id   string
		p    palette
	}{
		{"12t-light", PresetID12T, lightPalette(false, false)},
		{"12t-dark", PresetID12T, darkPalette(false, false)},
		{"minimal-light", PresetIDMinimal, minimalLightPalette(false, false)},
		{"minimal-dark", PresetIDMinimal, minimalDarkPalette(false, false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.p.themeStyle(tc.id)
			if st.ID() != tc.id || st.Dark() != tc.p.Dark {
				t.Fatalf("theme identity = %q dark=%v", st.ID(), st.Dark())
			}
			selected := 0
			view := func(c *ui.Context) {
				ui.Themed(c, tc.p.uiTheme(c.Preferences())).Fill().Background(st.Color(styles.ColorCanvas)).Padding(20).Gap(10).Children(func() {
					theme.Button(c, st, "Primary", theme.ButtonPrimary, theme.ButtonOpts{Height: 36, Radius: 8}, nil)
					theme.Card(c, st, theme.CardBase, theme.CardOpts{PadV: 12, PadH: 12, Gap: 6, Radius: 10}, func() {
						ui.Text(c, "Card").FontSize(st.FontSize(styles.TextRoleBody)).TextColor(st.Color(styles.ColorTextPrimary))
					})
					theme.Field(c, st, "", theme.TextFieldOpts{Label: "Name", Placeholder: "Name"})
					theme.Segmented(c, st, []theme.SegmentItem{{Label: "One"}, {Label: "Two"}}, selected, theme.SegmentedOpts{ReduceMotion: true})
					theme.StatusPill(c, st, "Online", styles.ToneSuccess, true)
					theme.ToggleRow(c, st, theme.ToggleRowOpts{Title: "Wi-Fi", On: true, ReduceMotion: true})
					theme.ListRow(c, st, "Device", false, theme.ListRowOpts{ReduceMotion: true}, nil, func() {
						ui.Text(c, "Laptop").FontSize(st.FontSize(styles.TextRoleBody)).TextColor(st.Color(styles.ColorTextPrimary))
					})
					theme.BottomBar(c, st, theme.BottomBarOpts{MaxWidth: 520}, func() {
						ui.Text(c, "Dock").FontSize(st.FontSize(styles.TextRoleBody)).TextColor(st.Color(styles.ColorTextPrimary))
					})
					theme.MenuRow(c, st, theme.MenuRowOpts{Icon: icons.Settings, Label: "Settings", ShowThumb: true})
					theme.Button(c, st, "Fit", theme.ButtonTool, theme.ButtonOpts{
						Height: 26, PadX: 9, Radius: 7, FontSize: 11.5,
						BorderColor: st.Color(styles.ColorBorder), BorderWidth: 1,
					}, nil)
					theme.Button(c, st, "Active", theme.ButtonTool, theme.ButtonOpts{
						Height: 26, PadX: 9, Radius: 7, FontSize: 11.5, Active: true,
						PressedBackground: st.Color(styles.ColorSurfaceHover), NoHoverSurface: true,
					}, nil)
					theme.Card(c, st, theme.CardDanger, theme.CardOpts{
						Row: true, PadV: 10, PadH: 12, Gap: 8, Radius: 8, AlignStart: true,
					}, func() {
						ui.Text(c, "Error").FontSize(12).TextColor(st.Color(styles.ColorDanger))
					})
				})
			}
			img := ui.Render(view, 760, 760, 1)
			if img == nil || img.Bounds().Dx() != 760 || img.Bounds().Dy() != 760 {
				t.Fatalf("unexpected render bounds: %v", img)
			}
		})
	}
}

func TestRemainingFlatLeavesRender(t *testing.T) {
	cases := []struct {
		name string
		id   string
		p    palette
	}{
		{"12t-light", PresetID12T, lightPalette(false, false)},
		{"12t-dark", PresetID12T, darkPalette(false, false)},
		{"minimal-light", PresetIDMinimal, minimalLightPalette(false, false)},
		{"minimal-dark", PresetIDMinimal, minimalDarkPalette(false, false)},
		{"n4-legacy", PresetIDN4, lightPalette(false, false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.p.PresetID = tc.id
			view := func(c *ui.Context) {
				ui.Themed(c, tc.p.uiTheme(c.Preferences())).Fill().Background(tc.p.OpaqueBG).Padding(20).Gap(10).Children(func() {
					sessionToolButton(c, tc.p, "Fit", false, false, false, nil)
					sessionToolButton(c, tc.p, "Active", true, false, false, nil)
					sessionToolButton(c, tc.p, "Stop", false, true, false, nil)
					dangerButton(c, tc.p, "Remove", nil, false, nil)
					errorBanner(c, tc.p, "Unable to connect", "Please try again.")
				})
			}
			img := ui.Render(view, 520, 320, 1)
			if img == nil || img.Bounds().Dx() != 520 || img.Bounds().Dy() != 320 {
				t.Fatalf("unexpected render bounds: %v", img)
			}
		})
	}
}

func TestFlatLeavesMatchLegacyRendering(t *testing.T) {
	p := lightPalette(false, false)
	p.PresetID = PresetID12T
	states := []struct {
		name                     string
		active, danger, disabled bool
	}{
		{"idle", false, false, false},
		{"active", true, false, false},
		{"danger", false, true, false},
		{"disabled", false, false, true},
	}
	for _, tc := range states {
		t.Run("tool-"+tc.name, func(t *testing.T) {
			current := renderLeaf(t, p, func(c *ui.Context) {
				sessionToolButton(c, p, "Fit", tc.active, tc.danger, tc.disabled, nil)
			})
			legacy := renderLeaf(t, p, func(c *ui.Context) {
				legacySessionToolButton(c, p, "Fit", tc.active, tc.danger, tc.disabled, nil)
			})
			assertSameImage(t, current, legacy)
		})
	}
	for _, disabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("danger-button-disabled-%v", disabled), func(t *testing.T) {
			current := renderLeaf(t, p, func(c *ui.Context) {
				dangerButton(c, p, "Remove", nil, disabled, nil)
			})
			legacy := renderLeaf(t, p, func(c *ui.Context) {
				legacyDangerButton(c, p, "Remove", nil, disabled, nil)
			})
			assertSameImage(t, current, legacy)
		})
	}
	for _, tc := range states {
		t.Run("host-overlay-"+tc.name, func(t *testing.T) {
			current := renderLeaf(t, p, func(c *ui.Context) {
				hostOverlayActionButton(c, p, "Pause", tc.active, tc.danger, tc.disabled, nil)
			})
			legacy := renderLeaf(t, p, func(c *ui.Context) {
				legacyHostOverlayActionButton(c, p, "Pause", tc.active, tc.danger, tc.disabled, nil)
			})
			assertSameImage(t, current, legacy)
		})
	}
	for _, full := range []bool{false, true} {
		t.Run(fmt.Sprintf("segmented-full-%v", full), func(t *testing.T) {
			current := renderLeaf(t, p, func(c *ui.Context) {
				idx := 1
				flatSegmented(c, p, &idx, "Mode", full, "One", "Two", "Three")
			})
			legacy := renderLeaf(t, p, func(c *ui.Context) {
				idx := 1
				legacyFlatSegmented(c, p, &idx, "Mode", full, "One", "Two", "Three")
			})
			assertSameImage(t, current, legacy)
		})
	}
	t.Run("host-overlay-icon", func(t *testing.T) {
		current := renderLeaf(t, p, func(c *ui.Context) {
			hostOverlayIconButton(c, p, icons.SVG(icons.Settings), "Settings", nil)
		})
		legacy := renderLeaf(t, p, func(c *ui.Context) {
			legacyHostOverlayIconButton(c, p, icons.SVG(icons.Settings), "Settings", nil)
		})
		assertSameImage(t, current, legacy)
	})
	for _, active := range []bool{false, true} {
		t.Run(fmt.Sprintf("filter-chip-active-%v", active), func(t *testing.T) {
			current := renderLeaf(t, p, func(c *ui.Context) {
				filterChip(c, p, "Online 3", active, nil)
			})
			legacy := renderLeaf(t, p, func(c *ui.Context) {
				legacyFilterChip(c, p, "Online 3", active, nil)
			})
			assertSameImage(t, current, legacy)
		})
	}
	t.Run("error-banner", func(t *testing.T) {
		current := renderLeaf(t, p, func(c *ui.Context) {
			errorBanner(c, p, "Unable to connect", "Please try again.")
		})
		legacy := renderLeaf(t, p, func(c *ui.Context) {
			legacyErrorBanner(c, p, "Unable to connect", "Please try again.")
		})
		assertSameImage(t, current, legacy)
	})
}

func renderLeaf(t *testing.T, p palette, fn func(*ui.Context)) image.Image {
	t.Helper()
	return ui.Render(func(c *ui.Context) {
		ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Background(p.OpaqueBG).Padding(20).Children(func() {
			fn(c)
		})
	}, 480, 160, 1)
}

func assertSameImage(t *testing.T, got, want image.Image) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds = %v, want %v", got.Bounds(), want.Bounds())
	}
	for y := got.Bounds().Min.Y; y < got.Bounds().Max.Y; y++ {
		for x := got.Bounds().Min.X; x < got.Bounds().Max.X; x++ {
			gr, gg, gb, ga := got.At(x, y).RGBA()
			wr, wg, wb, wa := want.At(x, y).RGBA()
			if gr != wr || gg != wg || gb != wb || ga != wa {
				t.Fatalf("pixel (%d,%d) = %04x%04x%04x%04x, want %04x%04x%04x%04x", x, y, gr, gg, gb, ga, wr, wg, wb, wa)
			}
		}
	}
}
