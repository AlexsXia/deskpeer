package main

import (
	"strings"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func remoteSystemActionHint(targetPlatform, action string) string {
	normPlatform := strings.ToLower(strings.TrimSpace(targetPlatform))
	switch strings.ToLower(strings.TrimSpace(action)) {
	case protocol.SystemActionShowAllWindows:
		switch normPlatform {
		case "darwin", "macos":
			return "⌃↑"
		case "linux":
			return "Super"
		default:
			return "Win+Tab"
		}
	case protocol.SystemActionShowDesktop:
		switch normPlatform {
		case "darwin", "macos":
			return "F11"
		case "linux":
			return "Super+D"
		default:
			return "Win+D"
		}
	default:
		return ""
	}
}

func (cs *controllerSession) setRemoteSystemActions(actions []string) {
	if cs == nil {
		return
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if len(actions) == 0 {
		cs.remoteSystemActions = nil
		return
	}
	next := make(map[string]bool, len(actions))
	for _, action := range actions {
		norm := strings.ToLower(strings.TrimSpace(action))
		if norm != "" {
			next[norm] = true
		}
	}
	cs.remoteSystemActions = next
}

func (cs *controllerSession) supportsRemoteSystemAction(action string) bool {
	if cs == nil {
		return false
	}
	norm := strings.ToLower(strings.TrimSpace(action))
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.remoteSystemActions[norm]
}

func (cs *controllerSession) triggerRemoteSystemAction(action string) bool {
	if cs == nil || !protocol.IsValidSystemAction(action) {
		return false
	}
	if !cs.permissionSnapshot().Keyboard {
		return false
	}
	if cs.supportsRemoteSystemAction(action) {
		cs.mu.Lock()
		control := cs.channels.Control
		cs.mu.Unlock()
		if control != nil && control.ReadyState() == webrtc.DataChannelStateOpen {
			if err := session.SendControl(control, protocol.ControlMessage{
				Type:   protocol.ControlSystemAction,
				Action: action,
			}); err == nil {
				return true
			}
		}
	}
	seq, ok := input.SystemActionKeySequence(cs.targetPlatform, action)
	if !ok {
		return false
	}
	for _, ev := range seq {
		cs.sendInput(ev)
	}
	return true
}

func (cs *controllerSession) sendShowAllWindows() {
	if cs.triggerRemoteSystemAction(protocol.SystemActionShowAllWindows) {
		cs.showSessionToast(tr("Opened all windows"), badgeAccent)
	}
}

func (cs *controllerSession) sendShowDesktop() {
	if cs.triggerRemoteSystemAction(protocol.SystemActionShowDesktop) {
		cs.showSessionToast(tr("Toggled Show Desktop"), badgeAccent)
	}
}

func (cs *controllerSession) syncLockOnDisconnectControl() {
	if cs == nil || cs.isNonDesktopMode() || !cs.permissionSnapshot().Keyboard {
		return
	}
	on := cs.lockOnDisconnect.Load()
	msg := protocol.ControlMessage{
		Type:    protocol.ControlLockOnDisconnect,
		Enabled: &on,
	}
	if cs.controlSendFn != nil {
		_ = cs.controlSendFn(msg)
		return
	}
	cs.mu.Lock()
	control := cs.channels.Control
	cs.mu.Unlock()
	if control != nil && control.ReadyState() == webrtc.DataChannelStateOpen {
		_ = session.SendControl(control, msg)
	}
}

func (cs *controllerSession) setLockOnDisconnect(on bool) {
	if cs == nil || cs.isNonDesktopMode() || !cs.permissionSnapshot().Keyboard {
		return
	}
	cs.lockOnDisconnect.Store(on)
	cs.syncLockOnDisconnectControl()
	if on {
		cs.showSessionToast(tr("Will lock remote screen on disconnect"), badgeAccent)
	} else {
		cs.showSessionToast(tr("Auto-lock on disconnect turned off"), badgeNeutral)
	}
	cs.markUIStateDirty()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) toggleLockOnDisconnect() {
	if cs == nil {
		return
	}
	cs.setLockOnDisconnect(!cs.lockOnDisconnect.Load())
}
