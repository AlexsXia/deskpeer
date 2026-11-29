package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) updateBadge(c *ui.Context, p palette) ui.Element {
	label, highlighted := a.updateBadgeState()
	return updateBadgeButton(c, p, label, highlighted, a.openUpdateDrawer)
}

func (a *app) hasUpdateBadge() bool {
	if a.availableUpdateVersion != "" {
		return true
	}
	switch a.updates.phase {
	case updateDownloading, updateInstalling, updateReady:
		return true
	}
	return false
}

func (a *app) updateDrawerView(c *ui.Context, p palette) {
	if !a.updates.open || a.hostApprovalOpen {
		return
	}
	modal := ui.DialogBase(c, &a.updates.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(7, 17, 31, 0.24))
		panel.
			WidthPercent(100).
			HeightPercent(100).
			Background(ui.Transparent).
			Padding(56, 10, 10, 10).
			Children(func() {
				ui.Row(c).WidthPercent(100).HeightPercent(100).MinHeight(0).Children(func() {
					ui.Spacer(c).Grow(1)
					a.updateDrawerPanel(c, p)
				})
			})
	})
	modal.Label(tr("Updates"))
}

func (a *app) updateDrawerPanel(c *ui.Context, p palette) {
	border := p.Border
	if c.Preferences().HighContrast {
		border = p.ControlBorder
	}
	ui.Column(c).
		Width(388).
		HeightPercent(100).
		MinHeight(0).
		Padding(18).
		Gap(14).
		Background(p.CardBG).
		Border(1, border).
		Radius(18).
		Shadow(0, 18, 48, 0, ui.RGBA(7, 18, 33, 0.26)).
		Children(func() {
			a.updateDrawerHeader(c, p)
			if a.updates.release != nil {
				a.updateVersionCard(c, p)
			}
			a.updateDrawerBody(c, p)
			a.updateDrawerActions(c, p)
		})
}

func (a *app) updateDrawerHeader(c *ui.Context, p palette) {
	_, title, detail := a.updateDrawerCopy()
	ui.Row(c).WidthPercent(100).AlignItems(ui.Start).Gap(10).Shrink(0).Children(func() {
		iconWell(c, p, refreshSVG, 38, true)
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "DESKPEER UPDATE").
				FontSize(8).
				FontWeight(700).
				LetterSpacing(1.3).
				TextColor(p.AccentOnSurface)
			ui.Text(c, title).FontSize(18).FontWeight(700).TextColor(p.Text)
			ui.Text(c, detail).FontSize(10.5).LineHeight(1.45).TextColor(p.TextMuted)
		})
		close := ui.ButtonBase(c).
			Label(tr("Close")).
			Width(28).
			Height(28).
			Radius(8).
			Background(p.SurfaceSubtle).
			Center().
			Shrink(0)
		if c.Preferences().HighContrast {
			close.Border(1, p.Border)
		}
		if close.Hovered() || close.Pressed() {
			close.Background(p.SurfaceHover)
		}
		close.Children(func() {
			ui.Icon(c, closeSVG).Size(13, 13).TextColor(p.TextMuted)
		})
		if close.Clicked() {
			a.updates.open = false
		}
	})
}

