package main

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/protocol"
)

const (
	hostSessionNotificationID = "deskpeer-host-session"
	hostSessionOverlayWidth   = 740
	hostSessionPillHeight     = 76
	hostSessionExpandedHeight = 320
)

func (a *app) watchHostSession() {
	lastActive := false
	var lastState hostsession.State
	for {
		state, err := hostsession.LoadState(hostsession.StatePath())
		active := err == nil && state.Live(time.Now())
		if !active {
			state = hostsession.State{}
		}
		if active != lastActive || !reflect.DeepEqual(state, lastState) {
			lastActive = active
			lastState = state
			a.update(func() {
				a.applyHostSessionState(state, active)
			})
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (a *app) applyHostSessionState(state hostsession.State, active bool) {
	wasActive := a.hostSessionActive
	wasDisconnecting := a.hostSessionDisconnecting
	a.hostSessionActive = active
	a.hostSession = state
	if !active {
		a.hostSessionDisconnecting = false
		a.hostSessionOverlayHiddenID = ""
		a.hostShieldExpanded = false
		a.syncPrivacyCurtainWindow(false)
	} else {
		if !wasActive {
			a.showHostSessionNotification()
		}
		if a.hostSessionOverlayHiddenID != state.SessionID {
			a.showHostSessionOverlay()
		}
		a.syncPrivacyCurtainWindow(state.PrivacyCurtain)
	}
	if !active && wasActive && wasDisconnecting {
		a.status = tr("Remote session ended")
	}
	if a.hostSessionWin != nil {
		a.hostSessionWin.Update(func() {})
	}
}

func (a *app) syncPrivacyCurtainWindow(enabled bool) {
	if !enabled {
		if a.privacyCurtainWin != nil {
			a.privacyCurtainWin.Hide()
		}
		return
	}
	if a.privacyCurtainWin == nil {
		opts := mygo.WindowOptions{
			Title:             "DeskPeer Privacy Curtain",
			Frameless:         true,
			AlwaysOnTop:       true,
			SkipTaskbar:       true,
			DisableMinimize:   true,
			DisableFullScreen: true,
			BackgroundColor:   "#0B090D",
			Content:           ui.View(a.privacyCurtainView),
		}
		if display := mygo.Screen.PrimaryDisplay(); display.Bounds.Width > 0 {
			opts.X = display.Bounds.X
			opts.Y = display.Bounds.Y
			opts.Width = display.Bounds.Width
			opts.Height = display.Bounds.Height
		} else {
			opts.Width = 1440
			opts.Height = 900
		}
		a.privacyCurtainWin = mygo.NewWindow(opts)
	}
	a.privacyCurtainWin.ShowInactive()
}

func (a *app) privacyCurtainView(c *ui.Context) {
	p := a.resolvePalette(c, false)
	ui.Column(c).Fill().Background(ui.Hex("#0B090D")).Center().Gap(14).Children(func() {
		deskpeerMark(c, p, 48)
		tText(c, "Privacy Curtain").FontSize(22).FontWeight(700).TextColor(ui.Hex("#F6EFFA"))
		tText(c, "Remote controller is viewing this desktop. Local display is shielded.").FontSize(12.5).TextColor(ui.Hex("#9E93A8"))
		ui.Box(c).Height(8)
		secondaryButton(c, p, "Disable Privacy Curtain", eyeOffSVG, false, func() {
			a.toggleHostPrivacyCurtain(false)
		})
	})
}

func (a *app) hostSessionBanner(c *ui.Context, p palette) {
	if !a.hostSessionActive {
		return
	}
	caller := a.hostSession.ControllerName
	if caller == "" {
		caller = approvalShortID(a.hostSession.ControllerID)
	}
	elapsed := hostSessionElapsed(a.hostSession)
	ui.Row(c).
		WidthPercent(100).
		Padding(7, 18).
		Gap(10).
		AlignItems(ui.Center).
		Background(p.DangerSoft).
		Border(1, p.DangerBorder).
		Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(4).Background(p.Danger).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, tr("Remote session active")+" · "+caller+" · "+elapsed).FontSize(12).FontWeight(650).TextColor(p.Danger).SingleLine().TruncateMiddle()
				sub := tr("Another device is controlling this PC. You can stop it here.")
				if a.hostSession.Paused {
					sub = tr("Remote mouse & keyboard input paused")
				}
				ui.Text(c, sub).FontSize(11).TextColor(p.Danger).SingleLine().TruncateMiddle()
			})
			if transport := hostSessionTransport(a.hostSession.Transport); transport != "" {
				pillBadge(c, p, transport, badgeNeutral)
			}
			pauseLabel := "Pause Remote Input"
			if a.hostSession.Paused {
				pauseLabel = "Resume Remote Input"
			}
			sessionToolButton(c, p, pauseLabel, a.hostSession.Paused, false, a.hostSessionDisconnecting, func() {
				a.toggleHostInputPause(!a.hostSession.Paused)
			}).Height(28)
			sessionToolButton(c, p, "Send file…", false, false, a.hostSessionDisconnecting, a.chooseHostFileToSend).Height(28)
			sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).Height(28)
		})
}

