package main

import (
	"errors"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

type androidSessionControl struct {
	initialized        atomic.Bool
	screenOffSupported atomic.Bool
	screenOffActive    atomic.Bool
	rightClickBack     atomic.Bool
	suppressRightUp    bool
}

func hasCapability(caps []string, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return false
	}
	for _, entry := range caps {
		if strings.EqualFold(strings.TrimSpace(entry), want) {
			return true
		}
	}
	return false
}

func deviceSupportsShell(d client.Device) bool {
	if !isAndroidPlatform(d.Platform) {
		return true
	}
	if hasCapability(d.Capabilities, protocol.CapabilityShell) {
		return true
	}
	return protocol.NormalizeHostMode(d.HostMode) == protocol.HostModePrivileged
}

func deviceSupportsAgentCLI(d client.Device) bool {
	return !isAndroidPlatform(d.Platform)
}

func normalizeSessionKindForDevice(d client.Device, kind string) string {
	norm := protocol.NormalizeSessionKind(kind)
	if !isAndroidPlatform(d.Platform) {
		return norm
	}
	if norm == protocol.SessionKindAgent {
		return protocol.SessionKindDesktop
	}
	if norm == protocol.SessionKindShell && !deviceSupportsShell(d) {
		return protocol.SessionKindDesktop
	}
	return norm
}

func effectiveConnectKindForDevice(d client.Device, kind int) int {
	if !isAndroidPlatform(d.Platform) {
		return kind
	}
	if kind == 1 {
		return 0
	}
	if kind == 2 && !deviceSupportsShell(d) {
		return 0
	}
	return kind
}

func androidHostModeLabel(d client.Device) (string, badgeTone, bool) {
	if !isAndroidPlatform(d.Platform) {
		return "", badgeNeutral, false
	}
	switch protocol.NormalizeHostMode(d.HostMode) {
	case protocol.HostModePrivileged:
		return "Privileged", badgeAccent, true
	case protocol.HostModeRootless:
		return "Rootless", badgeNeutral, true
	default:
		return "", badgeNeutral, false
	}
}

func renderLegacyAndroidHostBadge(c *ui.Context, p palette, d client.Device) {
	label, tone, ok := androidHostModeLabel(d)
	if !ok {
		return
	}
	pillBadge(c, p, label, tone)
}

func (a *app) legacyConnectCTALabelForDevice(device client.Device) string {
	switch effectiveConnectKindForDevice(device, a.connectSessionKind) {
	case 1:
		return "Connect Agent CLI"
	case 2:
		return "Connect Remote Shell"
	case 3:
		return "Connect File Transfer"
	default:
		if isAndroidPlatform(device.Platform) {
			return "Connect Android"
		}
		return "Connect Desktop"
	}
}

func (a *app) legacyConnectCardButtonTextForDevice(device client.Device) string {
	switch effectiveConnectKindForDevice(device, a.connectSessionKind) {
	case 1:
		return tr("Agent CLI") + " ↗"
	case 2:
		return tr("Remote Shell") + " ↗"
	case 3:
		return tr("File Transfer") + " ↗"
	default:
		return tr("Connect") + " ↗"
	}
}

func (a *app) renderLegacyAndroidDeviceConnectButtons(c *ui.Context, p palette, device client.Device) {
	hasShell := deviceSupportsShell(device)
	kinds := []int{0, 3}
	labels := []string{"Remote Control", "File Transfer"}
	if hasShell {
		kinds = []int{0, 2, 3}
		labels = []string{"Remote Control", "Remote Shell", "File Transfer"}
	}
	effective := effectiveConnectKindForDevice(device, a.connectSessionKind)
	sel := 0
	for i, k := range kinds {
		if k == effective {
			sel = i
			break
		}
	}
	if craftedSegmentedFull(c, p, &sel, tr("Session kind"), labels...) {
		if sel >= 0 && sel < len(kinds) {
			a.connectSessionKind = kinds[sel]
		}
	}
	label := a.legacyConnectCTALabelForDevice(device)
	primaryButton(c, p, label, playSVG, a.busy || a.session != nil || !device.Online, func() {
		a.selected = device.ID
		a.connectMode = 0
		a.unattendedConnect = false
		a.pinPopoverOpen = false
		a.unattendedPassword = ""
		a.startSession()
	}).WidthPercent(100).Height(36)
}

