package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

func (a *app) watchHostApproval() {
	lastOpen := false
	lastSession := ""
	lastRemaining := -1
	for {
		state, err := hostsession.LoadApproval(hostsession.ApprovalStatePath())
		open := err == nil && state.Live(time.Now())
		remaining := 0
		if open {
			remaining = int(state.Remaining(time.Now()) / time.Second)
			if remaining < 0 {
				remaining = 0
			}
		}
		if open != lastOpen || state.SessionID != lastSession || remaining != lastRemaining {
			lastOpen = open
			lastSession = state.SessionID
			lastRemaining = remaining
			a.update(func() {
				a.applyHostApproval(state, open, remaining)
			})
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (a *app) applyHostApproval(state hostsession.ApprovalState, open bool, remaining int) {
	if !open {
		if a.hostApprovalOpen {
			a.hostApprovalOpen = false
			a.hostApproval = hostsession.ApprovalState{}
			a.hostApprovalRemaining = 0
			a.hostApprovalSubmitting = false
			a.hostApprovalError = ""
			a.hostApprovalPermissions = protocol.Permissions{}
		}
		return
	}
	newRequest := !a.hostApprovalOpen || a.hostApproval.SessionID != state.SessionID
	a.hostApproval = state
	a.hostApprovalOpen = true
	a.hostApprovalRemaining = remaining
	if newRequest {
		a.hostApprovalSubmitting = false
		a.hostApprovalError = ""
		a.hostApprovalPermissions = state.Permissions.OrAllWhenEmpty()
		a.updates.open = false
		a.showMainWindow()
		if a.win != nil {
			a.win.Focus()
		}
	}
}

func (a *app) hostApprovalModal(c *ui.Context, p palette) {
	if !a.hostApprovalOpen {
		return
	}
	remaining := a.hostApprovalRemaining
	submitting := a.hostApprovalSubmitting
	border := p.Border
	if c.Preferences().HighContrast {
		border = p.ControlBorder
	}
	modal := ui.DialogBase(c, &a.hostApprovalOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(7, 17, 31, 0.48))
		panel.
			Width(790).
			MaxWidthPercent(96).
			Height(500).
			MaxHeightPercent(92).
			Background(p.CardBG).
			Border(1, border).
			Radius(24).
			Shadow(0, 18, 48, 0, ui.RGBA(7, 18, 33, 0.30)).
			Children(func() {
				ui.Row(c).WidthPercent(100).HeightPercent(100).Children(func() {
					approvalBrandPanel(c, p)
					approvalContentPanel(c, a, p, remaining, submitting)
				})
			})
	})
	modal.Label(tr("Remote control request"))
	if modal.Dismissed() {
		if a.hostApprovalSubmitting {
			a.hostApprovalOpen = true
		} else {
			a.decideHostApproval(false)
		}
	}
}

func approvalBrandPanel(c *ui.Context, p palette) {
	white := ui.Hex("#FFFFFF")
	muted := ui.Hex("#B7CCE0")
	accent := ui.Hex("#8ECBFF")
	fine := ui.Hex("#88A9C5")
	ring := ui.RGBA(126, 202, 255, 0.22)
	ui.Column(c).
		Width(260).
		HeightPercent(100).
		Padding(24).
		Radius(24, 0, 0, 24).
		LinearGradient(ui.LinearGradient{
			From:  ui.Hex("#0B223E"),
			To:    ui.Hex("#0B4770"),
			Angle: 150,
			Oklab: true,
		}).
		Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Column(c).
					Width(28).
					Height(28).
					Radius(8).
					Background(ui.RGBA(255, 255, 255, 0.10)).
					Border(1, ui.RGBA(255, 255, 255, 0.15)).
					Center().
					Shrink(0).
					Children(func() {
						ui.Icon(c, deskpeerLogoSVG).Size(16, 16).TextColor(white)
					})
				ui.Text(c, "DeskPeer").FontSize(12).FontWeight(700).TextColor(white)
			})

			ui.Box(c).Height(32).Shrink(0)

			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "TRUSTED SESSION").
					FontSize(8.5).
					FontWeight(700).
					LetterSpacing(1.5).
					TextColor(accent)
				tText(c, "Remote control request").
					FontSize(24).
					FontWeight(700).
					LineHeight(1.22).
					TextColor(white).
					Role(ui.RoleHeading).
					Level(1)
				tText(c, "Another device wants to connect securely and control this PC.").
					FontSize(11).
					LineHeight(1.52).
					TextColor(muted)
			})

			ui.Column(c).
				WidthPercent(100).
				Grow(1).
				Center().
				Children(func() {
					ui.Column(c).
						Width(132).
						Height(132).
						Radius(66).
						Border(1, ui.RGBA(126, 202, 255, 0.18)).
						Center().
						Children(func() {
							ui.Column(c).
								Width(98).
								Height(98).
								Radius(49).
								Border(1, ring).
								Center().
								Children(func() {
									ui.Column(c).
										Width(48).
										Height(48).
										Radius(16).
										Background(ui.RGBA(110, 207, 255, 0.13)).
										Border(1, ui.RGBA(140, 220, 255, 0.30)).
										Center().
										Children(func() {
											ui.Icon(c, shieldSVG).Size(24, 24).TextColor(ui.Hex("#AEE8FF"))
										})
								})
						})
				})

			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(6).Height(6).Radius(3).Background(ui.Hex("#35C48A")).Shrink(0)
				tText(c, "P2P first · E2EE").FontSize(9.5).TextColor(fine)
			})
		})
}

