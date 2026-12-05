package main

import (
	"strings"

	"syngnat.top/deskpeer/internal/protocol"
)

// isTransientDesktopUnavailableMessage recognizes the legacy v0.0.55 agent
// warning text that was previously emitted under ErrorCodeVideo.
func isTransientDesktopUnavailableMessage(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "temporarily unavailable") ||
		strings.Contains(lower, "waiting to resume")
}

// isTransientDesktopUnavailableError reports whether a remote control error
// describes a temporary, recoverable desktop switch (UAC, lock screen, SAS).
func isTransientDesktopUnavailableError(code protocol.ErrorCode, message string) bool {
	if code == protocol.ErrorCodeDesktopUnavailable {
		return true
	}
	return code == protocol.ErrorCodeVideo && isTransientDesktopUnavailableMessage(message)
}

// isFatalRemoteVideoError reports whether a remote control error means the
// remote video stream has permanently failed and the local decoder must stop.
func isFatalRemoteVideoError(code protocol.ErrorCode, message string) bool {
	if isTransientDesktopUnavailableError(code, message) {
		return false
	}
	switch code {
	case protocol.ErrorCodeVideo, protocol.ErrorCodeScreenCapture, protocol.ErrorCodeScreenPermission:
		return true
	default:
		return false
	}
}

// resolveSessionMonitor picks the active monitor ID when the agent sends a
// ControlMonitors list. When no valid monitor is currently selected, it prefers
// the agent's reported active monitor ID (when explicitly non-zero and valid),
// otherwise the primary monitor, falling back to monitors[0]. If the picked
// primary monitor is not monitors[0] and an older agent omitted monitor_id,
// shouldRequestSelect is true so the controller tells the agent to switch.
func resolveSessionMonitor(monitors []protocol.MonitorInfo, currentSelected int, reportedMonitorID int) (selected int, shouldRequestSelect bool) {
	if len(monitors) == 0 {
		return currentSelected, false
	}
	hasID := func(id int) bool {
		for _, m := range monitors {
			if m.ID == id {
				return true
			}
		}
		return false
	}
	if currentSelected >= 0 && hasID(currentSelected) {
		return currentSelected, false
	}
	if reportedMonitorID > 0 && hasID(reportedMonitorID) {
		return reportedMonitorID, false
	}
	picked := monitors[0].ID
	for _, m := range monitors {
		if m.Primary {
			picked = m.ID
			break
		}
	}
	if picked != monitors[0].ID && reportedMonitorID != picked {
		return picked, true
	}
	return picked, false
}

func (cs *controllerSession) clearTransientDesktopWarningIfActive() {
	if cs == nil {
		return
	}
	cs.mu.Lock()
	active := cs.remoteWarning != "" && cs.remoteWarningCode == protocol.ErrorCodeDesktopUnavailable
	if active {
		cs.clearRemoteWarningLocked()
	}
	cs.mu.Unlock()
	if active {
		cs.updateSessionUI(func() {})
	}
}