func (cs *controllerSession) initAndroidSessionDefaults() {
	if cs == nil {
		return
	}
	if isAndroidPlatform(cs.targetPlatform) || hasCapability(cs.targetCapabilities, protocol.CapabilityMobileNav) {
		cs.showLocalCursor.Store(true)
		cs.androidControl.rightClickBack.Store(true)
		cs.androidControl.initialized.Store(true)
	}
	if hasCapability(cs.targetCapabilities, protocol.CapabilityScreenOff) {
		cs.androidControl.screenOffSupported.Store(true)
	}
}

func (cs *controllerSession) isAndroidSession() bool {
	if cs == nil {
		return false
	}
	if isAndroidPlatform(cs.targetPlatform) {
		return true
	}
	if cs.supportsRemoteSystemAction(protocol.SystemActionNavBack) {
		return true
	}
	cs.mu.Lock()
	caps := cs.targetCapabilities
	cs.mu.Unlock()
	return hasCapability(caps, protocol.CapabilityMobileNav)
}

func (cs *controllerSession) applyAndroidAcceptMetadata(payload protocol.SessionAcceptPayload) {
	if cs == nil {
		return
	}
	normMode := protocol.NormalizeHostMode(payload.HostMode)
	normCaps := protocol.NormalizeCapabilities(payload.Capabilities)
	if normMode == "" && len(normCaps) == 0 {
		return
	}
	cs.mu.Lock()
	if normMode != "" {
		cs.targetHostMode = normMode
	}
	if len(normCaps) > 0 {
		cs.targetCapabilities = normCaps
	}
	cs.mu.Unlock()
	if hasCapability(normCaps, protocol.CapabilityScreenOff) {
		cs.androidControl.screenOffSupported.Store(true)
	}
	if hasCapability(normCaps, protocol.CapabilityMobileNav) && cs.androidControl.initialized.CompareAndSwap(false, true) {
		cs.showLocalCursor.Store(true)
		cs.androidControl.rightClickBack.Store(true)
	}
	cs.markUIStateDirty()
}

func (cs *controllerSession) applyAndroidPermissionsControl(msg protocol.ControlMessage) {
	if cs == nil {
		return
	}
	if msg.ScreenOffSupported {
		cs.androidControl.screenOffSupported.Store(true)
	}
	cs.androidControl.screenOffActive.Store(msg.ScreenOffActive)
	if cs.supportsRemoteSystemAction(protocol.SystemActionNavBack) && cs.androidControl.initialized.CompareAndSwap(false, true) {
		cs.showLocalCursor.Store(true)
		cs.androidControl.rightClickBack.Store(true)
	}
	cs.markUIStateDirty()
}

func (cs *controllerSession) applyAndroidScreenOffControl(msg protocol.ControlMessage) {
	if cs == nil {
		return
	}
	if msg.ScreenOffSupported {
		cs.androidControl.screenOffSupported.Store(true)
	}
	active := msg.ScreenOffActive
	if msg.Enabled != nil {
		active = *msg.Enabled
	}
	cs.androidControl.screenOffActive.Store(active)
	cs.markUIStateDirty()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) handleAndroidControlError(code protocol.ErrorCode, localized string) bool {
	if cs == nil || code != protocol.ErrorCodeScreenOffUnsupported {
		return false
	}
	cs.androidControl.screenOffActive.Store(false)
	cs.markUIStateDirty()
	if strings.TrimSpace(localized) == "" {
		localized = tr("Screen off is not supported on this Android device.")
	}
	cs.showSessionToast(localized, badgeDanger)
	return true
}

