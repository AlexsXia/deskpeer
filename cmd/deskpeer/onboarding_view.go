package main

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
)

func (a *app) openOnboardingGuide() {
	a.onboardingOpen = true
}

func (a *app) dismissOnboardingGuide() {
	a.onboardingOpen = false
	if !a.localPrefs.OnboardingDismissed {
		a.localPrefs.OnboardingDismissed = true
		_ = saveLocalPrefs(a.localPrefs)
	}
}

func (a *app) connectWorkbenchDevice(device client.Device) {
	if a.busy || !device.Online || !isRemoteControllableDevice(device) {
		return
	}
	a.selected = device.ID
	a.connectMode = 0
	a.unattendedConnect = false
	a.pinPopoverOpen = false
	a.unattendedPassword = ""
	a.startSession()
}

func (a *app) copyOnboardingCode(raw string, label string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if err := clipboard.New().Write(clipboard.KindText, []byte(raw)); err != nil {
		a.showToast(tr("Copy failed"), badgeDanger)
		return
	}
	a.showToast(tr(label), badgeSuccess)
}

func (a *app) localOnboardingCodes() (fixedFormatted, fixedRaw, tempFormatted, tempRaw string, tempActive bool) {
	st := a.guestShare
	fixedRaw = strings.TrimSpace(a.localFixedDeviceCode())
	if fixedRaw == "" {
		fixedRaw = strings.TrimSpace(st.DeviceCode)
	}
	fixedFormatted = formatRemoteCode(fixedRaw)
	if fixedFormatted == "" {
		fixedFormatted = "--- --- ---"
	}
	tempActive = st.Code != "" && !st.Expired(time.Now())
	if tempActive {
		tempRaw = strings.TrimSpace(st.Code)
		tempFormatted = formatRemoteCode(tempRaw)
	}
	if tempFormatted == "" {
		tempFormatted = "--- --- ---"
	}
	return
}

func onboardingStepBadge(c *ui.Context, p palette, num string, accent bool) {
	bg := p.SurfaceSubtle
	border := p.Border
	fg := p.Text
	if accent {
		bg = p.AccentSoft
		border = p.AccentSoftBorder
		fg = p.Accent
	}
	ui.Column(c).Width(24).Height(24).Radius(12).Background(bg).Border(1, border).Center().Shrink(0).Children(func() {
		ui.Text(c, num).FontSize(11).FontWeight(700).TextColor(fg)
	})
}

func (a *app) onboardingGuideModal(c *ui.Context, p palette) {
	if !a.onboardingOpen {
		return
	}
	fixedFmt, fixedRaw, _, _, _ := a.localOnboardingCodes()
	_, _, hostOK := localAgentStatus(a)

	open := true
	modal := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 14, 0.56))
		apply12TDialogMotion(c, "onboarding-guide", backdrop, panel)
		panel.
			Width(636).
			MaxWidthPercent(94).
			Padding(20, 22).
			Gap(14).
			Background(p.CardBG).
			Border(1, p.BorderStrong).
			Radius(14).
			Shadow(0, 18, 44, 0, ui.RGBA(0, 0, 0, 0.42)).
			Children(func() {
				// Header
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					deskpeerMark(c, p, 32)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						tText(c, "Welcome to DeskPeer").FontSize(16).FontWeight(700).TextColor(p.Text)
						tText(c, "Two simple ways to start remote control in 30 seconds.").FontSize(11.5).TextColor(p.TextMuted)
					})
					headerIconButton(c, p, closeSVG, "Close", a.dismissOnboardingGuide)
				})
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				// Step 1: This PC host readiness + fixed code
				a.renderOnboardingStepCard(c, p, "1", "This PC is ready to be controlled", true, func() {
					if hostOK {
						pillBadge(c, p, "Host online", badgeSuccess)
					} else {
						pillBadge(c, p, "Preparing", badgeNeutral)
					}
				}, func() {
					ui.Row(c).WidthPercent(100).Padding(8, 12).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Gap(10).Children(func() {
						tText(c, "This PC device code").FontSize(11).TextColor(p.TextMuted).Shrink(0)
						ui.Text(c, fixedFmt).FontSize(14).FontWeight(700).LetterSpacing(1.4).TextColor(p.Text).Grow(1).SingleLine()
						secondaryButton(c, p, "Copy", copySVG, fixedRaw == "", func() {
							a.copyOnboardingCode(fixedRaw, "Device code copied")
						}).Height(26).PaddingX(8)
						if runtime.GOOS == "darwin" {
							secondaryButton(c, p, "macOS permissions", shieldSVG, false, func() {
								a.dismissOnboardingGuide()
								a.showMacPermissions = true
								a.selectNav(navSettings)
							}).Height(26).PaddingX(8)
						}
					})
				})

				// Step 2: Control your own computers (same account)
				a.renderOnboardingStepCard(c, p, "2", "Control your own computers", true, func() {
					pillBadge(c, p, "Recommended", badgeAccent)
				}, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
						tText(c, "Install DeskPeer and sign in with the same account on your other computer. It appears here automatically — double-click or click Connect.").
							FontSize(11.5).LineHeight(1.45).TextColor(p.TextMuted).Grow(1).MinWidth(0)
						btnLbl := "Go to My devices"
						if a.user.ID == "" {
							btnLbl = "Sign in / Create account"
						}
						secondaryButton(c, p, btnLbl, monitorSVG, false, func() {
							a.dismissOnboardingGuide()
							a.selectNav(navWorkspace)
						}).Height(30).Shrink(0)
					})
				})

				// Step 3: Temporary remote code without login
				a.renderOnboardingStepCard(c, p, "3", "Connect to someone else without signing in", false, func() {
					pillBadge(c, p, "No login needed", badgeNeutral)
				}, func() {
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
						tText(c, "Open Remote code to enter a partner's 9-digit code, or share your temporary code for one-time remote assistance.").
							FontSize(11.5).LineHeight(1.45).TextColor(p.TextMuted).Grow(1).MinWidth(0)
						secondaryButton(c, p, "Open Remote code", linkSVG, false, func() {
							a.dismissOnboardingGuide()
							a.selectNav(navQuickConnect)
						}).Height(30).Shrink(0)
					})
				})

				// Footer
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Icon(c, icons.SVG(icons.Help)).Size(14, 14).TextColor(p.TextMuted).Shrink(0)
					tText(c, "Click the ? button in the top bar anytime to reopen this guide.").
						FontSize(11).TextColor(p.TextMuted).Grow(1).MinWidth(0)
					primaryButton(c, p, "Start using DeskPeer", arrowRightSVG, false, a.dismissOnboardingGuide).Height(34)
				})
			})
	})
	modal.Label(tr("Welcome to DeskPeer"))
	if !open || modal.Dismissed() {
		a.dismissOnboardingGuide()
	}
}

