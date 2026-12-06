package main

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/privacycurtain"
)

const (
	hostSessionDockWidth          = 34
	hostSessionDockHeight         = 68
	hostSessionPanelWidth         = 348
	hostSessionPanelCompactHeight = 156
	hostSessionPanelShieldHeight  = 436
	hostSessionEdgeMargin         = 6
	hostSessionPanelMargin        = 10
	hostSessionDefaultYFraction   = 0.42
	hostOverlaySurfaceHex         = "#1B1821"
)

// hostOverlayAnchor tracks which horizontal screen edge the host side dock
// clings to and its relative vertical position within the screen work area.
type hostOverlayAnchor struct {
	OnRight   bool
	YFraction float64
}

func defaultHostOverlayAnchor() hostOverlayAnchor {
	return hostOverlayAnchor{
		OnRight:   true,
		YFraction: hostSessionDefaultYFraction,
	}
}

func hostOverlayWindowCornerRadiusForOS(goos string) int {
	switch goos {
	case "darwin":
		return 14
	case "windows":
		// Match Windows 11 DWM DWMWCP_ROUND (8 DIPs) so inner borders align
		// flush with the native frame instead of exposing pale corner wedges.
		return 8
	default:
		return 0
	}
}

func hostOverlayWindowCornerRadius() int {
	return hostOverlayWindowCornerRadiusForOS(runtime.GOOS)
}

func hostOverlayContentRadius(win *mygo.Window) float32 {
	if win != nil {
		return float32(win.CornerRadius())
	}
	return float32(hostOverlayWindowCornerRadius())
}

func hostOverlaySize(expanded, shieldExpanded bool) (w, h int) {
	if !expanded {
		return hostSessionDockWidth, hostSessionDockHeight
	}
	if shieldExpanded {
		return hostSessionPanelWidth, hostSessionPanelShieldHeight
	}
	return hostSessionPanelWidth, hostSessionPanelCompactHeight
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// hostOverlayBounds computes the viewport-aware native overlay window bounds
// anchored to the active screen edge without clipping outside workArea.
func hostOverlayBounds(workArea mygo.Rectangle, anchor hostOverlayAnchor, expanded, shieldExpanded bool) mygo.Rectangle {
	w, h := hostOverlaySize(expanded, shieldExpanded)
	if workArea.Width <= 0 || workArea.Height <= 0 {
		return mygo.Rectangle{Width: w, Height: h}
	}

	yFrac := clamp01(anchor.YFraction)
	margin := hostSessionEdgeMargin
	if expanded {
		margin = hostSessionPanelMargin
	}

	dockAvailH := max(0, workArea.Height-2*hostSessionEdgeMargin-hostSessionDockHeight)
	dockCenterY := workArea.Y + hostSessionEdgeMargin + int(math.Round(yFrac*float64(dockAvailH))) + hostSessionDockHeight/2

	x := workArea.X + margin
	if anchor.OnRight {
		x = workArea.X + workArea.Width - w - margin
	}
	x = clampInt(x, workArea.X, workArea.X+max(0, workArea.Width-w))

	y := dockCenterY - h/2
	if workArea.Height >= h+2*margin {
		y = clampInt(y, workArea.Y+margin, workArea.Y+workArea.Height-h-margin)
	} else {
		y = clampInt(y, workArea.Y, workArea.Y+max(0, workArea.Height-h))
	}

	return mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
}

// hostOverlayAnchorFromBounds derives the side edge and vertical fraction from
// a user-dragged overlay window rectangle.
func hostOverlayAnchorFromBounds(workArea, bounds mygo.Rectangle) hostOverlayAnchor {
	if workArea.Width <= 0 || workArea.Height <= 0 {
		return defaultHostOverlayAnchor()
	}
	onRight := bounds.X+bounds.Width/2 >= workArea.X+workArea.Width/2
	dockAvailH := workArea.Height - 2*hostSessionEdgeMargin - hostSessionDockHeight
	yFrac := hostSessionDefaultYFraction
	if dockAvailH > 0 {
		centerY := bounds.Y + bounds.Height/2
		minCenterY := workArea.Y + hostSessionEdgeMargin + hostSessionDockHeight/2
		yFrac = clamp01(float64(centerY-minCenterY) / float64(dockAvailH))
	}
	return hostOverlayAnchor{OnRight: onRight, YFraction: yFrac}
}

func (a *app) currentHostOverlayAnchor() hostOverlayAnchor {
	if a.hostDockAnchorSet {
		return a.hostDockAnchor
	}
	return defaultHostOverlayAnchor()
}

func (a *app) hostOverlayWorkArea() mygo.Rectangle {
	if a.hostSessionWin != nil {
		if d := mygo.Screen.DisplayMatching(a.hostSessionWin.Bounds()); d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			return d.WorkArea
		}
	}
	return mygo.Screen.PrimaryDisplay().WorkArea
}