func (cs *controllerSession) sendControlMessage(msg protocol.ControlMessage) error {
	if cs == nil {
		return errors.New("session is nil")
	}
	if cs.controlSendFn != nil {
		return cs.controlSendFn(msg)
	}
	cs.mu.Lock()
	control := cs.channels.Control
	cs.mu.Unlock()
	if control == nil || control.ReadyState() != webrtc.DataChannelStateOpen {
		return errors.New("control channel is not open")
	}
	return session.SendControl(control, msg)
}

func (cs *controllerSession) androidControlsAllowed() bool {
	if cs == nil {
		return false
	}
	access := cs.permissionSnapshot()
	return access.Keyboard || access.Mouse
}

func (cs *controllerSession) triggerAndroidSystemAction(action string) bool {
	if cs == nil || !protocol.IsValidSystemAction(action) || !cs.androidControlsAllowed() {
		return false
	}
	if err := cs.sendControlMessage(protocol.ControlMessage{
		Type:   protocol.ControlSystemAction,
		Action: action,
	}); err != nil {
		return false
	}
	return true
}

func (cs *controllerSession) toggleAndroidScreenOff(enabled bool) bool {
	if cs == nil || !cs.androidControl.screenOffSupported.Load() || !cs.androidControlsAllowed() {
		return false
	}
	val := enabled
	if err := cs.sendControlMessage(protocol.ControlMessage{
		Type:    protocol.ControlScreenOff,
		Enabled: &val,
	}); err != nil {
		return false
	}
	cs.androidControl.screenOffActive.Store(enabled)
	cs.markUIStateDirty()
	if enabled {
		cs.showSessionToast(tr("Remote screen turned off"), badgeAccent)
	} else {
		cs.showSessionToast(tr("Remote screen turned on"), badgeSuccess)
	}
	cs.updateSessionUI(func() {})
	return true
}

func (cs *controllerSession) setAndroidRightClickBack(enabled bool) {
	if cs == nil {
		return
	}
	cs.androidControl.rightClickBack.Store(enabled)
	cs.markUIStateDirty()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) handleAndroidRightClick(kind ui.InputKind, button string) bool {
	if cs == nil || button != "right" {
		return false
	}
	if kind == ui.InputPointerUp {
		cs.inputMu.Lock()
		suppressed := cs.androidControl.suppressRightUp
		cs.androidControl.suppressRightUp = false
		cs.inputMu.Unlock()
		return suppressed
	}
	if kind != ui.InputPointerDown || !cs.isAndroidSession() || !cs.androidControl.rightClickBack.Load() {
		return false
	}
	cs.inputMu.Lock()
	cs.androidControl.suppressRightUp = true
	cs.inputMu.Unlock()
	cs.triggerAndroidSystemAction(protocol.SystemActionNavBack)
	return true
}

func (cs *controllerSession) androidSessionSnapshot() uibridge.AndroidSessionState {
	if cs == nil || !cs.isAndroidSession() {
		return uibridge.AndroidSessionState{}
	}
	cs.mu.Lock()
	hostMode := protocol.NormalizeHostMode(cs.targetHostMode)
	cs.mu.Unlock()
	return uibridge.AndroidSessionState{
		Active:             true,
		HostMode:           hostMode,
		PowerToggleAvail:   cs.supportsRemoteSystemAction(protocol.SystemActionPowerToggle),
		RotateAvail:        cs.supportsRemoteSystemAction(protocol.SystemActionRotateScreen),
		ScreenOffSupported: cs.androidControl.screenOffSupported.Load(),
		ScreenOffActive:    cs.androidControl.screenOffActive.Load(),
		RightClickBack:     cs.androidControl.rightClickBack.Load(),
		ControlsAllowed:    cs.androidControlsAllowed(),
	}
}