// hostSessionOverlayView implements D06: 12T Obsidian Floating Pill & Expanded Shield Console.
func (a *app) hostSessionOverlayView(c *ui.Context) {
	p := a.resolvePalette(c, false)
	caller := a.hostSession.ControllerName
	if caller == "" {
		caller = approvalShortID(a.hostSession.ControllerID)
	}
	elapsed := hostSessionElapsed(a.hostSession)
	statusText := caller + " · " + elapsed
	if a.hostSession.RTTMs > 0 {
		statusText += fmt.Sprintf(" · %.0fms", a.hostSession.RTTMs)
	}

	ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Background(p.WindowBG).Children(func() {
		ui.Column(c).Fill().Background(p.CardBG).Border(1, p.AccentSoftBorder).Children(func() {
			// Top Floating Pill Row
			ui.Row(c).WidthPercent(100).Height(hostSessionPillHeight).Padding(10, 14).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(9).AlignItems(ui.Center).DragWindow().Children(func() {
					ui.Column(c).Width(34).Height(34).Radius(17).Background(p.AccentSoft).Border(1, p.AccentBorder).Center().Shrink(0).Children(func() {
						ui.Icon(c, shieldSVG).Size(17, 17).TextColor(p.Accent)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						tText(c, "Remote session active").FontSize(12.5).FontWeight(700).TextColor(p.Text).SingleLine()
						ui.Text(c, statusText).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					})
				})

				pauseLabel := "Pause Remote Input"
				if a.hostSession.Paused {
					pauseLabel = "Resume Remote Input"
				}
				sessionToolButton(c, p, pauseLabel, a.hostSession.Paused, false, a.hostSessionDisconnecting, func() {
					a.toggleHostInputPause(!a.hostSession.Paused)
				}).Height(30)
				sessionToolButton(c, p, "Send file…", false, false, a.hostSessionDisconnecting, a.chooseHostFileToSend).Height(30)

				shieldBtnLabel := "Expand Shield"
				if a.hostShieldExpanded {
					shieldBtnLabel = "Collapse Shield"
				}
				sessionToolButton(c, p, shieldBtnLabel, a.hostShieldExpanded, false, false, func() {
					a.hostShieldExpanded = !a.hostShieldExpanded
					a.resizeHostSessionOverlay()
				}).Height(30)

				sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).Height(30)
			})

			// Expanded Shield Panel (Privacy Curtain, Local Input Priority, Live Channels, Audit Feed)
			if a.hostShieldExpanded {
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).Grow(1).WidthPercent(100).Padding(12, 14).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(8).Children(func() {
						curtainOn := a.hostSession.PrivacyCurtain
						compactToggleRow(c, p, "Privacy Curtain", "Conceal local display while controller is active.", &curtainOn, func(v bool) {
							a.toggleHostPrivacyCurtain(v)
						})
						prioOn := a.hostSession.LocalInputPriority
						compactToggleRow(c, p, "Local Input Priority", "Yield remote pointer whenever local mouse/keys move.", &prioOn, func(v bool) {
							a.toggleHostLocalPriority(v)
						})
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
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
						ui.Box(c).Height(2)
						tText(c, "Audit Feed").FontSize(10).FontWeight(700).TextColor(p.TextMuted)
						if len(a.hostSession.AuditEvents) == 0 {
							tText(c, "Session monitored · E2EE active").FontSize(10).TextColor(p.TextMuted)
						} else {
							ev := a.hostSession.AuditEvents[len(a.hostSession.AuditEvents)-1]
							ui.Text(c, time.Unix(ev.Timestamp, 0).Local().Format("15:04:05")+" · "+ev.Kind+" · "+ev.Summary).FontSize(10).TextColor(p.Accent).SingleLine()
						}
					})
				})
			}
		})
	})
}