func (a *app) renderOnboardingStepCard(c *ui.Context, p palette, num, title string, accent bool, badge func(), body func()) {
	ui.Column(c).WidthPercent(100).Padding(12, 14).Gap(8).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			onboardingStepBadge(c, p, num, accent)
			tText(c, title).FontSize(12.5).FontWeight(700).TextColor(p.Text).Grow(1).MinWidth(0)
			if badge != nil {
				badge()
			}
		})
		if body != nil {
			body()
		}
	})
}

func onboardingEmptyDevicesView(c *ui.Context, a *app, p palette) {
	_, _, tempFmt, tempRaw, tempActive := a.localOnboardingCodes()

	ui.Column(c).WidthPercent(100).MaxWidth(720).Gap(14).Children(func() {
		// Top intro bar
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(12).Children(func() {
			iconWell(c, p, monitorSVG, 42, true)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, "No remote devices yet").FontSize(16).FontWeight(700).TextColor(p.Text)
				tText(c, "Pick either method below to start your first remote connection.").FontSize(12).TextColor(p.TextMuted)
			})
			secondaryButton(c, p, "Quick start guide", icons.SVG(icons.Help), false, a.openOnboardingGuide).Height(32)
		})

		// Dual-path action cards
		ui.Row(c).WidthPercent(100).Gap(14).AlignItems(ui.Stretch).Children(func() {
			// Path 1: Control your own computer
			ui.Column(c).Grow(1).MinWidth(0).Padding(16, 18).Gap(10).Radius(12).Background(p.CardBG).Border(1, p.Border).Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
					onboardingStepBadge(c, p, "1", true)
					tText(c, "Control your own computer").FontSize(13.5).FontWeight(700).TextColor(p.Text).Grow(1)
					pillBadge(c, p, "Same account", badgeAccent)
				})
				ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
					tText(c, "1. Install DeskPeer on the other computer.").FontSize(11.5).TextColor(p.TextMuted)
					ui.Row(c).WidthPercent(100).Gap(6).AlignItems(ui.Center).Children(func() {
						tText(c, "2. Sign in with:").FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
						if strings.TrimSpace(a.user.Email) != "" {
							rawPillBadge(c, p, a.user.Email, badgeNeutral)
						}
					})
					tText(c, "3. The computer appears here automatically — click or double-click to connect.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
				})
				ui.Box(c).Grow(1)
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					secondaryButton(c, p, "Refresh devices", refreshSVG, a.busy, a.refreshDevices).Height(34).Grow(1)
					if runtime.GOOS == "darwin" {
						secondaryButton(c, p, "macOS permissions", shieldSVG, false, func() {
							a.showMacPermissions = true
							a.selectNav(navSettings)
						}).Height(34)
					}
				})
			})

			// Path 2: Connect via Remote Code right now
			ui.Column(c).Grow(1).MinWidth(0).Padding(16, 18).Gap(10).Radius(12).Background(p.CardBG).Border(1, p.Border).Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
					onboardingStepBadge(c, p, "2", false)
					tText(c, "Connect via Remote code").FontSize(13.5).FontWeight(700).TextColor(p.Text).Grow(1)
					pillBadge(c, p, "Instant", badgeSuccess)
				})
				tText(c, "Connect to any computer immediately with a 9-digit code, or let someone control this PC.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)

				ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(5).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
					tText(c, "This PC temporary code").FontSize(10).FontWeight(600).TextColor(p.TextMuted)
					ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, tempFmt).FontSize(15).FontWeight(700).LetterSpacing(1.5).TextColor(p.Text).Grow(1).SingleLine()
						secondaryButton(c, p, "Copy", copySVG, !tempActive, func() {
							a.copyOnboardingCode(tempRaw, "Temporary code copied")
						}).Height(26).PaddingX(8)
					})
				})

				ui.Box(c).Grow(1)
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					secondaryButton(c, p, "Add external device", icons.SVG(icons.Plus), false, a.openAddExternalModal).Height(34)
					primaryButton(c, p, "Enter remote code to connect", arrowRightSVG, false, func() {
						a.selectNav(navQuickConnect)
					}).Grow(1).Height(34)
				})
			})
		})
	})
}
