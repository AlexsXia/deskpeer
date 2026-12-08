package main

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

var ErrRelativeMouseUnavailable = errors.New("relative mouse lock unavailable")

type relativeMouseLock interface {
	Start(nativeHandle uintptr, onDelta func(dx, dy float64), onAutoUnlock func()) error
	Stop()
}

type relativeMouseState struct {
	mu                 sync.Mutex
	locked             atomic.Bool
	focusScreenPending atomic.Bool
	lock               relativeMouseLock
}

func (cs *controllerSession) isRelativeMouseLocked() bool {
	return cs != nil && cs.relMouse.locked.Load()
}

func (cs *controllerSession) toggleRelativeMouse() {
	if cs == nil {
		return
	}
	cs.setRelativeMouseLocked(!cs.isRelativeMouseLocked())
}

func (cs *controllerSession) unlockRelativeMouse() {
	if cs != nil && cs.relMouse.locked.Load() {
		cs.setRelativeMouseLocked(false)
	}
}

func (cs *controllerSession) setRelativeMouseLocked(locked bool) {
	if cs == nil {
		return
	}
	if locked {
		if cs.closed.Load() || cs.isNonDesktopMode() || !cs.permissionSnapshot().Mouse {
			cs.showSessionToast(tr("Relative mouse mode is unavailable for this session"), badgeNeutral)
			return
		}
	}

	var handle uintptr
	hasWindow := false
	if cs.app != nil {
		if win := cs.app.sessionWin.Load(); win != nil && !win.IsDestroyed() {
			hasWindow = true
			handle = win.NativeHandle()
		}
	}

	cs.relMouse.mu.Lock()
	if cs.relMouse.locked.Load() == locked {
		cs.relMouse.mu.Unlock()
		return
	}
	var toStop relativeMouseLock
	if locked {
		if cs.app != nil && (!hasWindow || handle == 0) {
			cs.relMouse.mu.Unlock()
			cs.showSessionToast(tr("Relative mouse mode is unavailable for this session"), badgeNeutral)
			return
		}
		if hasWindow && handle != 0 {
			lk := newPlatformRelativeMouseLock()
			if err := lk.Start(handle, cs.sendRelativeMouseDelta, func() {
				cs.setRelativeMouseLocked(false)
			}); err != nil {
				cs.relMouse.mu.Unlock()
				cs.showSessionToast(tr("Could not lock cursor for relative mouse mode"), badgeNeutral)
				return
			}
			cs.relMouse.lock = lk
		}
		cs.relMouse.locked.Store(true)
	} else {
		toStop = cs.relMouse.lock
		cs.relMouse.lock = nil
		cs.relMouse.locked.Store(false)
	}
	cs.relMouse.mu.Unlock()

	if locked {
		cs.closeAllSessionPopovers()
		cs.relMouse.focusScreenPending.Store(true)
	}
	if toStop != nil {
		toStop.Stop()
	}

	cs.sendMouseLockControl(locked)
	cs.markUIStateDirty()
	cs.requestCursorRedraw()
	if !cs.closed.Load() {
		if locked {
			cs.showSessionToast(tr("Relative mouse locked (ESC to release)"), badgeAccent)
		} else {
			cs.showSessionToast(tr("Relative mouse unlocked"), badgeNeutral)
		}
	}
}

func (cs *controllerSession) sendMouseLockControl(locked bool) {
	if cs == nil {
		return
	}
	msg := protocol.ControlMessage{
		Type:   protocol.ControlMouseLock,
		Locked: &locked,
	}
	if cs.controlSendFn != nil {
		_ = cs.controlSendFn(msg)
		return
	}
	if cs.channels.Control != nil {
		_ = session.SendControl(cs.channels.Control, msg)
	}
}

func (cs *controllerSession) sendRelativeMouseDelta(dx, dy float64) {
	if cs == nil || cs.closed.Load() || !cs.isActiveTab() || !cs.relMouse.locked.Load() {
		return
	}
	if dx == 0 && dy == 0 {
		return
	}
	if !cs.inputAllowed("mouse") {
		return
	}
	ev := input.Event{
		Kind:     input.KindMouseMove,
		Relative: true,
		DX:       dx,
		DY:       dy,
		Seq:      cs.allocPointerSeq(),
	}
	if cs.inputSender != nil {
		cs.inputSender(ev)
		return
	}
	if !cs.inputChannelOpen() {
		return
	}
	cs.sendInputOnChannel(ev, cs.inputDataChannel())
}

func (cs *controllerSession) tryHandleRelativeMouseShortcut(ev ui.InputEvent) bool {
	if cs == nil || ev.Kind != ui.InputKeyDown || ev.Repeat {
		return false
	}
	if ev.Mods == (ui.Ctrl|ui.Alt) && (ev.Key == ui.KeyG || ev.Code == ui.CodeKeyG) {
		cs.suppressShortcutCode(resolveInputKeyCode(ev))
		cs.releaseHeldKeys()
		cs.toggleRelativeMouse()
		cs.markUIStateDirty()
		return true
	}
	if cs.relMouse.locked.Load() && (ev.Key == ui.KeyEscape || ev.Code == ui.CodeEscape) {
		cs.suppressShortcutCode(resolveInputKeyCode(ev))
		cs.setRelativeMouseLocked(false)
		cs.markUIStateDirty()
		return true
	}
	return false
}