func (a *app) updateDrawerCopy() (string, string, string) {
	switch a.updates.phase {
	case updateChecking:
		return "CHECKING", tr("Checking for updates…"), tr("Looking for the latest signed release.")
	case updateAvailable:
		version := a.availableUpdateVersion
		if version == "" && a.updates.release != nil {
			version = "v" + strings.TrimPrefix(a.updates.release.Version, "v")
		}
		return "UPDATE AVAILABLE", tr("A new version is available"), trf("DeskPeer %s is ready to download.", version)
	case updateDownloading:
		return "DOWNLOADING", tr("Downloading update"), tr("You can close this panel and keep using DeskPeer.")
	case updateInstalling:
		return "INSTALLING", tr("Installing update…"), tr("Keep DeskPeer open while the update is installed.")
	case updateReady:
		return "READY", tr("Update ready"), tr("Restart DeskPeer to finish installing the update.")
	case updateUpToDate:
		return "UP TO DATE", tr("You're up to date"), trf("DeskPeer %s is the latest version.", "v"+currentVersion())
	case updateError:
		detail := strings.TrimSpace(a.updates.errorText)
		if detail == "" {
			detail = tr("Please try again later.")
		}
		return "UPDATE ERROR", tr("Update failed"), detail
	case updateDisabled:
		detail := strings.TrimSpace(a.updates.errorText)
		if detail == "" {
			detail = tr("This build cannot update itself.")
		}
		return "UPDATES UNAVAILABLE", tr("Updates unavailable"), detail
	default:
		return "DESKPEER UPDATE", tr("Updates"), ""
	}
}

func (a *app) updateVersionCard(c *ui.Context, p palette) {
	version := a.availableUpdateVersion
	if version == "" && a.updates.release != nil {
		version = "v" + strings.TrimPrefix(a.updates.release.Version, "v")
	}
	ui.Row(c).
		WidthPercent(100).
		Padding(10).
		Gap(10).
		AlignItems(ui.Center).
		Shrink(0).
		Background(p.SurfaceSubtle).
		Border(1, p.Border).
		Radius(10).
		Children(func() {
			iconWell(c, p, refreshSVG, 34, false)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "DeskPeer "+version).FontSize(11).FontWeight(650).TextColor(p.Text)
				ui.Text(c, "v"+currentVersion()+" → "+version).FontSize(9).TextColor(p.TextMuted)
			})
			status, statusColor, statusBG, statusBorder := a.updateVersionStatus(p)
			if status != "" {
				ui.Text(c, status).
					FontSize(8.5).
					FontWeight(600).
					TextColor(statusColor).
					Background(statusBG).
					Border(1, statusBorder).
					Padding(3, 8).
					Radius(999)
			}
		})
}

func (a *app) updateVersionStatus(p palette) (string, ui.Color, ui.Color, ui.Color) {
	switch a.updates.phase {
	case updateAvailable:
		return tr("Signed update"), p.AccentOnSurface, p.AccentSoft, p.AccentSoftBorder
	case updateDownloading:
		return tr("Downloading…"), p.AccentOnSurface, p.AccentSoft, p.AccentSoftBorder
	case updateInstalling:
		return tr("Installing"), p.AccentOnSurface, p.AccentSoft, p.AccentSoftBorder
	case updateReady:
		return tr("Ready"), p.Success, p.SuccessSoft, p.SuccessBorder
	default:
		return "", p.TextMuted, p.SurfaceSubtle, p.Border
	}
}

func (a *app) updateAvailableCard(c *ui.Context, p palette) {
	ui.Row(c).
		WidthPercent(100).
		Padding(14).
		Gap(14).
		AlignItems(ui.Center).
		Shrink(0).
		Background(p.SurfaceSubtle).
		Border(1, p.Border).
		Radius(12).
		Children(func() {
			ui.Column(c).
				Width(54).
				Height(54).
				Radius(27).
				Background(p.Accent).
				Center().
				Shrink(0).
				Children(func() {
					ui.Text(c, "NEW").FontSize(11).FontWeight(800).TextColor(p.AccentText)
				})
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, tr("Verified before install")).FontSize(11).FontWeight(650).TextColor(p.Text)
				ui.Text(c, tr("DeskPeer verifies the update archive with its built-in Ed25519 key.")).
					FontSize(9.5).
					LineHeight(1.45).
					TextColor(p.TextMuted)
			})
		})
}

func (a *app) updateDrawerBody(c *ui.Context, p palette) {
	switch a.updates.phase {
	case updateAvailable:
		a.updateNotesSection(c, p)
		ui.Spacer(c).Grow(1)
		a.updateAvailableCard(c, p)
	case updateDownloading, updateInstalling, updateReady:
		a.updateProgressCard(c, p)
		a.updateNotesSection(c, p)
		ui.Spacer(c).Grow(1)
	default:
		a.updateStateCard(c, p)
	}
}

