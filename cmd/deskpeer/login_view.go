package main

import (
	"github.com/egoist/mygo/ui"
)

const (
	authModeSignIn = iota
	authModeRegister
)

func (a *app) signInWorkspace(c *ui.Context, p palette) {
	registering := a.authMode == authModeRegister
	title := "Sign in to DeskPeer"
	subtitle := "Connect to your registered computers, or share this PC with your other devices."
	errorTitle := "Unable to sign in"
	note := "Sign in with the email and password you registered."
	if registering {
		title = "Create your DeskPeer account"
		subtitle = "Create an account to connect your computers and share this PC."
		errorTitle = "Unable to create account"
		note = "No invitation required. Create an account directly on this server."
	}

	ui.Scroll(c).Grow(1).WidthPercent(100).Background(p.WindowBG).Children(func() {
		ui.Column(c).WidthPercent(100).AlignItems(ui.Center).Padding(28, 32, 24, 32).Children(func() {
			ui.Column(c).WidthPercent(100).MaxWidth(428).Gap(14).Children(func() {
				elevatedCard(c, p, 24, 26, 14, func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						deskpeerMark(c, p, 36)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							tText(c, title).FontSize(18).FontWeight(700).TextColor(p.Text)
							tText(c, subtitle).FontSize(12).LineHeight(1.4).TextColor(p.TextMuted)
						})
					})

					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

					ui.Row(c).WidthPercent(100).Center().Children(func() {
						if craftedSegmented(c, p, &a.authMode, tr("Account access"), "Sign in", "Create account") {
							a.err = ""
							a.password = ""
							a.confirmPassword = ""
						}
					})

					if a.err != "" {
						errorBanner(c, p, errorTitle, a.err)
					}

					tField(c, "Email", func() {
						textInputField(c, p, &a.email, textInputOptions{
							Label:       "Email",
							Placeholder: "you@example.com",
							Icon:        mailSVG,
							Height:      40,
							Autofill:    ui.AutofillUsername,
							AutoFocus:   true,
							HasError:    a.err != "",
							OnSubmit:    a.submitAuth,
						})
					})

					tField(c, "Password", func() {
						passwordInputField(c, p, &a.password, passwordInputOptions{
							Label:       "Password",
							Placeholder: "Enter your password",
							Show:        &a.showPassword,
							Height:      40,
							Autofill:    ui.AutofillPassword,
							HasError:    a.err != "",
							OnSubmit:    a.submitAuth,
						})
					})

					if registering {
						tField(c, "Confirm password", func() {
							passwordInputField(c, p, &a.confirmPassword, passwordInputOptions{
								Label:       "Confirm password",
								Placeholder: "Repeat your password",
								Show:        &a.showPassword,
								Height:      40,
								Autofill:    ui.AutofillPassword,
								HasError:    a.err != "",
								OnSubmit:    a.signUp,
							})
						})
						tText(c, "Use at least 10 characters.").FontSize(10.5).TextColor(p.TextMuted)
					}

					submitLabel := "Sign in"
					if registering {
						submitLabel = "Create account"
					}
					if a.busy {
						if registering {
							submitLabel = "Creating account…"
						} else {
							submitLabel = "Signing in…"
						}
					}
					primaryButton(c, p, submitLabel, arrowRightSVG, a.busy, a.submitAuth).WidthPercent(100).Height(40)
				})

				ui.Row(c).
					WidthPercent(100).
					Padding(10, 14).
					Gap(10).
					AlignItems(ui.Center).
					Background(p.CardBG).
					Border(1, p.Border).
					Radius(10).
					Children(func() {
						iconWell(c, p, shieldSVG, 28, true)
						ui.Column(c).Grow(1).Gap(1).Children(func() {
							tText(c, "P2P first · TURN fallback · End-to-end encrypted").FontSize(12).FontWeight(600).TextColor(p.Text)
							tText(c, note).FontSize(11).TextColor(p.TextMuted)
						})
					})
			})
		})
	})
}

func (a *app) submitAuth() {
	if a.authMode == authModeRegister {
		a.signUp()
		return
	}
	a.signIn()
}