func (a *app) applyHostOverlayBounds() {
	if a.hostSessionWin == nil {
		return
	}
	r := hostOverlayBounds(a.hostOverlayWorkArea(), a.currentHostOverlayAnchor(), a.hostOverlayExpanded, a.hostShieldExpanded)
	a.hostOverlayResizing = true
	if r.Width > 0 && r.Height > 0 {
		a.hostSessionWin.SetBounds(r)
	}
	a.hostSessionWin.Update(func() {})
	a.hostOverlayResizing = false
}

func (a *app) expandHostSessionOverlay() {
	a.hostOverlayExpanded = true
	a.applyHostOverlayBounds()
	if a.hostSessionWin != nil {
		a.hostSessionWin.Focus()
	}
}

func (a *app) collapseHostSessionOverlay() {
	a.hostOverlayExpanded = false
	a.hostShieldExpanded = false
	a.applyHostOverlayBounds()
}

func (a *app) toggleHostShieldExpanded() {
	if a.hostSession.IsAgentCLI() || a.hostSession.IsShell() || a.hostSession.IsFiles() {
		a.hostShieldExpanded = false
		return
	}
	a.hostShieldExpanded = !a.hostShieldExpanded
	a.applyHostOverlayBounds()
}

func (a *app) handleHostOverlayMoved() {
	if a.hostOverlayResizing || a.hostSessionWin == nil {
		return
	}
	bounds := a.hostSessionWin.Bounds()
	workArea := mygo.Screen.DisplayMatching(bounds).WorkArea
	if workArea.Width <= 0 || workArea.Height <= 0 {
		workArea = mygo.Screen.PrimaryDisplay().WorkArea
	}
	a.hostDockAnchor = hostOverlayAnchorFromBounds(workArea, bounds)
	a.hostDockAnchorSet = true
}

func (a *app) handleHostOverlayBlur() {
	if a.hostOverlayResizing || a.hostFilePickerOpen || !a.hostOverlayExpanded {
		return
	}
	a.collapseHostSessionOverlay()
}

func (a *app) ensureHostSessionOverlayWindow() {
	if a.hostSessionWin != nil {
		return
	}
	initial := hostOverlayBounds(mygo.Screen.PrimaryDisplay().WorkArea, a.currentHostOverlayAnchor(), a.hostOverlayExpanded, a.hostShieldExpanded)
	opts := mygo.WindowOptions{
		Title:             "DeskPeer remote session",
		Width:             initial.Width,
		Height:            initial.Height,
		X:                 initial.X,
		Y:                 initial.Y,
		MinWidth:          hostSessionDockWidth,
		MaxWidth:          hostSessionPanelWidth,
		MinHeight:         hostSessionDockHeight,
		MaxHeight:         hostSessionPanelShieldHeight,
		Hidden:            true,
		Frameless:         true,
		Panel:             true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableClose:      true,
		DisableFullScreen: true,
		CornerRadius:      hostOverlayWindowCornerRadius(),
		BackgroundColor:   hostOverlaySurfaceHex,
		Content:           ui.View(a.hostSessionOverlayView),
	}
	win := mygo.NewWindow(opts)
	win.OnMove(func() {
		a.handleHostOverlayMoved()
	})
	win.OnBlur(func() {
		a.handleHostOverlayBlur()
	})
	a.hostSessionWin = win
}