func (a *app) updateNotesSection(c *ui.Context, p palette) {
	ui.Column(c).Shrink(0).Gap(7).Children(func() {
		ui.Text(c, tr("Release notes")).FontSize(10).FontWeight(700).TextColor(p.Text)
		notes := ""
		if a.updates.release != nil {
			notes = a.updates.release.Notes
		}
		ui.Scroll(c).
			Height(112).
			Background(p.SurfaceSubtle).
			Border(1, p.Border).
			Radius(10).
			Padding(10).
			Children(func() {
				if strings.TrimSpace(notes) == "" {
					ui.Text(c, tr("No release notes were provided for this version.")).FontSize(10.5).TextColor(p.TextMuted)
					return
				}
				updateNotesText(c, p, notes)
			})
	})
}

func updateNotesText(c *ui.Context, p palette, notes string) {
	ui.Column(c).Gap(7).Children(func() {
		for _, raw := range strings.Split(notes, "\n") {
			line := strings.TrimSpace(strings.TrimPrefix(raw, "\r"))
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
				line = strings.TrimSpace(line[2:])
				ui.Row(c).AlignItems(ui.Start).Gap(7).Children(func() {
					ui.Column(c).Width(5).Height(5).Radius(3).Background(p.Accent).Margin(6, 0, 0, 0).Shrink(0)
					ui.Text(c, line).FontSize(10.5).LineHeight(1.5).TextColor(p.TextMuted).Selectable()
				})
				continue
			}
			ui.Text(c, line).FontSize(10.5).LineHeight(1.5).TextColor(p.TextMuted).Selectable()
		}
	})
}

func (a *app) updateProgressCard(c *ui.Context, p palette) {
	progress := a.updateProgress()
	percent := int(math.Round(progress * 100))
	label := fmt.Sprintf("%d%%", percent)
	caption := tr("Downloading…")
	title := trf("Downloading %d%%", percent)
	detail := tr("Preparing download…")
	barProgress := progress
	if a.updates.phase == updateInstalling {
		label = "…"
		caption = tr("Installing")
		title = tr("Installing update…")
		detail = tr("Keep DeskPeer open while the update is installed.")
	} else if a.updates.phase == updateReady {
		label = "100%"
		caption = tr("Ready")
		title = tr("Ready to restart")
		detail = tr("Restart DeskPeer to finish installing the update.")
	} else if a.updates.phase == updateDownloading && a.updates.total <= 0 {
		label = "…"
		caption = tr("Preparing")
		title = tr("Downloading update")
		barProgress = -1
	} else if a.updates.total > 0 {
		detail = trf("Downloading %s of %s", updateSize(a.updates.downloaded), updateSize(a.updates.total))
		if a.updates.speed > 0 {
			detail += " · " + updateRate(a.updates.speed)
			if remaining := updateRemaining(a.updates.downloaded, a.updates.total, a.updates.speed); remaining != "" {
				detail += " · " + remaining
			}
		}
	}
	ui.Column(c).
		WidthPercent(100).
		Padding(12).
		Gap(9).
		Shrink(0).
		Background(p.AccentSoft).
		Border(1, p.AccentSoftBorder).
		Radius(12).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				updateRing(c, p, progress, label, caption)
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, title).FontSize(11.5).FontWeight(650).TextColor(p.Text)
					ui.Text(c, detail).FontSize(9).LineHeight(1.45).TextColor(p.TextMuted)
				})
			})
			ui.Progress(c, barProgress).Height(4).Label(tr("Update download progress"))
			if a.updates.phase == updateInstalling {
				ui.Progress(c, -1).Height(4).Label(tr("Update installation progress"))
			}
		})
}

