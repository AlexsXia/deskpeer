package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"reflect"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/privacycurtain"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/winlock"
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
	lastTick := time.Now().Unix()
	for !a.quitting.Load() {
		state, err := hostsession.LoadState(hostsession.StatePath())
		active := err == nil && state.Live(time.Now())
		if !active {
			state = hostsession.State{}
		}
		secTick := time.Now().Unix()
		if active != lastActive || !reflect.DeepEqual(state, lastState) || (active && secTick != lastTick) {
			lastActive = active
			lastState = state
			lastTick = secTick
			a.update(func() {
				a.applyHostSessionState(state, active)
			})
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (a *app) applyHostSessionState(state hostsession.State, active bool) {
	if a.quitting.Load() {
		return
	}
	wasActive := a.hostSessionActive
	wasDisconnecting := a.hostSessionDisconnecting
	a.hostSessionActive = active
	a.hostSession = state
	if !active {
		a.hostSessionDisconnecting = false
		a.hostSessionOverlayHiddenID = ""
		a.lastNotifiedHostFileID = ""
		a.hostShieldExpanded = false
		a.destroyHostSessionOverlay()
		a.closeHostSessionNotification()
	} else {
		if !wasActive {
			a.showHostSessionNotification()
		}
		if state.LastReceivedFile != nil && state.LastReceivedFile.ID != "" && state.LastReceivedFile.ID != a.lastNotifiedHostFileID {
			a.lastNotifiedHostFileID = state.LastReceivedFile.ID
			a.notifyHostFileReceived(*state.LastReceivedFile)
		}
		if state.PrivacyCurtain {
			a.hideHostSessionOverlay()
		} else if a.hostSessionOverlayHiddenID != state.SessionID {
			a.showHostSessionOverlay()
		}
	}
	if !active && wasActive && wasDisconnecting {
		a.status = tr("Remote session ended")
	}
	if active && !state.PrivacyCurtain && a.hostSessionWin != nil {
		a.hostSessionWin.Update(func() {})
	}
}

func (a *app) loadLocalHostPolicy() {
	policy, err := hostsession.LoadPolicy(hostsession.PolicyPath())
	if err != nil {
		log.Printf("load host policy: %v", err)
	} else {
		a.hostPrivacyCurtain = policy.PrivacyCurtain
		a.hostAutoUnlock = policy.AutoUnlock
	}
	a.unlockCredConfigured = winlock.HasCredential(winlock.CredentialPath())
	a.winServiceStatus = a.refreshWindowsServiceStatus()
}

func (a *app) setPersistentHostPrivacyCurtain(enable bool) {
	policy, err := hostsession.LoadPolicy(hostsession.PolicyPath())
	if err != nil {
		policy = hostsession.Policy{}
	}
	policy.PrivacyCurtain = enable
	if err := hostsession.SavePolicy(hostsession.PolicyPath(), policy); err != nil {
		a.showToast(readableError(err), badgeDanger)
		return
	}
	a.hostPrivacyCurtain = enable
	if a.hostSessionActive && a.hostSession.SessionID != "" {
		if err := hostsession.EnqueueSetPrivacyCurtain(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, enable); err != nil {
			a.showToast(readableError(err), badgeDanger)
			return
		}
	} else if !enable {
		_ = hostsession.EnqueueSetPrivacyCurtain(hostsession.CommandQueueDir(hostsession.CommandPath()), "", false)
	}
	if enable {
		a.showToast(tr("Host privacy screen enabled"), badgeSuccess)
	} else {
		a.showToast(tr("Host privacy screen disabled"), badgeNeutral)
	}
}

func (a *app) setPersistentHostAutoUnlock(enable bool) {
	policy, err := hostsession.LoadPolicy(hostsession.PolicyPath())
	if err != nil {
		policy = hostsession.Policy{}
	}
	policy.AutoUnlock = enable
	if err := hostsession.SavePolicy(hostsession.PolicyPath(), policy); err != nil {
		a.showToast(readableError(err), badgeDanger)
		return
	}
	a.hostAutoUnlock = enable
	if enable {
		a.showToast(tr("Trusted auto-unlock enabled"), badgeSuccess)
	} else {
		a.showToast(tr("Trusted auto-unlock disabled"), badgeNeutral)
	}
}

func (a *app) syncHostAutoLockPolicy(enable bool) {
	path := hostsession.PolicyPath()
	policy, err := hostsession.LoadPolicy(path)
	if err != nil {
		policy = hostsession.Policy{Version: hostsession.Version}
	}
	if policy.AutoLockOnDisconnect == enable {
		return
	}
	policy.AutoLockOnDisconnect = enable
	if err := hostsession.SavePolicy(path, policy); err != nil {
		log.Printf("save host auto-lock policy: %v", err)
	}
}

func (a *app) saveWindowsUnlockCredential() {
	if err := winlock.ValidateCredential(a.unlockPassword); err != nil {
		a.unlockCredErr = err.Error()
		return
	}
	if err := winlock.SaveCredential(winlock.CredentialPath(), a.unlockPassword); err != nil {
		a.unlockCredErr = readableError(err)
		return
	}
	a.unlockPassword = ""
	a.unlockCredErr = ""
	a.unlockCredConfigured = true
	a.showToast(tr("Windows unlock credential saved locally"), badgeSuccess)
}

func (a *app) clearWindowsUnlockCredential() {
	if err := winlock.DeleteCredential(winlock.CredentialPath()); err != nil {
		a.showToast(readableError(err), badgeDanger)
		return
	}
	a.unlockCredConfigured = false
	a.unlockPassword = ""
	a.unlockCredErr = ""
	a.showToast(tr("Windows unlock credential cleared"), badgeNeutral)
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

			// Expanded Shield Panel (Local Input Priority, Live Channels, Audit Feed)
			if a.hostShieldExpanded {
				ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
				ui.Row(c).Grow(1).WidthPercent(100).Padding(12, 14).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(8).Children(func() {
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
							ev := a.hostSession.AuditEvents[0]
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
		return
	}
	if err := hostsession.EnqueueSetPrivacyCurtain(hostsession.CommandQueueDir(hostsession.CommandPath()), a.hostSession.SessionID, enable); err != nil {
		a.showToast(readableError(err), badgeDanger)
	}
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
	case "turn", "relay":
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

func (a *app) notifyHostFileReceived(rf hostsession.ReceivedFile) {
	dir := filepath.Dir(rf.Path)
	body := fmt.Sprintf(tr("Saved %s to %s"), rf.Name, dir)
	a.showToast(body, badgeSuccess)
	if !mygo.NotificationsSupported() {
		return
	}
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "deskpeer-file-" + rf.ID,
		Title: tr("File received"),
		Body:  body,
		Group: "deskpeer-file-transfer",
	})
	note.OnClick(func() {
		a.showMainWindow()
		if a.win != nil {
			a.win.Focus()
		}
	})
	go func() {
		if err := note.Show(); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			log.Printf("show host file notification: %v", err)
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
	if a.quitting.Load() {
		return
	}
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

func (a *app) destroyHostSessionOverlay() {
	if a.destroyHostOverlayFn != nil {
		a.destroyHostOverlayFn()
	}
	if a.hostSessionWin != nil {
		win := a.hostSessionWin
		a.hostSessionWin = nil
		win.Destroy()
	}
}

func (a *app) clearHostSessionUI() {
	a.hostSessionActive = false
	a.hostSession = hostsession.State{}
	a.hostSessionDisconnecting = false
	a.hostSessionOverlayHiddenID = ""
	a.lastNotifiedHostFileID = ""
	a.hostShieldExpanded = false
	a.destroyHostSessionOverlay()
	a.closeHostSessionNotification()
}
