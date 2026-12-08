package privacycurtain

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultDisableWaitTimeout = 2 * time.Second
	disableWaitTimeout        = defaultDisableWaitTimeout
)

// winCurtainCore serializes Enable/Disable operations and enforces generation
// invariants for the Windows privacy curtain window loop. It is platform-
// independent so concurrent lifecycle, stale-generation self-destruction, and
// timeout retention invariants are verified with -race on every OS.
type winCurtainCore struct {
	opMu           sync.Mutex
	mu             sync.Mutex
	gen            uint64
	active         atomic.Bool
	stopping       bool
	hwnd           uintptr
	done           chan struct{}
	disableTimeout time.Duration
}

func (c *winCurtainCore) waitTimeout() time.Duration {
	if c.disableTimeout > 0 {
		return c.disableTimeout
	}
	return defaultDisableWaitTimeout
}

// isStaleGen reports whether loopGen no longer matches the current active
// generation or a Disable() is in progress.
func (c *winCurtainCore) isStaleGen(loopGen uint64) bool {
	c.mu.Lock()
	stale := c.gen != loopGen || c.stopping
	c.mu.Unlock()
	return stale
}

// currentGen returns the current generation counter.
func (c *winCurtainCore) currentGen() uint64 {
	c.mu.Lock()
	g := c.gen
	c.mu.Unlock()
	return g
}

// beginEnableLocked prepares a new window-loop generation. Caller MUST hold c.opMu.
// If an active loop is already healthy, alreadyActive is true. If a previous
// loop from a timed-out Disable() is still alive, beginEnableLocked re-signals
// postClose and waits briefly before bumping gen so the old loop self-destructs
// on its own OS thread without sharing mutable state with the new loop.
func (c *winCurtainCore) beginEnableLocked(postClose func(hwnd uintptr)) (alreadyActive bool, myGen uint64, done chan struct{}) {
	c.mu.Lock()
	if c.active.Load() && c.hwnd != 0 && !c.stopping {
		c.mu.Unlock()
		return true, 0, nil
	}
	prevHWND := c.hwnd
	prevDone := c.done
	c.gen++
	c.mu.Unlock()

	if prevDone != nil {
		if prevHWND != 0 && postClose != nil {
			postClose(prevHWND)
		}
		timer := time.NewTimer(c.waitTimeout())
		select {
		case <-prevDone:
			timer.Stop()
		case <-timer.C:
		}
	}

	c.mu.Lock()
	c.gen++
	myGen = c.gen
	c.stopping = false
	done = make(chan struct{})
	c.done = done
	c.hwnd = 0
	c.mu.Unlock()
	return false, myGen, done
}

// commitLoop atomically commits primaryHWND and marks the curtain active only
// if the loop generation is still current and Disable() has not been called.
func (c *winCurtainCore) commitLoop(loopGen uint64, primaryHWND uintptr, done chan struct{}) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != loopGen || c.stopping || c.done != done {
		return false
	}
	c.hwnd = primaryHWND
	c.active.Store(true)
	return true
}

// failEnable clears loop state after a failed Enable() ONLY if done is still
// the current tracked loop, preventing a stale error from clobbering a newer
// generation's hwnd/active state.
func (c *winCurtainCore) failEnable(done chan struct{}) {
	c.mu.Lock()
	if c.done == done {
		c.done = nil
		c.hwnd = 0
		c.active.Store(false)
	}
	c.mu.Unlock()
}

// onLoopExit cleans up core tracking when a window loop exits.
func (c *winCurtainCore) onLoopExit(primaryHWND uintptr, done chan struct{}) {
	c.mu.Lock()
	if c.done == done {
		if primaryHWND == 0 || c.hwnd == primaryHWND {
			c.hwnd = 0
		}
		c.done = nil
		c.stopping = false
		c.active.Store(false)
	} else if primaryHWND != 0 && c.hwnd == primaryHWND {
		c.hwnd = 0
	}
	c.mu.Unlock()
}

// disableLocked bumps gen, signals postClose, and waits for the running loop
// to exit. Caller MUST hold c.opMu. If the wait times out while the loop is
// still alive, c.stopping, c.hwnd, and c.done are preserved (NOT cleared) so
// the loop remains tracked until it self-destructs on its own OS thread.
func (c *winCurtainCore) disableLocked(postClose func(hwnd uintptr)) (timedOut bool) {
	c.mu.Lock()
	c.gen++
	c.stopping = true
	hwnd := c.hwnd
	done := c.done
	c.mu.Unlock()

	if hwnd == 0 && done == nil {
		c.mu.Lock()
		if c.done == nil {
			c.stopping = false
			c.active.Store(false)
		}
		c.mu.Unlock()
		return false
	}
	if hwnd != 0 && postClose != nil {
		postClose(hwnd)
	}
	if done != nil {
		timer := time.NewTimer(c.waitTimeout())
		select {
		case <-done:
			timer.Stop()
		case <-timer.C:
			c.active.Store(false)
			return true
		}
	}
	c.mu.Lock()
	if c.done == done {
		c.done = nil
		c.hwnd = 0
		c.stopping = false
		c.active.Store(false)
	}
	c.mu.Unlock()
	return false
}
