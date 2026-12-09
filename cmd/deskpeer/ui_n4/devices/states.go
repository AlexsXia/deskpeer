package devices

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

func renderEmptyState(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	hasFilters := strings.TrimSpace(st.DeviceQuery) != "" || st.StatusFilter != 0
	if st.TotalDeviceCount > 0 && hasFilters {
		kit.EmptyStateCard(
			c, tok,
			icons.Search,
			act.Translate("No matching devices"),
			act.Translate("Try clearing the search query or switching back to all devices."),
			act.Translate("Clear filters"),
			reduceMotion,
			func() {
				act.SetDeviceQuery("")
				act.SetStatusFilter(0)
			},
		)
		return
	}

	renderDualPathEmptyOnboarding(c, tok, st, act, reduceMotion)
}

func renderDualPathEmptyOnboarding(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	sh := st.LocalShare
	tempCode := "--- --- ---"
	if sh.TempCodeActive && strings.TrimSpace(sh.TempGuestCode) != "" {
		tempCode = sh.TempGuestCode
	}

	ui.Scroll(c).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(28, 24).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(760).Gap(16).Children(func() {
				// Intro header
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
					well := ui.Column(c).Width(44).Height(44).Radius(styles.RadiusMD).Center().Shrink(0)
					styles.ApplySurface(well, tok, styles.SurfacePrimary, false, false).Children(func() {
						ui.Icon(c, icons.SVG(icons.Monitor)).Size(float32(icons.SizeLG), float32(icons.SizeLG)).TextColor(tok.ColorTextOnPrimary)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, act.Translate("No remote devices yet")).FontSize(styles.TextXL).FontWeight(700).TextColor(tok.ColorTextPrimary)
						ui.Text(c, act.Translate("Pick either method below to start your first remote connection.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary)
					})
					kit.KeycapButton(c, tok, act.Translate("Quick start guide"), kit.ButtonOpts{
						Icon:         icons.Help,
						Height:       34,
						ReduceMotion: reduceMotion,
					}, act.OpenOnboarding)
				})

				// Dual-path side-by-side onboarding cards
				ui.Row(c).WidthPercent(100).Gap(16).AlignItems(ui.Stretch).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						kit.HeroCard(c, tok, 18, 20, 12, func() {
							ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, act.Translate("Control your own computer")).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary).Grow(1)
								kit.StatusPill(c, tok, act.Translate("Same account"), styles.ToneAccent, false)
							})
							ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
								ui.Text(c, act.Translate("1. Install DeskPeer on the other computer.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary)
								ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, act.Translate("2. Sign in with:")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).Shrink(0)
									if strings.TrimSpace(st.UserEmail) != "" {
										kit.StatusPill(c, tok, st.UserEmail, styles.ToneNeutral, false)
									}
								})
								ui.Text(c, act.Translate("3. The computer appears here automatically — click or double-click to connect.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)
							})
							ui.Box(c).Grow(1)
							ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
								ui.Box(c).Grow(1).Children(func() {
									kit.KeycapButton(c, tok, act.Translate("Refresh devices"), kit.ButtonOpts{
										Icon:         icons.Refresh,
										Height:       36,
										FullWidth:    true,
										ReduceMotion: reduceMotion,
									}, act.RefreshDevices)
								})
								if st.Auth.ShowMacPermsBtn {
									kit.KeycapButton(c, tok, act.Translate("macOS permissions"), kit.ButtonOpts{
										Icon:         icons.Shield,
										Height:       36,
										ReduceMotion: reduceMotion,
									}, act.OpenMacPermissions)
								}
							})
						}).Fill()
					})

					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						kit.HeroCard(c, tok, 18, 20, 12, func() {
							ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, act.Translate("Connect via Remote code")).FontSize(styles.TextMD).FontWeight(700).TextColor(tok.ColorTextPrimary).Grow(1)
								kit.StatusPill(c, tok, act.Translate("Instant"), styles.ToneSuccess, true)
							})
							ui.Text(c, act.Translate("Connect to any computer immediately with a 9-digit code, or let someone control this PC.")).
								FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)

							kit.Groove(c, tok, 10, 12, 6, styles.RadiusMD, func() {
								ui.Text(c, act.Translate("This PC temporary code")).FontSize(styles.TextXS).FontWeight(500).TextColor(tok.ColorTextSecondary)
								ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Text(c, tempCode).FontSize(styles.TextLG).FontWeight(700).LetterSpacing(1.5).TextColor(tok.ColorTextPrimary).Grow(1).SingleLine()
									copyLbl := act.Translate("Copy")
									if sh.TempCopied {
										copyLbl = act.Translate("Copied")
									}
									kit.KeycapButton(c, tok, copyLbl, kit.ButtonOpts{
										Icon:         icons.Copy,
										Height:       28,
										Disabled:     !sh.TempCodeActive,
										ReduceMotion: reduceMotion,
									}, act.CopyTempCode)
								})
							})

							ui.Box(c).Grow(1)
							ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
								kit.KeycapButton(c, tok, act.Translate("Add external device"), kit.ButtonOpts{
									Icon:         icons.Plus,
									Height:       36,
									ReduceMotion: reduceMotion,
								}, act.OpenAddExternal)
								ui.Box(c).Grow(1).Children(func() {
									kit.PrimaryButton(c, tok, act.Translate("Enter remote code to connect"), kit.ButtonOpts{
										TrailingIcon: icons.ArrowRight,
										Height:       36,
										FullWidth:    true,
										ReduceMotion: reduceMotion,
									}, func() {
										act.SelectTab(uibridge.TabRemoteCode)
									})
								})
							})
						}).Fill()
					})
				})
			})
		})
	})
}

func renderDeleteConfirmModal(c *ui.Context, tok styles.Tokens, st uibridge.AppState, act uibridge.Actions, reduceMotion bool) {
	targetID := strings.TrimSpace(st.Connect.ConfirmDeleteID)
	if targetID == "" {
		return
	}
	targetName := targetID
	for _, d := range st.Devices {
		if d.ID == targetID {
			targetName = d.Name
			break
		}
	}

	kit.ModalOverlay(c, tok, act.Translate("Confirm device removal"), true, act.CancelDeleteDevice, func() {
		ui.Box(c).Width(440).MaxWidthPercent(92).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
					kit.StatusPill(c, tok, act.Translate("Destructive action"), styles.ToneDanger, true)
					ui.Box(c).Grow(1)
					kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, act.CancelDeleteDevice)
				})
				ui.Text(c, fmt.Sprintf("%s %s?", act.Translate("Remove device"), targetName)).
					FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
				ui.Text(c, act.Translate("This device will be unlinked from your account. You can re-add it anytime by signing in again on that machine.")).
					FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)

				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Cancel"), kit.ButtonOpts{Height: 36, ReduceMotion: reduceMotion}, act.CancelDeleteDevice)
					kit.DangerButton(c, tok, act.Translate("Confirm remove"), true, kit.ButtonOpts{
						Icon:         icons.Trash,
						Height:       36,
						ReduceMotion: reduceMotion,
					}, func() {
						act.ConfirmDeleteDevice(targetID)
					})
				})
			})
		})
	})
}
