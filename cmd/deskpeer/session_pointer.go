package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

const (
	pointerMoveInterval      = 4 * time.Millisecond
	pointerBackpressureBytes = 16 << 10
)

func (cs *controllerSession) pointerMoveChannel() (*webrtc.DataChannel, bool) {
	if cs == nil {
		return nil, false
	}
	cs.mu.Lock()
	ch := cs.channels.Pointer
	ready := cs.pointerReady
	inputCh := cs.channels.Input
	cs.mu.Unlock()
	if ch != nil && (ready || ch.ReadyState() == webrtc.DataChannelStateOpen) {
		return ch, true
	}
	return inputCh, false
}

func (cs *controllerSession) pointerBufferedAmount() uint64 {
	ch, _ := cs.pointerMoveChannel()
	if ch == nil {
		return 0
	}
	return ch.BufferedAmount()
}

func (cs *controllerSession) ensurePointerLoop() {
	if cs == nil || cs.done == nil {
		return
	}
	cs.pointerLoopOnce.Do(func() {
		cs.pointerMu.Lock()
		if cs.pointerNotify == nil {
			cs.pointerNotify = make(chan struct{}, 1)
		}
		notify := cs.pointerNotify
		cs.pointerMu.Unlock()
		go cs.pointerSendLoop(notify)
	})
}

func (cs *controllerSession) queuePointerMove(x, y float64) {
	if cs == nil || cs.closed.Load() {
		return
	}
	cs.ensurePointerLoop()
	cs.pointerMu.Lock()
	if cs.closed.Load() {
		cs.pointerMu.Unlock()
		return
	}
	cs.pendingPointer = true
	cs.pendingPointerX = x
	cs.pendingPointerY = y
	notify := cs.pointerNotify
	cs.pointerMu.Unlock()
	if notify != nil {
		select {
		case notify <- struct{}{}:
		default:
		}
	}
}

func (cs *controllerSession) pointerSendLoop(notify <-chan struct{}) {
	var waitTimer *time.Timer
	var waitC <-chan time.Time
	stopTimer := func() {
		if waitTimer != nil {
			if !waitTimer.Stop() {
				select {
				case <-waitTimer.C:
				default:
				}
			}
			waitTimer = nil
			waitC = nil
		}
	}
	defer stopTimer()

	armTimer := func(d time.Duration) {
		if d < 500*time.Microsecond {
			d = 500 * time.Microsecond
		}
		if waitTimer == nil {
			waitTimer = time.NewTimer(d)
			waitC = waitTimer.C
			return
		}
		if !waitTimer.Stop() {
			select {
			case <-waitTimer.C:
			default:
			}
		}
		waitTimer.Reset(d)
		waitC = waitTimer.C
	}

	for {
		cs.pointerMu.Lock()
		pending := cs.pendingPointer
		lastSent := cs.lastPointerSent
		cs.pointerMu.Unlock()

		if pending && !cs.closed.Load() {
			buffered := cs.pointerBufferedAmount()
			now := time.Now()
			elapsed := now.Sub(lastSent)
			switch {
			case buffered > pointerBackpressureBytes:
				armTimer(pointerMoveInterval)
			case !lastSent.IsZero() && elapsed < pointerMoveInterval:
				armTimer(pointerMoveInterval - elapsed)
			default:
				stopTimer()
				cs.pointerMu.Lock()
				if cs.closed.Load() || !cs.pendingPointer {
					cs.pointerMu.Unlock()
					continue
				}
				x, y := cs.pendingPointerX, cs.pendingPointerY
				cs.pendingPointer = false
				cs.lastPointerSent = now
				cs.pointerMu.Unlock()
				cs.sendInput(input.Event{Type: "mouse", Action: "move", X: x, Y: y})
				continue
			}
		}

		select {
		case <-cs.done:
			return
		case <-notify:
		case <-waitC:
			waitTimer = nil
			waitC = nil
		}
	}
}

func (cs *controllerSession) cancelPendingPointerMove() {
	if cs == nil {
		return
	}
	cs.pointerMu.Lock()
	cs.pendingPointer = false
	cs.pointerMu.Unlock()
}

func mapRemoteCursorShape(shape string) ui.Cursor {
	switch shape {
	case input.CursorPointer:
		return ui.CursorPointer
	case input.CursorText:
		return ui.CursorText
	case input.CursorMove:
		return ui.CursorMove
	case input.CursorResizeEW:
		return ui.CursorResizeEW
	case input.CursorResizeNS:
		return ui.CursorResizeNS
	case input.CursorResizeNWSE:
		return ui.CursorResizeNWSE
	case input.CursorResizeNESW:
		return ui.CursorResizeNESW
	case input.CursorNotAllowed:
		return ui.CursorNotAllowed
	case input.CursorCrosshair:
		return ui.CursorCrosshair
	case input.CursorProgress:
		return ui.CursorProgress
	case input.CursorWait:
		return ui.CursorWait
	case input.CursorHelp:
		return ui.CursorHelp
	case input.CursorNone:
		return ui.CursorNone
	default:
		return ui.CursorDefault
	}
}

func (cs *controllerSession) activePointerCursor() (ui.Cursor, bool) {
	if cs == nil || cs.showLocalCursor {
		return 0, false
	}
	if code, msg := cs.activeRemoteWarning(); msg != "" && (code == protocol.ErrorCodeInputPrivilege || code == protocol.ErrorCodeInputSecureDesktop || code == protocol.ErrorCodeAccessibilityPermission) {
		return 0, false
	}
	if !(cs.firstFrameReady.Load() && cs.inputChannelOpen() && cs.permissionSnapshot().Mouse) {
		return 0, false
	}
	cs.mu.Lock()
	hiddenRemote := cs.remoteCursorHidden
	shape := cs.remoteCursorShape
	cs.mu.Unlock()
	if hiddenRemote {
		return mapRemoteCursorShape(shape), true
	}
	return ui.CursorNone, true
}

func (cs *controllerSession) shouldHideLocalCursor() bool {
	cursor, ok := cs.activePointerCursor()
	return ok && cursor == ui.CursorNone
}
