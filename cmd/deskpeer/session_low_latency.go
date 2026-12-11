package main

import (
	"github.com/egoist/mygo/ui"
)

// lowLatencyEnabled reports the effective low-latency preset for this session.
func (cs *controllerSession) lowLatencyEnabled() bool {
	return cs != nil && cs.lowLatency
}

// applyLowLatencyChoice persists and pushes the low-latency preset. The agent
// receives it as VideoSettings.LowLatency and switches capture, reorder and
// playout behavior together, so one toggle is enough (LESSONS L-104: the whole
// preset is one user-visible state, never half applied).
func (cs *controllerSession) applyLowLatencyChoice(enable bool) {
	if cs == nil || cs.lowLatency == enable {
		return
	}
	cs.mu.Lock()
	cs.lowLatency = enable
	cs.mu.Unlock()
	if enable {
		cs.status = tr("Latency priority: on")
	} else {
		cs.status = tr("Latency priority: off")
	}
	cs.sendVideoSettings()
	if cs.app != nil {
		cs.app.localPrefs.LowLatency = enable
		_ = saveLocalPrefs(cs.app.localPrefs)
	}
}

// renderSessionLowLatencySection draws the toggle in the display popover. It
// stays visible when unavailable (L-095) and explains itself instead of
// disappearing, so a missing switch never looks like a broken menu.
func (cs *controllerSession) renderSessionLowLatencySection(c *ui.Context, p palette) {
	if cs == nil {
		return
	}
	enabled := cs.lowLatencyEnabled()
	hint := ""
	if enabled {
		hint = tr("Frames are sent as soon as they change, with a shorter reorder wait and a faster playout queue.")
	} else {
		hint = tr("Keeps the current balance between smoothness and latency.")
	}
	sessionCardToggleRow(c, p, "Latency priority", hint, enabled, false, func() {
		cs.applyLowLatencyChoice(!cs.lowLatencyEnabled())
	})
}
