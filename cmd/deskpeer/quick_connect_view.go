package main

import "github.com/egoist/mygo/ui"

func (a *app) quickConnectView(c *ui.Context, p palette) {
	ui.Scroll(c).Grow(1).WidthPercent(100).Background(p.WindowBG).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(28, 32, 24, 32).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(428).Gap(14).Children(func() {
				elevatedCard(c, p, 24, 26, 14, func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						deskpeerMark(c, p, 36)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, "Connect with a remote code").FontSize(18).FontWeight(700).TextColor(p.Text)
							tText(c, "No DeskPeer account is required. The shared PC must approve the connection.").FontSize(12).LineHeight(1.4).TextColor(p.TextMuted)
							if a.user.ID != "" {
								tText(c, "Your account stays signed in while you use a remote code.").FontSize(11).LineHeight(1.4).TextColor(p.TextMuted)
							}
						})
					})

					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

					if a.err != "" {
						errorBanner(c, p, "Unable to connect", a.err)
					}

					tField(c, "Remote code", func() {
						textInputField(c, p, &a.guestCodeInput, textInputOptions{
							Label:       "Remote code",
							Placeholder: "123 456 789",
							Icon:        linkSVG,
							Height:      44,
							MaxLength:   11,
							Format:      formatGuestCodeInputWithCaret,
							Selection:   &a.guestCodeSelection,
							Autofill:    ui.AutofillOneTimeCode,
							AutoFocus:   true,
							HasError:    a.err != "",
							OnSubmit:    a.connectGuestCode,
							OnChange: func() {
								if a.err != "" {
									a.err = ""
								}
							},
						})
					})
					tText(c, "9 digits. Input or paste is grouped automatically as 123 456 789.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)

					craftedSegmented(c, p, &a.transportMode, tr("Transport"), "P2P", "TURN relay")

					connectLabel := "Connect"
					if a.busy {
						connectLabel = "Connecting…"
					}
					primaryButton(c, p, connectLabel, arrowRightSVG, a.busy, a.connectGuestCode).WidthPercent(100).Height(42)
					tText(c, "The remote PC will show a local approval prompt before screen or input is shared.").FontSize(11).LineHeight(1.4).TextColor(p.TextMuted)
				})
			})
		})
	})
}
