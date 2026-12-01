package main

import (
	"testing"
	"time"
)

func TestQueuePointerMoveCoalescesAndCancels(t *testing.T) {
	cs := &controllerSession{
		lastPointerSent: time.Now(),
	}
	cs.queuePointerMove(0.2, 0.3)
	cs.queuePointerMove(0.8, 0.9)

	cs.pointerMu.Lock()
	pending := cs.pendingPointer
	gotX, gotY := cs.pendingPointerX, cs.pendingPointerY
	timerSet := cs.pointerTimer != nil
	cs.pointerMu.Unlock()

	if !pending || gotX != 0.8 || gotY != 0.9 || !timerSet {
		t.Fatalf("coalesced state = pending:%t pos:(%.2f,%.2f) timer:%t", pending, gotX, gotY, timerSet)
	}

	cs.cancelPendingPointerMove()

	cs.pointerMu.Lock()
	pendingAfter := cs.pendingPointer
	timerAfter := cs.pointerTimer
	cs.pointerMu.Unlock()

	if pendingAfter || timerAfter != nil {
		t.Fatalf("expected cancelled pointer move, got pending:%t timer:%v", pendingAfter, timerAfter)
	}
}
