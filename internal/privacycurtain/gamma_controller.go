package privacycurtain

import (
	"errors"
	"sync"
	"time"
)

const (
	defaultGammaRefreshInterval = 1500 * time.Millisecond
	gammaDisableWaitTimeout     = 2 * time.Second
)

type gammaBackend interface {
	// ApplyBlackout saves original LUTs for any newly discovered active display
	// (never overwriting already-saved originals) and writes zeroed LUTs.
	// Returns an error if no active display can be blacked out.
	ApplyBlackout() error
	// Restore restores all previously saved LUTs and releases display handles.
	Restore()
	// StartEscapeWatch starts listening for local Ctrl+Alt+P / Ctrl+Shift+Alt+P
	// (Control+Option+P on macOS) and invokes onEscape at most once when pressed.
	// Must be best-effort: returning a no-op stop func is allowed if hotkey hooks
	// cannot be registered (e.g. missing Input Monitoring permission).
	StartEscapeWatch(onEscape func()) (stop func())
}

type gammaController struct {
	backend         gammaBackend
	refreshInterval time.Duration

	mu          sync.Mutex
	active      bool
	closed      bool
	onEscape    func()
	stopRefresh chan struct{}
	refreshDone chan struct{}
	stopHotkey  func()

	backendMu sync.Mutex
}

func newGammaController(backend gammaBackend, refreshInterval time.Duration) *gammaController {
	if refreshInterval <= 0 {
		refreshInterval = defaultGammaRefreshInterval
	}
	return &gammaController{
		backend:         backend,
		refreshInterval: refreshInterval,
	}
}

func (c *gammaController) Enable(onLocalEscape func()) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errors.New("privacy curtain controller is closed")
	}
	if c.active {
		c.onEscape = onLocalEscape
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	c.backendMu.Lock()
	// Re-check state after acquiring backendMu in case Disable/Close ran concurrently.
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		c.backendMu.Unlock()
		return errors.New("privacy curtain controller is closed")
	}
	if c.active {
		c.onEscape = onLocalEscape
		c.mu.Unlock()
		c.backendMu.Unlock()
		return nil
	}
	c.mu.Unlock()

	if err := c.backend.ApplyBlackout(); err != nil {
		c.backend.Restore()
		c.backendMu.Unlock()
		return err
	}

	stopRefresh := make(chan struct{})
	refreshDone := make(chan struct{})

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		c.backend.Restore()
		c.backendMu.Unlock()
		close(refreshDone)
		return errors.New("privacy curtain controller is closed")
	}
	c.active = true
	c.onEscape = onLocalEscape
	c.stopRefresh = stopRefresh
	c.refreshDone = refreshDone
	c.mu.Unlock()
	c.backendMu.Unlock()

	stopHotkey := c.backend.StartEscapeWatch(c.handleLocalEscape)

	c.mu.Lock()
	if !c.active || c.closed {
		c.mu.Unlock()
		if stopHotkey != nil {
			stopHotkey()
		}
		return nil
	}
	c.stopHotkey = stopHotkey
	c.mu.Unlock()

	go c.refreshLoop(stopRefresh, refreshDone)
	return nil
}

func (c *gammaController) refreshLoop(stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)
	ticker := time.NewTicker(c.refreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			c.backendMu.Lock()
			if !c.Active() {
				c.backendMu.Unlock()
				return
			}
			_ = c.backend.ApplyBlackout()
			c.backendMu.Unlock()
		}
	}
}

func (c *gammaController) handleLocalEscape() {
	if cb := c.disableAndTakeCallback(); cb != nil {
		cb()
	}
}

func (c *gammaController) Disable() {
	_ = c.disableAndTakeCallback()
}

func (c *gammaController) disableAndTakeCallback() func() {
	c.mu.Lock()
	if !c.active {
		c.mu.Unlock()
		return nil
	}
	c.active = false
	cb := c.onEscape
	c.onEscape = nil
	stopHot := c.stopHotkey
	c.stopHotkey = nil
	stopRef := c.stopRefresh
	refDone := c.refreshDone
	c.stopRefresh = nil
	c.refreshDone = nil
	c.mu.Unlock()

	if stopRef != nil {
		close(stopRef)
	}
	if refDone != nil {
		select {
		case <-refDone:
		case <-time.After(gammaDisableWaitTimeout):
		}
	}
	if stopHot != nil {
		stopHot()
	}

	c.backendMu.Lock()
	c.backend.Restore()
	c.backendMu.Unlock()

	return cb
}

func (c *gammaController) Active() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

func (c *gammaController) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.Disable()
}
