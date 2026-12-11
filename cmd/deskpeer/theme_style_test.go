package main

import (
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
				})
			}
			img := ui.Render(view, 760, 760, 1)
			if img == nil || img.Bounds().Dx() != 760 || img.Bounds().Dy() != 760 {
				t.Fatalf("unexpected render bounds: %v", img)
			}
		})
	}
}