func (a *app) resizeHostSessionOverlay() {
	if a.hostSessionWin == nil {
		return
	}
	h := hostSessionPillHeight
	if a.hostShieldExpanded {
		h = hostSessionExpandedHeight
	}
	a.hostSessionWin.SetSize(hostSessionOverlayWidth, h)
	a.hostSessionWin.Update(func() {})
}

func hostSessionElapsed(state hostsession.State) string {
	if state.StartedAt <= 0 {
		return "00:00"
	}
	d := time.Since(time.Unix(state.StartedAt, 0))
	if d < 0 {
		d = 0
	}
	secs := int(d.Seconds())
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func (a *app) toggleHostInputPause(pause bool) {
	if !a.hostSessionActive || a.hostSession.SessionID == "" {
		return
	}
	if err := hostsession.EnqueuePauseInput(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, pause); err != nil {
		a.showToast(readableError(err), badgeDanger)
	}
}

func (a *app) toggleHostPrivacyCurtain(enable bool) {
	if !a.hostSessionActive || a.hostSession.SessionID == "" {
		a.syncPrivacyCurtainWindow(false)
		return
	}
	if err := hostsession.EnqueueSetPrivacyCurtain(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, enable); err != nil {
		a.showToast(readableError(err), badgeDanger)
		return
	}
	a.syncPrivacyCurtainWindow(enable)
}

func (a *app) toggleHostLocalPriority(enable bool) {
	if !a.hostSessionActive || a.hostSession.SessionID == "" {
		return
	}
	if err := hostsession.EnqueueSetLocalPriority(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, enable); err != nil {
		a.showToast(readableError(err), badgeDanger)
	}
}

func (a *app) updateHostLivePermissions(perms protocol.Permissions) {
	if !a.hostSessionActive || a.hostSession.SessionID == "" {
		return
	}
	if err := hostsession.EnqueueUpdatePermissions(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, perms); err != nil {
		a.showToast(readableError(err), badgeDanger)
	}
}

func (a *app) hostSessionDisconnectLabel() string {
	if a.hostSessionDisconnecting {
		return "Disconnecting…"
	}
	return "Kill Switch"
}

func hostSessionTransport(transport string) string {
	switch transport {
	case "p2p":
		return "Direct P2P"
	case "relay":
		return "TURN relay"
	default:
		return ""
	}
}

func (a *app) chooseHostFileToSend() {
	sessionID := a.hostSession.SessionID
	if !a.hostSessionActive || a.hostSessionDisconnecting || sessionID == "" {
		return
	}
	parent := a.hostSessionWin
	if parent == nil {
		parent = a.win
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: tr("Send a file to the controller")})
		if err != nil {
			a.update(func() {
				a.err = tr("File picker: ") + err.Error()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		if err := hostsession.EnqueueSendFile(hostsession.CommandQueueDir(hostsession.CommandPath()), sessionID, paths[0]); err != nil {
			a.update(func() {
				a.err = tr("Could not send the file.")
			})
			return
		}
		a.update(func() {
			a.status = tr("File request sent.")
			a.err = ""
		})
	}()
}

func (a *app) disconnectHostSession() {
	if !a.hostSessionActive || a.hostSessionDisconnecting || a.hostSession.SessionID == "" {
		return
	}
	sessionID := a.hostSession.SessionID
	if err := hostsession.EnqueueDisconnect(hostsession.CommandQueueDir(hostsession.CommandPath()), sessionID); err != nil {
		log.Printf("request local session disconnect: %v", err)
		a.err = tr("Could not disconnect the remote controller.")
		a.update(func() {})
		return
	}
	a.hostSessionDisconnecting = true
	a.err = ""
	a.status = tr("Disconnecting remote session…")
	a.refreshHostSessionSurfaces()
	time.AfterFunc(5*time.Second, func() {
		a.update(func() {
			if a.hostSessionActive && a.hostSessionDisconnecting && a.hostSession.SessionID == sessionID {
				a.hostSessionDisconnecting = false
				a.refreshHostSessionSurfaces()
			}
		})
	})
}

func (a *app) refreshHostSessionSurfaces() {
	if a.hostSessionWin != nil {
		a.hostSessionWin.Update(func() {})
	}
	a.update(func() {})
}

func (a *app) showHostSessionNotification() {
	if !mygo.NotificationsSupported() {
		return
	}
	a.closeHostSessionNotification()
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:    hostSessionNotificationID,
		Title: tr("Remote session active"),
		Body:  tr("Another device is controlling this PC. Open DeskPeer to stop it."),
		Group: "deskpeer-host-session",
	})
	note.OnClick(func() {
		a.showMainWindow()
		if a.win != nil {
			a.win.Focus()
		}
	})
	a.hostSessionNote = note
	go func() {
		if err := note.Show(); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			log.Printf("show host session notification: %v", err)
		}
	}()
}

