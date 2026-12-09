package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/ui/desktop/icons"
)

func (a *app) postGuestAddBanner(c *ui.Context, p palette) {
	if a.postGuestPrompt == nil {
		return
	}
	prompt := a.postGuestPrompt
	ui.Row(c).WidthPercent(100).Padding(8, 14).Gap(10).AlignItems(ui.Center).Background(p.AccentSoft).Children(func() {
		ui.Icon(c, icons.SVG(icons.Plus)).Size(15, 15).TextColor(p.Accent).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			if a.user.ID != "" {
				ui.Text(c, trf("You just controlled %s via a temporary code. Add it to My devices for one-click access next time?", prompt.TargetName)).
					FontSize(12).FontWeight(650).TextColor(p.Text)
			} else {
				ui.Text(c, trf("You just controlled %s via a temporary code. Sign in to save it to My devices for next time.", prompt.TargetName)).
					FontSize(12).FontWeight(650).TextColor(p.Text)
			}
			if prompt.StatusText != "" {
				ui.Text(c, prompt.StatusText).FontSize(11).TextColor(p.TextMuted)
			}
		})
		if a.user.ID != "" {
			btnLbl := "Request to add"
			if prompt.Requesting {
				btnLbl = "Waiting for host…"
			}
			primaryButton(c, p, btnLbl, icons.SVG(icons.Plus), prompt.Requesting, func() {
				a.requestAddExternalGrant(prompt.TargetID, prompt.TargetName, prompt.GuestToken, nil)
			}).Height(28).PaddingX(10)
		} else {
			primaryButton(c, p, "Sign in", arrowRightSVG, false, func() {
				a.dismissPostGuestPrompt()
				a.selectNav(navWorkspace)
			}).Height(28).PaddingX(10)
		}
		secondaryButton(c, p, "Not now", nil, false, a.dismissPostGuestPrompt).Height(28).PaddingX(8)
	})
	ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
}

func (a *app) addExternalDeviceModal(c *ui.Context, p palette) {
	if !a.addExternalModalOpen {
		return
	}
	open := true
	modal := ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 14, 0.56))
		apply12TDialogMotion(c, "add-external-device", backdrop, panel)
		panel.
			Width(476).
			MaxWidthPercent(94).
			Padding(20, 22).
			Gap(12).
			Background(p.CardBG).
			Border(1, p.BorderStrong).
			Radius(14).
			Shadow(0, 18, 44, 0, ui.RGBA(0, 0, 0, 0.42)).
			Children(func() {
				ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
					iconWell(c, p, icons.SVG(icons.Plus), 32, true)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						tText(c, "Add external device").FontSize(15).FontWeight(700).TextColor(p.Text)
						tText(c, "Save another computer's 9-digit permanent code to your device list.").FontSize(11).TextColor(p.TextMuted)
					})
					headerIconButton(c, p, closeSVG, "Close", a.closeAddExternalModal)
				})
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

				if a.addExternalErr != "" {
					errorBanner(c, p, "Unable to add device", a.addExternalErr)
				}

				tField(c, "9-digit permanent device code", func() {
					textInputField(c, p, &a.addExternalCode, textInputOptions{
						Label:       "9-digit permanent device code",
						Placeholder: "477 650 277",
						Icon:        linkSVG,
						Height:      38,
						AutoFocus:   true,
						OnSubmit:    a.submitAddExternalDevice,
					})
				})

				tField(c, "Alias (optional)", func() {
					textInputField(c, p, &a.addExternalAlias, textInputOptions{
						Label:       "Alias (optional)",
						Placeholder: "e.g. Parents' PC or Office Desktop",
						Icon:        monitorSVG,
						Height:      38,
						OnSubmit:    a.submitAddExternalDevice,
					})
				})

				tField(c, "6-digit unattended PIN (optional)", func() {
					passwordInputField(c, p, &a.addExternalPIN, passwordInputOptions{
						Label:       "6-digit unattended PIN (optional)",
						Placeholder: "Leave blank to ask for approval on connect",
						Show:        &a.addExternalShowPIN,
						Height:      38,
						OnSubmit:    a.submitAddExternalDevice,
					})
				})
				tText(c, "The optional PIN is stored locally on this computer (0600) and never uploaded to the server.").
					FontSize(10.5).LineHeight(1.4).TextColor(p.TextMuted)

				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).WidthPercent(100).Gap(8).Justify(ui.End).Children(func() {
					secondaryButton(c, p, "Cancel", nil, a.addExternalBusy, a.closeAddExternalModal).Height(34)
					submitLbl := "Add to My devices"
					if a.addExternalBusy {
						submitLbl = "Adding…"
					}
					primaryButton(c, p, submitLbl, icons.SVG(icons.Plus), a.addExternalBusy, a.submitAddExternalDevice).Height(34)
				})
			})
	})
	modal.Label(tr("Add external device"))
	if !open || modal.Dismissed() {
		a.closeAddExternalModal()
	}
}

