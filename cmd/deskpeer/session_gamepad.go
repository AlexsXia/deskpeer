package main

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"syngnat.top/deskpeer/internal/input"
)

const gamepadPollInterval = 8 * time.Millisecond // 125 Hz

type gamepadSessionState struct {
	mu       sync.Mutex
	enabled  atomic.Bool
	cancel   context.CancelFunc
	done     chan struct{}
	readerFn func() input.GamepadReader
}

func (cs *controllerSession) isGamepadPassthroughEnabled() bool {
	return cs != nil && cs.gamepad.enabled.Load()
}

func (cs *controllerSession) stopGamepadPassthrough() {
	if cs != nil {
		cs.setGamepadPassthrough(false)
	}
}

func (cs *controllerSession) setGamepadPassthrough(enabled bool) {
	if cs == nil {
		return
	}
	if enabled {
		perms := cs.permissionSnapshot()
		if cs.closed.Load() || cs.isNonDesktopMode() || (!perms.Mouse && !perms.Keyboard) {
			cs.showSessionToast(tr("Gamepad passthrough is unavailable for this session"), badgeNeutral)
			return
		}
	}

	cs.gamepad.mu.Lock()
	if cs.gamepad.enabled.Load() == enabled {
		cs.gamepad.mu.Unlock()
		return
	}
	if !enabled {
		cancel := cs.gamepad.cancel
		done := cs.gamepad.done
		cs.gamepad.cancel = nil
		cs.gamepad.done = nil
		cs.gamepad.enabled.Store(false)
		cs.gamepad.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if done != nil {
			select {
			case <-done:
			case <-time.After(250 * time.Millisecond):
			}
		}
		cs.markUIStateDirty()
		if !cs.closed.Load() {
			cs.showSessionToast(tr("Gamepad passthrough disabled"), badgeNeutral)
		}
		return
	}

	readerFn := cs.gamepad.readerFn
	if readerFn == nil {
		readerFn = input.NewGamepadReader
	}
	reader := readerFn()
	if reader == nil {
		cs.gamepad.mu.Unlock()
		cs.showSessionToast(tr("No gamepad reader available on this platform"), badgeNeutral)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	cs.gamepad.cancel = cancel
	cs.gamepad.done = done
	cs.gamepad.enabled.Store(true)
	cs.gamepad.mu.Unlock()

	go cs.runGamepadPollLoop(ctx, reader, done)
	cs.markUIStateDirty()
	cs.showSessionToast(tr("Gamepad passthrough enabled (125 Hz)"), badgeAccent)
}

func (cs *controllerSession) runGamepadPollLoop(ctx context.Context, reader input.GamepadReader, done chan struct{}) {
	defer close(done)
	defer func() { _ = reader.Close() }()

	ticker := time.NewTicker(gamepadPollInterval)
	defer ticker.Stop()

	var prev [input.MaxGamepads]input.GamepadReport
	var hasPrev [input.MaxGamepads]bool

	pollOnce := func() {
		reports, err := reader.Poll()
		if err != nil {
			return
		}
		var seen [input.MaxGamepads]bool
		for _, rep := range reports {
			if rep.Index >= input.MaxGamepads {
				continue
			}
			idx := int(rep.Index)
			seen[idx] = true
			if !hasPrev[idx] || prev[idx] != rep {
				prev[idx] = rep
				hasPrev[idx] = true
				cs.sendGamepadReport(rep)
			}
		}
		for idx := 0; idx < input.MaxGamepads; idx++ {
			if hasPrev[idx] && prev[idx].Connected && !seen[idx] {
				disc := input.GamepadReport{Index: uint8(idx), Connected: false}
				prev[idx] = disc
				cs.sendGamepadReport(disc)
			}
		}
	}

	pollOnce()
	for {
		select {
		case <-ctx.Done():
			for idx := 0; idx < input.MaxGamepads; idx++ {
				if hasPrev[idx] && prev[idx].Connected {
					cs.sendGamepadReport(input.GamepadReport{Index: uint8(idx), Connected: false})
				}
			}
			return
		case <-cs.done:
			return
		case <-ticker.C:
			if cs.isActiveTab() {
				pollOnce()
			}
		}
	}
}

func (cs *controllerSession) sendGamepadReport(report input.GamepadReport) {
	if cs == nil || cs.closed.Load() {
		return
	}
	perms := cs.permissionSnapshot()
	if !perms.Mouse && !perms.Keyboard {
		return
	}
	repCopy := report
	ev := input.Event{
		Kind:    input.KindGamepad,
		Gamepad: &repCopy,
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