func updateRing(c *ui.Context, p palette, progress float64, label, caption string) {
	progress = math.Max(0, math.Min(progress, 1))
	ui.Column(c).
		Width(82).
		Height(82).
		Center().
		Shrink(0).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			radius := min(r.W, r.H)/2 - 5
			track := ui.Path{}
			track.Circle(cx, cy, radius)
			painter.StrokePath(&track, 5, p.TrackBG)
			if progress > 0 {
				fill := ui.Path{}
				fill.Circle(cx, cy, radius).Trim(0, float32(progress))
				painter.StrokePath(&fill, 5, p.Accent)
			}
		}).
		Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(15).FontWeight(700).TextColor(p.Text)
				ui.Text(c, caption).FontSize(8).TextColor(p.TextMuted)
			})
		})
}

func (a *app) updateStateCard(c *ui.Context, p palette) {
	icon := infoSVG
	if a.updates.phase == updateUpToDate {
		icon = checkSVG
	} else if a.updates.phase == updateError || a.updates.phase == updateDisabled {
		icon = alertSVG
	}
	_, title, detail := a.updateDrawerCopy()
	ui.Column(c).
		Grow(1).
		WidthPercent(100).
		Padding(18).
		MinHeight(0).
		Gap(12).
		Background(p.SurfaceSubtle).
		Border(1, p.Border).
		Radius(12).
		Children(func() {
			iconWell(c, p, icon, 42, a.updates.phase == updateUpToDate)
			ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(p.Text)
			ui.Text(c, detail).FontSize(10.5).LineHeight(1.55).TextColor(p.TextMuted).Selectable()
			if a.updates.phase == updateChecking {
				ui.Progress(c, -1).Height(4).Label(tr("Update check progress"))
			}
		})
}

func (a *app) updateDrawerActions(c *ui.Context, p palette) {
	ui.Row(c).WidthPercent(100).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
		ui.Spacer(c)
		switch a.updates.phase {
		case updateAvailable:
			updateSecondaryButton(c, p, tr("Later"), func() { a.updates.open = false })
			updatePrimaryButton(c, p, tr("Download update"), a.downloadUpdate)
		case updateDownloading:
			updateSecondaryButton(c, p, tr("Cancel download"), a.cancelUpdateDownload)
			updatePrimaryButton(c, p, tr("Run in background"), func() { a.updates.open = false })
		case updateReady:
			updateSecondaryButton(c, p, tr("Later"), func() { a.updates.open = false })
			updatePrimaryButton(c, p, tr("Restart now"), a.restartForUpdate)
		case updateError:
			updateSecondaryButton(c, p, tr("Close"), func() { a.updates.open = false })
			updatePrimaryButton(c, p, tr("Retry"), a.retryUpdate)
		case updateChecking, updateUpToDate, updateDisabled:
			updatePrimaryButton(c, p, tr("Close"), func() { a.updates.open = false })
		case updateInstalling:
			ui.Progress(c, -1).Width(110).Height(4).Label(tr("Update installation progress"))
		}
	})
}

func updateSecondaryButton(c *ui.Context, p palette, label string, onClick func()) {
	btn := ui.Button(c, label).Height(32)
	if btn.Clicked() {
		onClick()
	}
}

func updatePrimaryButton(c *ui.Context, p palette, label string, onClick func()) {
	btn := ui.PrimaryButton(c, label).Height(32)
	if btn.Clicked() {
		onClick()
	}
}

func updateSize(bytes int64) string {
	if bytes <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

func updateRate(bytesPerSecond float64) string {
	if bytesPerSecond <= 0 {
		return tr("Calculating…")
	}
	return fmt.Sprintf("%.1f MB/s", bytesPerSecond/(1024*1024))
}

func updateRemaining(downloaded, total int64, speed float64) string {
	if speed <= 0 || total <= downloaded {
		return ""
	}
	seconds := float64(total-downloaded) / speed
	if seconds < 1 {
		return tr("Almost done")
	}
	if seconds < 60 {
		return trf("%d sec remaining", int(math.Ceil(seconds)))
	}
	return trf("%d min remaining", int(math.Ceil(seconds/60)))
}