func hostOverlayPalette(c *ui.Context) palette {
	hc := c != nil && c.Preferences().HighContrast
	p := darkPalette(hc, false)
	surface := ui.Hex(hostOverlaySurfaceHex)
	p.WindowBG = surface
	p.CardBG = surface
	p.Surface = ui.Hex("#25202D")
	p.SurfaceSubtle = ui.Hex("#211D28")
	p.SurfaceHover = ui.Hex("#2E2838")
	p.SurfacePressed = ui.Hex("#383145")
	p.FlatButtonBG = ui.Hex("#25202D")
	p.FlatButtonHoverBG = ui.Hex("#2E2838")
	p.FlatTrackBG = ui.Hex("#25202D")
	if !hc {
		p.Border = ui.RGBA(246, 239, 250, 0.09)
	}
	return p
}

func (a *app) hostOverlayStatusVisual(p palette, highContrast bool) (dot, dotHalo, iconColor, borderColor, badgeBG ui.Color) {
	if a.hostSessionDisconnecting {
		border := ui.RGBA(251, 113, 133, 0.42)
		if highContrast {
			border = p.Danger
		}
		return p.Danger, ui.RGBA(251, 113, 133, 0.24), p.Danger, border, p.DangerSoft
	}
	if a.hostSession.Paused {
		border := ui.RGBA(251, 191, 36, 0.38)
		if highContrast {
			border = p.Warning
		}
		return p.Warning, ui.RGBA(251, 191, 36, 0.24), p.Warning, border, p.WarningSoft
	}
	border := ui.RGBA(246, 239, 250, 0.14)
	if highContrast {
		border = p.ControlBorder
	}
	return p.Success, ui.RGBA(52, 211, 153, 0.22), p.Text, border, ui.RGBA(52, 211, 153, 0.14)
}

// hostSessionOverlayView renders either the compact side-edge floating dock
// (default) or the on-demand expanded session/shield control panel.
func (a *app) hostSessionOverlayView(c *ui.Context) {
	if a.hostOverlayExpanded && c.Shortcut(0, ui.KeyEscape) {
		a.collapseHostSessionOverlay()
	}
	p := hostOverlayPalette(c)
	radius := hostOverlayContentRadius(a.hostSessionWin)
	ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Background(p.CardBG).Children(func() {
		if a.hostOverlayExpanded {
			a.hostSessionExpandedView(c, p, radius)
			return
		}
		a.hostSessionDockView(c, p, radius)
	})
}

func (a *app) hostSessionDockView(c *ui.Context, p palette, radius float32) {
	hc := c.Preferences().HighContrast
	dot, dotHalo, iconColor, borderColor, _ := a.hostOverlayStatusVisual(p, hc)
	gripDotColor := ui.RGBA(246, 239, 250, 0.34)
	if hc {
		gripDotColor = p.TextMuted
	}

	ui.Column(c).
		Fill().
		Radius(radius).
		Background(p.CardBG).
		Border(1, borderColor).
		Padding(6, 3).
		Gap(3).
		AlignItems(ui.Center).
		Children(func() {
			ui.Row(c).
				Width(26).
				Height(10).
				Center().
				Gap(2.5).
				DragWindow().
				Tooltip(tr("Drag to move")).
				Children(func() {
					for range 3 {
						ui.Box(c).Width(2).Height(2).Radius(1).Background(gripDotColor)
					}
				})

			btn := ui.ButtonBase(c).
				Label(tr("Open remote session controls")).
				Tooltip(tr("Open remote session controls")).
				Width(26).
				Height(44).
				Radius(8).
				Center()
			bg := ui.Transparent
			if btn.Pressed() {
				bg = ui.RGBA(246, 239, 250, 0.16)
			} else if btn.Hovered() {
				bg = ui.RGBA(246, 239, 250, 0.10)
			}
			btn.Background(bg).Children(func() {
				ui.Column(c).Fill().Center().Gap(7).Children(func() {
					ui.Icon(c, deskpeerLogoSVG).Size(16, 16).TextColor(iconColor)
					ui.Box(c).Width(10).Height(10).Radius(5).Background(dotHalo).Center().Children(func() {
						ui.Box(c).Width(5).Height(5).Radius(2.5).Background(dot)
					})
				})
			})
			if btn.Clicked() {
				a.expandHostSessionOverlay()
			}
		})
}