// resolvePreservedResolutionIndex preserves the user's selected short-side
// resolution tier across portrait <-> landscape rotation or monitor updates.
func resolvePreservedResolutionIndex(prevPresets []protocol.ResolutionPreset, prevIdx int, nextPresets []protocol.ResolutionPreset) int {
	if len(nextPresets) == 0 || len(prevPresets) == 0 || prevIdx <= 0 || prevIdx >= len(prevPresets) {
		return 0
	}
	prev := prevPresets[prevIdx]
	wantShort := min(prev.Width, prev.Height)
	if wantShort <= 0 {
		return 0
	}
	nativeShort := min(nextPresets[0].Width, nextPresets[0].Height)
	if wantShort >= nativeShort {
		return 0
	}
	for i := 1; i < len(nextPresets); i++ {
		if min(nextPresets[i].Width, nextPresets[i].Height) == wantShort {
			return i
		}
	}
	for i := 1; i < len(nextPresets); i++ {
		if nextPresets[i].Name == prev.Name {
			return i
		}
	}
	return 0
}

func androidRailButton(c *ui.Context, p palette, icon *ui.SVG, label, tip string, active, disabled bool, onClick func()) {
	bg := p.FlatButtonBG
	border := p.Border
	fg := p.Text
	if active {
		bg = p.Accent
		border = p.AccentBorder
		fg = p.AccentText
	}
	btn := ui.ButtonBase(c).
		Label(tr(tip)).
		Tooltip(tr(tip)).
		WidthPercent(100).
		Height(40).
		Radius(8).
		Padding(4, 2).
		Center().
		Disabled(disabled)
	if !disabled {
		if btn.Pressed() {
			bg = p.SurfacePressed
		} else if btn.Hovered() && !active {
			bg = p.FlatButtonHoverBG
		}
	} else {
		fg = p.TextMuted
	}
	btn.Background(bg).Border(1, border).Children(func() {
		ui.Column(c).Center().Gap(2).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(14, 14).TextColor(fg)
			}
			ui.Text(c, tr(label)).FontSize(9).FontWeight(600).TextColor(fg).SingleLine()
		})
	})
	if btn.Clicked() && !disabled && onClick != nil {
		onClick()
	}
}

func (cs *controllerSession) renderLegacyAndroidNavRail(c *ui.Context, p palette) {
	if cs == nil || !cs.isAndroidSession() || cs.isNonDesktopMode() || cs.isFileManagerOpen() {
		return
	}
	st := cs.androidSessionSnapshot()
	disabled := !st.ControlsAllowed
	ui.Box(c).Width(1).HeightPercent(100).Shrink(0).Background(p.Border)
	ui.Column(c).
		Width(64).
		HeightPercent(100).
		Shrink(0).
		Background(p.TopBarBG).
		Padding(8, 6).
		Gap(6).
		Children(func() {
			ui.Scroll(c).Grow(1).WidthPercent(100).MinHeight(0).Children(func() {
				ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
					androidRailButton(c, p, chevronLeftSVG, "Back", "Back", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionNavBack)
					})
					androidRailButton(c, p, smartphoneSVG, "Home", "Home", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionNavHome)
					})
					androidRailButton(c, p, allWindowsSVG, "Recents", "Recents", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionNavRecents)
					})
					androidRailButton(c, p, chevronDownSVG, "Notifs", "Notifications", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionNavNotifications)
					})
					ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
					androidRailButton(c, p, volumeSVG, "Vol+", "Volume Up", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionVolumeUp)
					})
					androidRailButton(c, p, volumeSVG, "Vol-", "Volume Down", false, disabled, func() {
						cs.triggerAndroidSystemAction(protocol.SystemActionVolumeDown)
					})
					lockAction := protocol.SystemActionScreenLock
					lockLabel := "Lock"
					lockTip := "Lock Screen"
					if st.PowerToggleAvail {
						lockAction = protocol.SystemActionPowerToggle
						lockLabel = "Power"
						lockTip = "Power"
					}
					androidRailButton(c, p, lockSVG, lockLabel, lockTip, false, disabled, func() {
						cs.triggerAndroidSystemAction(lockAction)
					})
					if st.RotateAvail {
						androidRailButton(c, p, refreshSVG, "Rotate", "Rotate Screen", false, disabled, func() {
							cs.triggerAndroidSystemAction(protocol.SystemActionRotateScreen)
						})
					}
					if st.ScreenOffSupported {
						ic := eyeSVG
						if st.ScreenOffActive {
							ic = eyeOffSVG
						}
						androidRailButton(c, p, ic, "Screen Off", "Screen Off", st.ScreenOffActive, disabled, func() {
							cs.toggleAndroidScreenOff(!st.ScreenOffActive)
						})
					}
				})
			})
		})
}

