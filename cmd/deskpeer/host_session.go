package main

import (
	"errors"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/hostsession"
)

const (
	hostSessionNotificationID = "deskpeer-host-session"
	hostSessionOverlayWidth   = 660
	hostSessionOverlayHeight  = 82
)

func (a *app) watchHostSession() {
	lastActive := false
	lastSessionID := ""
	lastTransport := ""
	for {
		state, err := hostsession.LoadState(hostsession.StatePath())
		active := err == nil && state.Live(time.Now())
		if !active {
			state = hostsession.State{}
		}
		if active != lastActive || state.SessionID != lastSessionID || state.Transport != lastTransport {
			lastActive = active
			lastSessionID = state.SessionID
			lastTransport = state.Transport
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
	}
	if active {
		if !wasActive {
			a.showHostSessionNotification()
		}
		if a.hostSessionOverlayHiddenID != state.SessionID {
			a.showHostSessionOverlay()
		}
	} else {
		a.hideHostSessionOverlay()
		a.closeHostSessionNotification()
		if wasActive && wasDisconnecting {
			a.status = tr("Remote session ended")
		}
	}
	if a.hostSessionWin != nil {
		a.hostSessionWin.Update(func() {})
	}
}

func (a *app) hostSessionBanner(c *ui.Context, p palette) {
	if !a.hostSessionActive {
		return
	}
	ui.Row(c).
		WidthPercent(100).
		Padding(7, 28).
		Gap(10).
		AlignItems(ui.Center).
		Background(p.DangerSoft).
		Border(1, p.DangerBorder).
		Children(func() {
			ui.Box(c).Width(8).Height(8).Radius(4).Background(p.Danger).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
				tText(c, "Remote session active").FontSize(12).FontWeight(600).TextColor(p.Danger)
				tText(c, "Another device is controlling this PC. You can stop it here.").FontSize(11.5).TextColor(p.Danger).SingleLine().TruncateMiddle()
			})
			if transport := hostSessionTransport(a.hostSession.Transport); transport != "" {
				pillBadge(c, p, transport, badgeNeutral)
			}
			if a.hostSessionOverlayHiddenID == a.hostSession.SessionID && a.hostSession.SessionID != "" {
				sessionToolButton(c, p, "Show bar", false, false, false, a.restoreHostSessionOverlay).Height(28)
			}
			sessionToolButton(c, p, "Send file…", false, false, a.hostSessionDisconnecting, a.chooseHostFileToSend).Height(28)
			sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).Height(28)
		})
}

func (a *app) hostSessionOverlayView(c *ui.Context) {
	p := a.resolvePalette(c, false)
	ui.Themed(c, p.uiTheme(c.Preferences())).Fill().Background(p.WindowBG).Children(func() {
		ui.Row(c).
			Fill().
			Padding(10, 12).
			Gap(10).
			AlignItems(ui.Center).
			Background(p.WindowBG).
			Children(func() {
				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
					ui.Column(c).Width(34).Height(34).Radius(17).Background(p.DangerSoft).Border(1, p.DangerBorder).Center().Shrink(0).Children(func() {
						ui.Icon(c, alertSVG).Size(16, 16).TextColor(p.Danger)
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						tText(c, "Remote session active").FontSize(12.5).FontWeight(700).TextColor(p.Text).SingleLine().TruncateMiddle()
						tText(c, "Another device is controlling this PC.").FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					})
				})
				if transport := hostSessionTransport(a.hostSession.Transport); transport != "" {
					pillBadge(c, p, transport, badgeNeutral)
				}
				sessionToolButton(c, p, "Hide", false, false, false, a.hideCurrentHostSessionOverlay).Height(30)
				sessionToolButton(c, p, "Send file…", false, false, a.hostSessionDisconnecting, a.chooseHostFileToSend).Height(30)
				sessionToolButton(c, p, a.hostSessionDisconnectLabel(), false, true, a.hostSessionDisconnecting, a.disconnectHostSession).Height(30)
			})
	})
}

func (a *app) hostSessionDisconnectLabel() string {
	if a.hostSessionDisconnecting {
		return "Disconnecting…"
	}
	return "Disconnect"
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
			Height:            hostSessionOverlayHeight,
			MinWidth:          hostSessionOverlayWidth,
			MaxWidth:          hostSessionOverlayWidth,
			MinHeight:         hostSessionOverlayHeight,
			MaxHeight:         hostSessionOverlayHeight,
			Hidden:            true,
			Frameless:         true,
			AlwaysOnTop:       true,
			SkipTaskbar:       true,
			DisableResize:     true,
			DisableMinimize:   true,
			DisableMaximize:   true,
			DisableClose:      true,
			DisableFullScreen: true,
			CornerRadius:      14,
			BackgroundColor:   "light-dark(#FFFFFF, #202020)",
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
	a.hideHostSessionOverlay()
	a.closeHostSessionNotification()
}
