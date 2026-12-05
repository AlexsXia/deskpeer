package updater

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
	"syngnat.top/deskpeer/internal/ui/desktop/kit"
	"syngnat.top/deskpeer/internal/ui/desktop/styles"
)

// RenderDrawer draws D10: right-side N4 ceramic software update drawer covering all 4+ states.
func RenderDrawer(c *ui.Context, tok styles.Tokens, st uibridge.UpdateState, act uibridge.Actions, reduceMotion bool) {
	if !st.Open {
		return
	}
	kit.SideDrawerOverlay(c, tok, act.Translate("Software updates"), 400, act.Update.Close, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, act.Translate("Software updates")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary)
				ui.Text(c, fmt.Sprintf("%s v%s", act.Translate("Current version"), st.CurrentVersion)).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			})
			kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 30, true, false, reduceMotion, act.Update.Close)
		})

		kit.Divider(c, tok)

		ui.Scroll(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Gap(14).Children(func() {
				renderPhaseBody(c, tok, st, act)
			})
		})

		renderPhaseFooter(c, tok, st, act, reduceMotion)
	})
}

func renderPhaseBody(c *ui.Context, tok styles.Tokens, st uibridge.UpdateState, act uibridge.Actions) {
	switch st.Phase {
	case uibridge.UpdatePhaseChecking:
		kit.StatusPill(c, tok, act.Translate("Checking…"), styles.ToneAccent, true)
		kit.Groove(c, tok, 14, 14, 6, styles.RadiusMD, func() {
			ui.Text(c, act.Translate("Checking signed GitHub releases")).FontSize(styles.TextBase).FontWeight(700).TextColor(tok.ColorTextPrimary)
			ui.Text(c, act.Translate("Verifying Ed25519 signature and SHA-256 checksum metadata.")).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.4)
		})

	case uibridge.UpdatePhaseAvailable:
		kit.StatusPill(c, tok, fmt.Sprintf("v%s %s", st.AvailableVersion, act.Translate("Available")), styles.ToneSuccess, true)
		renderNotesBox(c, tok, st.ReleaseNotes, act.Translate("A signed update package is ready to download."))

	case uibridge.UpdatePhaseDownloading:
		pct := int(st.Progress * 100)
		kit.StatusPill(c, tok, fmt.Sprintf("%s %d%%", act.Translate("Downloading"), pct), styles.ToneAccent, true)
		kit.Groove(c, tok, 14, 14, 10, styles.RadiusMD, func() {
			ui.Text(c, fmt.Sprintf("%s v%s", act.Translate("Downloading update"), st.AvailableVersion)).
				FontSize(styles.TextBase).FontWeight(700).TextColor(tok.ColorTextPrimary)
			kit.ProgressBar(c, tok, st.Progress, styles.ToneNeutral)
			if st.ProgressDetail != "" {
				ui.Text(c, st.ProgressDetail).FontSize(styles.TextXS).TextColor(tok.ColorTextMuted)
			}
		})

	case uibridge.UpdatePhaseReady:
		kit.StatusPill(c, tok, act.Translate("Verified · Ready to install"), styles.ToneSuccess, true)
		renderNotesBox(c, tok, st.ReleaseNotes, act.Translate("Signature verified. Restart DeskPeer to apply the new release."))

	case uibridge.UpdatePhaseError:
		kit.StatusPill(c, tok, act.Translate("Update error"), styles.ToneDanger, true)
		kit.Banner(c, tok, icons.Alert, act.Translate("Unable to check or download update"), st.ErrorText, styles.ToneDanger, nil)

	case uibridge.UpdatePhaseDisabled:
		kit.StatusPill(c, tok, act.Translate("Managed externally"), styles.ToneWarning, true)
		kit.Groove(c, tok, 14, 14, 6, styles.RadiusMD, func() {
			ui.Text(c, act.Translate("In-app updates unavailable")).FontSize(styles.TextBase).FontWeight(700).TextColor(tok.ColorTextPrimary)
			ui.Text(c, st.DisabledReason).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)
		})

	default:
		kit.StatusPill(c, tok, act.Translate("Up to date"), styles.ToneSuccess, true)
		kit.Groove(c, tok, 14, 14, 6, styles.RadiusMD, func() {
			ui.Text(c, act.Translate("You are on the latest version")).FontSize(styles.TextBase).FontWeight(700).TextColor(tok.ColorTextPrimary)
			ui.Text(c, act.Translate("All releases are verified with DeskPeer's Ed25519 release key before installation.")).
				FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)
		})
	}
}