func approvalContentPanel(c *ui.Context, a *app, p palette, remaining int, submitting bool) {
	ui.Column(c).
		Grow(1).
		HeightPercent(100).
		Padding(23, 25, 20, 25).
		Radius(0, 24, 24, 0).
		Background(p.CardBG).
		Children(func() {
			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
				tText(c, "Security check").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
				ui.Box(c).Grow(1)
				ui.Row(c).
					Gap(4).
					AlignItems(ui.Center).
					Padding(4, 9).
					Radius(999).
					Background(p.WarningSoft).
					Border(1, p.WarningBorder).
					Shrink(0).
					Children(func() {
						ui.Text(c, trf("%d sec left", remaining)).
							FontSize(9.5).
							FontWeight(600).
							TextColor(p.Warning)
					})
			})

			ui.Box(c).Height(15).Shrink(0)

			ui.Row(c).
				WidthPercent(100).
				Padding(10, 12).
				Gap(11).
				AlignItems(ui.Center).
				Background(p.SurfaceSubtle).
				Border(1, p.Border).
				Radius(12).
				Children(func() {
					iconWell(c, p, monitorSVG, 38, true)
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, tr("Device")+" "+approvalShortID(a.hostApproval.ControllerID)).
							FontSize(12).
							FontWeight(700).
							TextColor(p.Text).
							SingleLine().
							TruncateMiddle()
						ui.Text(c, trf("Controller · Session %s", approvalShortID(a.hostApproval.SessionID))).
							FontSize(9.5).
							TextColor(p.TextMuted).
							SingleLine().
							TruncateMiddle()
					})
				})

			ui.Box(c).Height(16).Shrink(0)

			tText(c, "Allow this device to control this PC?").
				FontSize(21).
				FontWeight(700).
				LineHeight(1.22).
				TextColor(p.Text).
				Role(ui.RoleHeading).
				Level(2)

			ui.Box(c).Height(7).Shrink(0)

			tText(c, "Choose what the controller can do. Screen sharing stays on; other permissions apply only to this session.").
				FontSize(11).
				LineHeight(1.52).
				TextColor(p.TextMuted)

			ui.Box(c).Height(12).Shrink(0)

			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Children(func() {
				tText(c, "Allowed permissions").FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
				ui.Box(c).Grow(1)
				tText(c, "Screen sharing is required.").FontSize(9).TextColor(p.TextMuted)
			})

			ui.Box(c).Height(6).Shrink(0)

			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.Mouse, "Mouse control", "Allow pointer movement, clicks, and scrolling.", submitting)
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.Keyboard, "Keyboard input", "Allow typing and keyboard shortcuts.", submitting)
			})
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.Clipboard, "Text & image clipboard", "Allow copying text and images in both directions.", submitting)
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.ClipboardFiles, "File clipboard", "Allow copying files through the clipboard in both directions. File transfer must also be allowed.", submitting)
			})
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.Files, "File transfer", "Allow sending and receiving files from the session toolbar.", submitting)
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.AudioSystem, "System audio", "Allow the controller to hear system audio.", submitting)
			})
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				approvalPermissionToggle(c, p, &a.hostApprovalPermissions.AudioMic, "Microphone", "Allow the controller to hear this PC's microphone.", submitting)
				ui.Box(c).Grow(1).Shrink(1).MinWidth(0)
			})

			ui.Box(c).Grow(1)

			ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
				statusColor := p.Success
				statusText := p.TextMuted
				text := trf("Automatically declines in %d seconds", remaining)
				switch {
				case submitting:
					statusColor = p.Accent
					statusText = p.AccentOnSurface
					text = tr("Sending approval decision…")
				case a.hostApprovalError != "":
					statusColor = p.Danger
					statusText = p.Danger
					text = a.hostApprovalError
				}
				ui.Row(c).Grow(1).Shrink(1).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Box(c).Width(6).Height(6).Radius(3).Background(statusColor).Shrink(0)
					ui.Text(c, text).
						FontSize(10.5).
						LineHeight(1.35).
						TextColor(statusText).SingleLine()
				})
				ui.Row(c).Gap(8).Shrink(0).Children(func() {
					secondaryButton(c, p, "Decline", nil, submitting, func() {
						a.decideHostApproval(false)
					}).Height(38).PaddingX(18).AutoFocus()
					primaryButton(c, p, "Allow this session", nil, submitting, func() {
						a.decideHostApproval(true)
					}).Height(38).PaddingX(18)
				})
			})

			ui.Box(c).Height(10).Shrink(0)

			progress := float32(remaining) / float32(consent.PromptTimeout/time.Second) * 100
			if progress < 0 {
				progress = 0
			}
			if progress > 100 {
				progress = 100
			}
			ui.Row(c).WidthPercent(100).Height(3).Background(p.TrackBG).Radius(2).Children(func() {
				ui.Box(c).WidthPercent(progress).Height(3).Background(p.Accent).Radius(2)
			})
		})
}