func (a *app) hostSessionExpandedView(c *ui.Context, p palette, radius float32) {
	caller := a.hostSession.ControllerName
	if caller == "" {
		caller = approvalShortID(a.hostSession.ControllerID)
	}
	elapsed := hostSessionElapsed(a.hostSession)
	statusText := caller + " · " + elapsed
	if a.hostSession.RTTMs > 0 {
		statusText += fmt.Sprintf(" · %.0fms", a.hostSession.RTTMs)
	}

	hc := c.Preferences().HighContrast
	isAgent := a.hostSession.IsAgentCLI()
	isShell := a.hostSession.IsShell()
	isFiles := a.hostSession.IsFiles()
	nonDesktop := isAgent || isShell || isFiles
	dot, _, iconColor, borderColor, badgeBG := a.hostOverlayStatusVisual(p, hc)
	titleKey := "Remote session active"
	if isAgent {
		titleKey = "Remote Agent CLI active"
	} else if isShell {
		titleKey = "Remote Shell active"
	} else if isFiles {
		titleKey = "Remote File Transfer active"
	} else if a.hostSession.Paused {
		titleKey = "Remote mouse & keyboard input paused"
	}

	anchor := a.currentHostOverlayAnchor()
	collapseChevron := chevronRightSVG
	if !anchor.OnRight {
		collapseChevron = chevronLeftSVG
	}

	ui.Column(c).Fill().Radius(radius).Background(p.CardBG).Border(1, borderColor).Children(func() {
		// Header row: draggable session status + collapse & hide controls.
		ui.Row(c).WidthPercent(100).Padding(10, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(9).AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Column(c).Width(28).Height(28).Radius(9).Background(badgeBG).Center().Shrink(0).Children(func() {
					ui.Icon(c, deskpeerLogoSVG).Size(15, 15).TextColor(iconColor)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					tText(c, titleKey).FontSize(12).FontWeight(700).TextColor(p.Text).SingleLine()
					ui.Row(c).WidthPercent(100).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Width(6).Height(6).Radius(3).Background(dot).Shrink(0)
						ui.Text(c, statusText).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
					})
				})
			})

			hostOverlayIconButton(c, p, collapseChevron, "Collapse to side edge", a.collapseHostSessionOverlay)
			hostOverlayIconButton(c, p, eyeOffSVG, "Hide floating dock", func() {
				a.hideCurrentHostSessionOverlay()
				a.showToast(tr("Side dock hidden. Restore it anytime from the tray menu."), badgeNeutral)
			})
		})

		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)

		// Action toolbar rows
		ui.Column(c).WidthPercent(100).Padding(10, 12).Gap(8).Children(func() {
			if nonDesktop {
				scopeDesc := "Whitelisted AI CLIs in allowed workspaces · No screen/input/shell"
				if isShell {
					scopeDesc = "Interactive command-line shell · No screen/mouse/keyboard/files"
				} else if isFiles {
					scopeDesc = "Browse and transfer files · No screen/mouse/keyboard/shell"
				}
				tText(c, scopeDesc).FontSize(10.5).LineHeight(1.35).TextColor(p.TextMuted)
				ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
					sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).
						Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).Height(32)
				})
				return
			}
			pauseLabel := "Pause Remote Input"
			if a.hostSession.Paused {
				pauseLabel = "Resume Remote Input"
			}
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				sessionToolButton(c, p, pauseLabel, a.hostSession.Paused, false, a.hostSessionDisconnecting, func() {
					a.toggleHostInputPause(!a.hostSession.Paused)
				}).Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).Height(32)
				sessionToolButton(c, p, "Send file…", false, false, a.hostSessionDisconnecting, a.chooseHostFileToSend).
					Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).Height(32)
			})

			shieldBtnLabel := "Expand Shield"
			if a.hostShieldExpanded {
				shieldBtnLabel = "Collapse Shield"
			}
			ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
				sessionToolButton(c, p, shieldBtnLabel, a.hostShieldExpanded, false, false, a.toggleHostShieldExpanded).
					Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).Height(32)
				sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).
					Grow(1).Basis(0).MinWidth(0).Justify(ui.Center).Height(32)
			})
		})

		// On-demand Shield Panel (Privacy Curtain, Local Input Priority, Permissions, Audit Feed)
		if !nonDesktop && a.hostShieldExpanded {
			ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
			ui.Column(c).Grow(1).WidthPercent(100).Padding(10, 12).Gap(8).Children(func() {
				if privacycurtain.Supported() {
					curtainOn := a.hostSession.PrivacyCurtain
					compactToggleRow(c, p, "Privacy Curtain", "Cover local displays in black while controlled (Ctrl+Alt+P to exit).", &curtainOn, func(v bool) {
						a.toggleHostPrivacyCurtain(v)
					})
				}
				prioOn := a.hostSession.LocalInputPriority
				compactToggleRow(c, p, "Local Input Priority", "Yield remote pointer whenever local mouse/keys move.", &prioOn, func(v bool) {
					a.toggleHostLocalPriority(v)
				})
				tText(c, "Allowed permissions").FontSize(10.5).FontWeight(700).TextColor(p.TextMuted)
				perms := a.hostSession.Permissions
				ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
					filterChip(c, p, "Mouse control", perms.Mouse, func() {
						perms.Mouse = !perms.Mouse
						a.updateHostLivePermissions(perms)
					})
					filterChip(c, p, "Keyboard input", perms.Keyboard, func() {
						perms.Keyboard = !perms.Keyboard
						a.updateHostLivePermissions(perms)
					})
				})
				ui.Row(c).WidthPercent(100).Gap(6).Children(func() {
					filterChip(c, p, "Clipboard", perms.Clipboard, func() {
						perms.Clipboard = !perms.Clipboard
						a.updateHostLivePermissions(perms)
					})
					filterChip(c, p, "File transfer", perms.Files, func() {
						perms.Files = !perms.Files
						a.updateHostLivePermissions(perms)
					})
					filterChip(c, p, "System audio", perms.AudioSystem, func() {
						perms.AudioSystem = !perms.AudioSystem
						a.updateHostLivePermissions(perms)
					})
				})
				tText(c, "Audit Feed").FontSize(10).FontWeight(700).TextColor(p.TextMuted)
				if len(a.hostSession.AuditEvents) == 0 {
					tText(c, "Session monitored · E2EE active").FontSize(10).TextColor(p.TextMuted)
				} else {
					ev := a.hostSession.AuditEvents[0]
					ui.Text(c, time.Unix(ev.Timestamp, 0).Local().Format("15:04:05")+" · "+ev.Kind+" · "+ev.Summary).FontSize(10).TextColor(p.Accent).SingleLine()
				}
			})
		}
	})
}

func hostOverlayIconButton(c *ui.Context, p palette, icon *ui.SVG, label string, onClick func()) {
	translated := tr(label)
	btn := ui.ButtonBase(c).
		Label(translated).
		Tooltip(translated).
		Width(28).
		Height(28).
		Radius(8).
		Center().
		Shrink(0)
	fg := p.TextMuted
	if btn.Pressed() {
		btn.Background(p.SurfacePressed)
		fg = p.Text
	} else if btn.Hovered() {
		btn.Background(p.FlatButtonHoverBG)
		fg = p.Text
	} else {
		btn.Background(p.FlatButtonBG)
	}
	if c.Preferences().HighContrast {
		btn.Border(1, p.ControlBorder)
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}