func renderNotesBox(c *ui.Context, tok styles.Tokens, notes, fallback string) {
	body := strings.TrimSpace(notes)
	if body == "" {
		body = fallback
	}
	kit.Groove(c, tok, 14, 14, 6, styles.RadiusMD, func() {
		ui.Text(c, body).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)
	})
}

func renderPhaseFooter(c *ui.Context, tok styles.Tokens, st uibridge.UpdateState, act uibridge.Actions, reduceMotion bool) {
	ui.Row(c).WidthPercent(100).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		kit.KeycapButton(c, tok, act.Translate("Close"), kit.ButtonOpts{Height: 36, ReduceMotion: reduceMotion}, act.Update.Close)
		ui.Box(c).Grow(1)
		switch st.Phase {
		case uibridge.UpdatePhaseAvailable:
			kit.PrimaryButton(c, tok, act.Translate("Download update"), kit.ButtonOpts{
				Icon:         icons.Download,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.Download)
		case uibridge.UpdatePhaseReady:
			kit.PrimaryButton(c, tok, act.Translate("Restart & install"), kit.ButtonOpts{
				Icon:         icons.Refresh,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.Install)
		case uibridge.UpdatePhaseDownloading:
			kit.KeycapButton(c, tok, act.Translate("Cancel download"), kit.ButtonOpts{
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.Cancel)
		case uibridge.UpdatePhaseChecking:
			kit.KeycapButton(c, tok, act.Translate("Working…"), kit.ButtonOpts{
				Height:       36,
				Disabled:     true,
				ReduceMotion: reduceMotion,
			}, nil)
		case uibridge.UpdatePhaseError:
			kit.KeycapButton(c, tok, act.Translate("Download on GitHub"), kit.ButtonOpts{
				Icon:         icons.Download,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.OpenURL)
			kit.PrimaryButton(c, tok, act.Translate("Retry"), kit.ButtonOpts{
				Icon:         icons.Refresh,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.Retry)
		default:
			kit.KeycapButton(c, tok, act.Translate("Check now"), kit.ButtonOpts{
				Icon:         icons.Refresh,
				Height:       36,
				ReduceMotion: reduceMotion,
			}, act.Update.CheckNow)
		}
	})
}

// RenderMacInstallModal draws D10: macOS Move-to-Applications prompt in N4 ceramic styling.
func RenderMacInstallModal(c *ui.Context, tok styles.Tokens, st uibridge.MacInstallState, act uibridge.Actions, reduceMotion bool) {
	if !st.Open {
		return
	}
	kit.ModalOverlay(c, tok, act.Translate("Install DeskPeer to Applications"), !st.Busy, act.MacInstall.Close, func() {
		ui.Box(c).Width(490).MaxWidthPercent(92).Children(func() {
			kit.HeroCard(c, tok, 22, 24, 14, func() {
				ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
					kit.StatusPill(c, tok, "macOS", styles.ToneWarning, true)
					ui.Text(c, act.Translate("Install DeskPeer to Applications")).FontSize(styles.TextLG).FontWeight(700).TextColor(tok.ColorTextPrimary).Grow(1)
					kit.IconKeycap(c, tok, icons.Close, act.Translate("Close"), 28, true, false, reduceMotion, act.MacInstall.Close)
				})
				kit.Groove(c, tok, 12, 14, 6, styles.RadiusMD, func() {
					ui.Text(c, st.Detail).FontSize(styles.TextSM).TextColor(tok.ColorTextSecondary).LineHeight(1.45)
					if st.Error != "" {
						ui.Text(c, st.Error).FontSize(styles.TextXS).TextColor(tok.ColorDanger)
					}
				})
				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					kit.KeycapButton(c, tok, act.Translate("Later"), kit.ButtonOpts{Height: 36, Disabled: st.Busy, ReduceMotion: reduceMotion}, act.MacInstall.Close)
					kit.PrimaryButton(c, tok, act.Translate("Move to Applications"), kit.ButtonOpts{
						Icon:         icons.Folder,
						Height:       36,
						Disabled:     st.Busy,
						ReduceMotion: reduceMotion,
					}, act.MacInstall.Install)
				})
			})
		})
	})
}