func (cs *controllerSession) renderLegacyAndroidActionsPopover(c *ui.Context, p palette, access protocol.Permissions, scPrefs ShortcutPrefs) {
	st := cs.androidSessionSnapshot()
	disabled := !st.ControlsAllowed
	ui.Column(c).Width(340).Padding(14, 14).Gap(10).Children(func() {
		tText(c, "Android actions").FontSize(11).FontWeight(700).TextColor(p.TextMuted)
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			sessionPopoverActionRow(c, p, chevronLeftSVG, "Back", "Navigate back on Android.", "", disabled, func() {
				cs.actionsPopoverOpen = false
				cs.triggerAndroidSystemAction(protocol.SystemActionNavBack)
			})
			sessionPopoverActionRow(c, p, smartphoneSVG, "Home", "Return to Android home screen.", "", disabled, func() {
				cs.actionsPopoverOpen = false
				cs.triggerAndroidSystemAction(protocol.SystemActionNavHome)
			})
			sessionPopoverActionRow(c, p, allWindowsSVG, "Recents", "Open recent Android apps.", "", disabled, func() {
				cs.actionsPopoverOpen = false
				cs.triggerAndroidSystemAction(protocol.SystemActionNavRecents)
			})
			sessionPopoverActionRow(c, p, chevronDownSVG, "Notifications", "Expand Android notification shade.", "", disabled, func() {
				cs.actionsPopoverOpen = false
				cs.triggerAndroidSystemAction(protocol.SystemActionNavNotifications)
			})
			lockAction := protocol.SystemActionScreenLock
			lockTitle := "Lock Screen"
			if st.PowerToggleAvail {
				lockAction = protocol.SystemActionPowerToggle
				lockTitle = "Power"
			}
			sessionPopoverActionRow(c, p, lockSVG, lockTitle, "Lock or toggle the Android screen.", "", disabled, func() {
				cs.actionsPopoverOpen = false
				cs.triggerAndroidSystemAction(lockAction)
			})
			if st.RotateAvail {
				sessionPopoverActionRow(c, p, refreshSVG, "Rotate Screen", "Toggle portrait and landscape orientation.", "", disabled, func() {
					cs.actionsPopoverOpen = false
					cs.triggerAndroidSystemAction(protocol.SystemActionRotateScreen)
				})
			}
			sessionPopoverActionRow(c, p, monitorSVG, "Toggle Full Screen", "", shortcutHintLabel(scPrefs, shortcutToggleFullscreen), false, func() {
				cs.actionsPopoverOpen = false
				cs.executeSessionShortcut(shortcutToggleFullscreen)
			})
		})
		ui.Box(c).Height(1).WidthPercent(100).Background(p.Border)
		tText(c, "Input options").FontSize(11).FontWeight(700).TextColor(p.TextMuted)
		ui.Column(c).WidthPercent(100).Gap(6).Children(func() {
			sessionPopoverToggleRow(
				c, p, "Right-click → Back", "Map mouse right-click to Android Back.",
				"", st.RightClickBack, disabled,
				func() { cs.setAndroidRightClickBack(!st.RightClickBack) },
			)
			if st.ScreenOffSupported {
				sessionPopoverToggleRow(
					c, p, "Screen Off", "Keep remote streaming active with the phone screen turned off.",
					"", st.ScreenOffActive, disabled,
					func() { cs.toggleAndroidScreenOff(!st.ScreenOffActive) },
				)
			}
			sessionPopoverToggleRow(
				c, p, "Local cursor", "Keep the local pointer visible while controlling Android.",
				shortcutHintLabel(scPrefs, shortcutToggleLocalCursor),
				cs.showLocalCursor.Load(), false,
				cs.toggleLocalCursor,
			)
		})
		_ = access
	})
}
