package main

import (
	"testing"
	"time"
)

// P1: in damage-driven mode a fresh frame reaches the encoder as soon as it
// exists, spaced only by interval/3 — the 70-88% phase gate must not apply.
func TestRawFramePacerDamageDrivenReleasesFreshFramesImmediately(t *testing.T) {
	interval := time.Second / 30 // 33.3 ms; balanced gate would hold ~23-29 ms
	t0 := time.Unix(1_700_000_000, 0)

	balanced := newRawFramePacer(interval)
	balanced.markEmitted(t0)
	early := t0.Add(6 * time.Millisecond)
	if balanced.shouldEmit(early, true) {
		t.Fatal("balanced pacer must hold a fresh frame that early (phase gate)")
	}

	fast := newRawFramePacer(interval)
	fast.damageDriven = true
	fast.markEmitted(t0)
	if fast.shouldEmit(early, true) {
		t.Fatal("damage-driven pacer must still respect the interval/3 floor")
	}
	afterFloor := t0.Add(interval/3 + time.Millisecond)
	if !fast.shouldEmit(afterFloor, true) {
		t.Fatal("damage-driven pacer must release a fresh frame right after interval/3")
	}
	if wait := fast.waitUntilReady(afterFloor); wait != 0 {
		t.Fatalf("waitUntilReady at floor = %s, want 0", wait)
	}
	// Just past a fresh emit it still waits out the floor, never the old gate.
	fast.markEmitted(afterFloor)
	justAfter := afterFloor.Add(2 * time.Millisecond)
	wantWait := interval/3 - 2*time.Millisecond
	if got := fast.waitUntilReady(justAfter); got != wantWait {
		t.Fatalf("waitUntilReady(+2ms) = %s, want %s (interval/3 floor, not the 70%% gate)", got, wantWait)
	}
	if wantWait >= balanced.freshReadyAt().Sub(justAfter) {
		t.Fatal("damage-driven wait must be shorter than the balanced phase gate")
	}
}

// The low-latency capture flag travels as a context value so every backend keeps
// its signature; absent must mean "balanced".
func TestLowLatencyCaptureContextFlag(t *testing.T) {
	ctx := withLowLatencyCapture(t.Context(), false)
	if lowLatencyCaptureRequested(ctx) {
		t.Fatal("disabled flag must not request low-latency capture")
	}
	ctx = withLowLatencyCapture(t.Context(), true)
	if !lowLatencyCaptureRequested(ctx) {
		t.Fatal("enabled flag must request low-latency capture")
	}
	if lowLatencyCaptureRequested(t.Context()) {
		t.Fatal("a plain context must default to balanced capture")
	}
}