func (a *app) closeHostSessionNotification() {
	if a.hostSessionNote == nil {
		return
	}
	a.hostSessionNote.Close()
	a.hostSessionNote = nil
}

func (a *app) showHostSessionOverlay() {
	if a.hostSessionWin == nil {
		opts := mygo.WindowOptions{
			Title:             "DeskPeer remote session",
			Width:             hostSessionOverlayWidth,
			Height:            hostSessionPillHeight,
			MinWidth:          hostSessionOverlayWidth,
			MaxWidth:          hostSessionOverlayWidth,
			MinHeight:         hostSessionPillHeight,
			MaxHeight:         hostSessionExpandedHeight,
			Hidden:            true,
			Frameless:         true,
			AlwaysOnTop:       true,
			SkipTaskbar:       true,
			DisableResize:     true,
			DisableMinimize:   true,
			DisableMaximize:   true,
			DisableClose:      true,
			DisableFullScreen: true,
			CornerRadius:      16,
			BackgroundColor:   "light-dark(#F6F2F9, #1D1821)",
			Content:           ui.View(a.hostSessionOverlayView),
		}
		if display := mygo.Screen.PrimaryDisplay(); display.WorkArea.Width > 0 {
			opts.X = display.WorkArea.X + (display.WorkArea.Width-hostSessionOverlayWidth)/2
			opts.Y = display.WorkArea.Y + 18
		}
		a.hostSessionWin = mygo.NewWindow(opts)
	}
	a.hostSessionWin.Update(func() {})
	a.hostSessionWin.ShowInactive()
}

func (a *app) hideCurrentHostSessionOverlay() {
	if a.hostSession.SessionID != "" {
		a.hostSessionOverlayHiddenID = a.hostSession.SessionID
	}
	a.hideHostSessionOverlay()
	a.refreshHostSessionSurfaces()
}

func (a *app) restoreHostSessionOverlay() {
	a.hostSessionOverlayHiddenID = ""
	if a.hostSessionActive {
		a.showHostSessionOverlay()
	}
	a.refreshHostSessionSurfaces()
}

func (a *app) hideHostSessionOverlay() {
	if a.hostSessionWin != nil {
		a.hostSessionWin.Hide()
	}
}

func (a *app) clearHostSessionUI() {
	a.hostSessionActive = false
	a.hostSession = hostsession.State{}
	a.hostSessionDisconnecting = false
	a.hostSessionOverlayHiddenID = ""
	a.hostShieldExpanded = false
	a.syncPrivacyCurtainWindow(false)
	a.hideHostSessionOverlay()
	a.closeHostSessionNotification()
}