func (a *app) hostDeviceGrantModal(c *ui.Context, p palette) {
	submitting := a.hostApprovalSubmitting
	remSec := max(0, int(a.hostApproval.Remaining(time.Now()).Seconds()))
	callerName := strings.TrimSpace(a.hostApproval.ControllerName)
	if callerName == "" {
		callerName = tr("Remote controller")
	}
	callerEmail := strings.TrimSpace(a.hostApproval.ControllerEmail)

	ui.Overlay(c, func() {
		ui.Box(c).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Center().
			Modal().
			Background(ui.RGBA(10, 8, 14, 0.62)).
			Children(func() {
				ui.Column(c).
					Role(ui.RoleDialog).
					Label(tr("Long-term device access request")).
					Width(540).
					MaxWidthPercent(94).
					Padding(22, 24).
					Gap(14).
					Background(p.CardBG).
					Border(1, p.AccentSoftBorder).
					Radius(16).
					Shadow(0, 20, 52, 0, ui.RGBA(0, 0, 0, 0.45)).
					Children(func() {
						ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(10).Children(func() {
							iconWell(c, p, shieldSVG, 36, true)
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								tText(c, "Request to add this PC permanently").FontSize(15.5).FontWeight(700).TextColor(p.Text)
								tText(c, "Another DeskPeer user wants to save this PC to their device list.").FontSize(11.5).TextColor(p.TextMuted)
							})
							if remSec > 0 {
								pillBadge(c, p, fmt.Sprintf("%ds", remSec), badgeAccent)
							}
						})

						ui.Column(c).WidthPercent(100).Padding(12, 14).Gap(6).Radius(10).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
							ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
								tText(c, "Requester account").FontSize(11).TextColor(p.TextMuted).Width(96).Shrink(0)
								ui.Text(c, callerEmail).FontSize(12.5).FontWeight(700).TextColor(p.Text).Grow(1)
							})
							ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
								tText(c, "Controller device").FontSize(11).TextColor(p.TextMuted).Width(96).Shrink(0)
								ui.Text(c, callerName).FontSize(12).FontWeight(600).TextColor(p.Text).Grow(1)
							})
						})

						if a.hostApprovalError != "" {
							errorBanner(c, p, "Unable to respond", a.hostApprovalError)
						}

						ui.Column(c).WidthPercent(100).Gap(8).Children(func() {
							primaryButton(c, p, "Allow direct unattended access", shieldSVG, submitting, func() {
								a.submitHostGrantDecision(true, protocol.GrantModeTrusted)
							}).WidthPercent(100).Height(38)
							tText(c, "They can reconnect without prompting. You can revoke access anytime in Settings → Security.").
								FontSize(10.5).TextColor(p.TextMuted)

							secondaryButton(c, p, "Allow adding (still ask me on each connect)", icons.SVG(icons.Check), submitting, func() {
								a.submitHostGrantDecision(true, protocol.GrantModeApproval)
							}).WidthPercent(100).Height(36)

							dangerButton(c, p, "Decline", closeSVG, submitting, func() {
								a.submitHostGrantDecision(false, "")
							}).WidthPercent(100).Height(34)
						})
					})
			})
	})
}

func (a *app) incomingExternalGrantsCard(c *ui.Context, p palette) {
	if !a.incomingGrantsLoaded && !a.incomingGrantsBusy {
		a.loadIncomingGrantsAsync()
	}
	elevatedCard(c, p, 16, 18, 10, func() {
		ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, "Authorized external controllers").FontSize(13).FontWeight(700).TextColor(p.Text)
				tText(c, "Accounts you granted long-term access to this PC. Revoking takes effect immediately.").FontSize(11).TextColor(p.TextMuted)
			})
			secondaryButton(c, p, "Refresh", refreshSVG, a.incomingGrantsBusy, a.loadIncomingGrantsAsync).Height(28).PaddingX(10)
		})

		if len(a.incomingGrants) == 0 {
			ui.Row(c).WidthPercent(100).Padding(10, 12).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).Children(func() {
				tText(c, "No external accounts have been authorized on this PC.").FontSize(11).TextColor(p.TextMuted)
			})
			return
		}

		for _, g := range a.incomingGrants {
			grant := g
			modeLbl := "Ask on connect"
			modeTone := badgeNeutral
			if grant.GrantMode == protocol.GrantModeTrusted {
				modeLbl = "Direct unattended"
				modeTone = badgeAccent
			}
			ui.Row(c).WidthPercent(100).Padding(8, 12).Gap(8).Radius(8).Background(p.SurfaceSubtle).Border(1, p.Border).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, grant.ControllerEmail).FontSize(12).FontWeight(650).TextColor(p.Text).SingleLine().TruncateMiddle()
					if grant.TargetName != "" {
						ui.Text(c, grant.TargetName).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
					}
				})
				pillBadge(c, p, modeLbl, modeTone)
				dangerButton(c, p, "Revoke", nil, false, func() {
					a.revokeIncomingGrant(grant.ID, grant.ControllerUserID)
				}).Height(26).PaddingX(10)
			})
		}
	})
}
