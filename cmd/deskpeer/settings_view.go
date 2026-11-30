package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/unattended"
)

func (a *app) settingsView(c *ui.Context, p palette) {
	a.languageIdx = currentLanguageIndex()

	ui.Scroll(c).Grow(1).WidthPercent(100).Background(p.WindowBG).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(20, 28, 28, 28).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(680).Gap(12).Children(func() {
				ui.Column(c).Gap(2).Padding(0, 2, 2, 2).Children(func() {
					tText(c, "Settings").FontSize(20).FontWeight(700).TextColor(p.Text)
					tText(c, "Manage appearance, language, unattended access, and updates.").FontSize(12).TextColor(p.TextMuted)
				})

				// Card 1: Appearance & language
				elevatedCard(c, p, 14, 18, 12, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Appearance").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							tText(c, "Follow Windows system theme or choose manually.").FontSize(11.5).TextColor(p.TextMuted)
						})
						if craftedSegmented(c, p, &a.appearance, tr("Appearance"), "Follow system", "Light", "Dark") {
							a.setAppearance(a.appearance)
						}
					})

					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Display language").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							tText(c, "Choose your preferred interface language.").FontSize(11.5).TextColor(p.TextMuted)
						})
						if craftedSegmented(c, p, &a.languageIdx, tr("Display language"), "Follow system", "简体中文", "English") {
							setLanguageByIndex(a.languageIdx)
						}
					})
				})

				// Card 2: Unattended access
				elevatedCard(c, p, 14, 18, 10, func() {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						iconWell(c, p, keySVG, 30, a.localUnattendedEnabled)
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							tText(c, "Unattended access").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							tText(c, a.settingsStatus).FontSize(11.5).TextColor(p.TextMuted)
						})
						if a.localUnattendedEnabled {
							ringStatusBadge(c, p, "Enabled", true)
						} else {
							ringStatusBadge(c, p, "Disabled", false)
						}
					})
					tText(c, "The PIN is stored only on this PC as an Argon2id hash. A controller encrypts it to this device's X25519 key.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
					field := tField(c, "New unattended PIN", func() {
						passwordInputField(c, p, &a.settingsPassword, passwordInputOptions{
							Label:       "New unattended PIN",
							Placeholder: "Enter a 6-digit PIN",
							ShowLabel:   "Show unattended PIN",
							HideLabel:   "Hide unattended PIN",
							Show:        &a.showSettingsPassword,
							Height:      36,
							HasError:    a.settingsErr != "",
							OnSubmit:    a.saveUnattendedPassword,
							OnChange: func() {
								if pin := unattended.NormalizePIN(a.settingsPassword); pin != a.settingsPassword {
									a.settingsPassword = pin
								}
								if a.settingsErr != "" {
									a.settingsErr = ""
								}
							},
						})
					})
					field.Description(trf("Exactly %d digits.", unattended.PINLength)).Error(tr(a.settingsErr))
					ui.Row(c).Gap(8).Children(func() {
						primaryButton(c, p, "Enable unattended access", shieldSVG, a.busy, a.saveUnattendedPassword).Height(34)
						secondaryButton(c, p, "Disable", nil, a.busy || !a.localUnattendedEnabled, a.disableUnattended).Height(34)
					})
				})

				// Card 3: Window & tray
				elevatedCard(c, p, 14, 18, 8, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Window & tray").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							tText(c, "When closing DeskPeer").FontSize(11.5).TextColor(p.TextMuted)
						})
						if craftedSegmented(c, p, &a.closeBehavior, tr("Window close behavior"), "Minimize to tray", "Exit directly") {
							a.setCloseBehavior(a.closeBehavior)
						}
					})
					closeDescription := "DeskPeer keeps running in the background and can be reopened from the notification area."
					if a.closeBehavior == 1 {
						closeDescription = "Closing DeskPeer quits it completely."
					}
					tText(c, closeDescription).FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
				})

				// Card 4: Account
				elevatedCard(c, p, 14, 18, 8, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
						iconWell(c, p, lockSVG, 30, false)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Current account").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							account := strings.TrimSpace(a.user.Email)
							if account == "" {
								account = tr("Not signed in")
							}
							ui.Text(c, account).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Tooltip(account)
						})
						if a.user.ID == "" {
							secondaryButton(c, p, "Sign in", arrowRightSVG, false, func() {
								a.selectNav(navWorkspace)
							}).Height(32)
						} else {
							secondaryButton(c, p, "Sign out", logOutSVG, false, a.signOut).Height(32)
						}
					})
				})

				// Card 5: About & updates
				elevatedCard(c, p, 14, 18, 6, func() {
					ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
						iconWell(c, p, serverSVG, 30, false)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "About & updates").FontSize(13.5).FontWeight(600).TextColor(p.Text)
							ui.Text(c, "DeskPeer v"+currentVersion()).FontSize(11.5).TextColor(p.TextMuted)
						})
						a.updateBadge(c, p)
					})
				})
			})
		})
	})
}