func approvalPermissionToggle(c *ui.Context, p palette, value *bool, label, description string, disabled bool) {
	checked := value != nil && *value
	bg := p.SurfaceSubtle
	border := p.Border
	textColor := p.Text
	if checked {
		bg = p.AccentSoft
		border = p.AccentSoftBorder
	}
	row := ui.CheckboxBase(c, value).
		Label(tr(label)).
		Tooltip(tr(description)).
		Disabled(disabled).
		Grow(1).
		Shrink(1).
		MinWidth(0).
		Height(40).
		Padding(0, 10).
		Gap(8).
		Radius(9).
		AlignItems(ui.Center).
		Background(bg).
		Border(1, border)
	if row.Pressed() {
		row.Background(p.SurfacePressed)
	} else if row.Hovered() {
		row.Background(p.SurfaceHover)
	}
	if row.FocusWithin() {
		row.Border(1, p.AccentOnSurface)
		row.Shadow(0, 0, 0, 3, p.AccentGlow)
	}
	if disabled {
		row.Background(p.SurfaceSubtle)
		textColor = p.TextMuted
	}
	row.Children(func() {
		mark := ui.Column(c).
			Width(16).
			Height(16).
			Radius(4).
			Border(1, p.ControlBorder).
			Center().
			Shrink(0)
		if checked {
			mark.Background(p.Accent)
			mark.Border(1, p.AccentBorder)
		}
		mark.Children(func() {
			if checked {
				ui.Icon(c, checkSVG).Size(11, 11).TextColor(p.AccentText)
			}
		})
		ui.Text(c, tr(label)).
			FontSize(10.5).
			FontWeight(600).
			TextColor(textColor).
			SingleLine().
			TruncateMiddle()
	})
}

func (a *app) decideHostApproval(allow bool) {
	if a.hostApprovalSubmitting || a.hostApproval.SessionID == "" {
		return
	}
	action := hostsession.ActionReject
	if allow {
		action = hostsession.ActionAllow
	}
	if err := hostsession.RequestApprovalDecisionWithPermissions(hostsession.ApprovalCommandPath(), a.hostApproval.SessionID, action, a.hostApprovalPermissions.Normalized()); err != nil {
		a.hostApprovalError = "Could not send the approval decision."
		a.hostApprovalOpen = true
		return
	}
	a.hostApprovalSubmitting = true
	a.hostApprovalError = ""
	a.hostApprovalOpen = true
}

func approvalShortID(value string) string {
	if value == "" {
		return tr("unknown")
	}
	return shortID(value)
}
