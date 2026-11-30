package main

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/permission"
)

func (a *app) macPermissionsCard(c *ui.Context, p palette) {
	ready := a.macPermissionsReady()
	header := "macOS permissions"
	summary := "Check whether DeskPeer Agent can share this Mac's screen and control it remotely."
	badge := "Not checked"
	if a.macPermissionsLoaded {
		badge = "Needs attention"
		summary = "Screen Recording and Accessibility must be allowed for DeskPeer Agent. Microphone access is optional."
		if ready {
			badge = "Ready"
			summary = "DeskPeer Agent can share this Mac's screen and accept remote input."
		}
	}

	elevatedCard(c, p, 18, 20, 12, func() {
		ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Center).Children(func() {
			iconWell(c, p, shieldSVG, 34, ready)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				tText(c, header).FontSize(14).FontWeight(600).TextColor(p.Text)
				tText(c, summary).FontSize(12).LineHeight(1.45).TextColor(p.TextMuted)
			})
			ringStatusBadge(c, p, badge, ready)
		})

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		macPermissionRow(c, a, p, "Screen Recording", "Required to share this Mac's display.", a.macScreenStatus(), permission.KindScreenRecording, "Screen settings")
		macPermissionRow(c, a, p, "Accessibility", "Required for remote mouse clicks, movement, and keyboard input.", a.macInputStatus(), permission.KindAccessibility, "Accessibility settings")
		macPermissionRow(c, a, p, "Microphone", "Optional. Used only when microphone audio is enabled for a session.", a.macPermissions.Microphone, permission.KindMicrophone, "Microphone settings")

		if a.macPermissions.CaptureError != "" {
			tText(c, "DeskPeer Agent still cannot capture the screen. Check Screen Recording access.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
		}
		if a.macPermissions.InputError != "" {
			tText(c, "DeskPeer Agent still cannot control input. Check Accessibility access.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
		}
		if a.macPermissions.RepairError != "" {
			tText(c, "macOS could not repair the saved permission. Remove DeskPeer Agent from the relevant list, then request access again.").FontSize(11.5).LineHeight(1.4).TextColor(p.Danger)
		}

		if a.macPermissionsErr != "" {
			tText(c, a.macPermissionsErr).FontSize(11.5).LineHeight(1.4).TextColor(p.Danger)
		}

		ui.Row(c).WidthPercent(100).Gap(10).AlignItems(ui.Center).Children(func() {
			if a.macPermissionsBusy {
				tText(c, "Checking permission status…").FontSize(11.5).TextColor(p.TextMuted)
			} else if a.macPermissionsLoaded {
				tText(c, trf("Checked %s", a.macPermissions.CheckedAt.Local().Format("2006-01-02 15:04"))).FontSize(11.5).TextColor(p.TextMuted)
			}
			ui.Box(c).Grow(1)
			secondaryButton(c, p, "Request access", shieldSVG, a.macPermissionsBusy, func() {
				a.checkMacPermissions(true)
			}).Height(30)
			secondaryButton(c, p, "Check again", refreshSVG, a.macPermissionsBusy, func() {
				a.checkMacPermissions(false)
			}).Height(30)
		})

		tText(c, "Allow DeskPeer Agent in System Settings. DeskPeer itself does not capture the screen or inject input.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
		tText(c, "Request access repairs a stale macOS entry left by an earlier update before asking again.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
		tText(c, "After changing Screen Recording or Accessibility, quit and reopen DeskPeer so DeskPeer Agent can use the new permission.").FontSize(11.5).LineHeight(1.4).TextColor(p.TextMuted)
	})
}

func macPermissionRow(c *ui.Context, a *app, p palette, title, description string, status permission.Status, kind permission.Kind, buttonLabel string) {
	granted := status == permission.StatusGranted
	ui.Row(c).WidthPercent(100).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			tText(c, title).FontSize(12.5).FontWeight(600).TextColor(p.Text)
			tText(c, description).FontSize(11.5).LineHeight(1.35).TextColor(p.TextMuted)
		})
		ringStatusBadge(c, p, macPermissionStatusLabel(status), granted)
		secondaryButton(c, p, buttonLabel, settingsSVG, false, func() {
			_ = permission.OpenSettings(kind)
		}).Height(30)
	})
}
