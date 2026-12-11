package main

import (
	"testing"
	"time"
)

// The low-latency preset must shrink the healthy-P2P reorder wait without ever
// weakening the jitter protection that fixed the 0-1 fps field regression
// (34.3 ms RTT + 39.26 ms jitter used to be cut below 108.6 ms).
func TestReorderTimeoutLowLatencyShrinksHealthyPathButKeepsJitterGuard(t *testing.T) {
	// Healthy direct path: 14 ms RTT, no jitter. Balanced waits ~68 ms today;
	// low latency must land near 1.2*RTT plus the small floor.
	healthy := 14 * time.Millisecond
	balanced := videoReorderTimeoutForNetworkMode(false, false, healthy, 0)
	fast := videoReorderTimeoutForNetworkMode(false, true, healthy, 0)
	if fast >= balanced {
		t.Fatalf("low latency (%s) must be shorter than balanced (%s) on a healthy path", fast, balanced)
	}
	if fast > 25*time.Millisecond {
		t.Fatalf("low-latency timeout on 14ms RTT = %s, want <= 25ms", fast)
	}
	if balanced < 60*time.Millisecond {
		t.Fatalf("balanced timeout changed unexpectedly: %s", balanced)
	}

	// Field regression guard: heavy jitter must stay well above the 108.6 ms that
	// once discarded NACK recoveries, in BOTH modes.
	const dangerous = 108_600 * time.Microsecond
	for _, lowLatency := range []bool{false, true} {
		got := videoReorderTimeoutForNetworkMode(false, lowLatency, 34_300*time.Microsecond, 39_260*time.Microsecond)
		if got <= dangerous {
			t.Fatalf("lowLatency=%v (rtt=34.3ms, jitter=39.26ms) = %s, must stay above %s to keep NACK recovery", lowLatency, got, dangerous)
		}
	}

	// Relay behavior is untouched by the preset: it is already dominated by the
	// 350-400 ms ceiling and narrow TURN paths must not be shortened.
	if got, want := videoReorderTimeoutForNetworkMode(true, true, 110*time.Millisecond, 50*time.Millisecond), videoReorderTimeoutForNetworkMode(true, false, 110*time.Millisecond, 50*time.Millisecond); got != want {
		t.Fatalf("relay timeout must ignore the low-latency preset: got %s, want %s", got, want)
	}
}

// The 140 ms WAN cold-start floor protects Frame 0; the preset must never cut it.
func TestReorderTimeoutColdStartFloorSurvivesLowLatency(t *testing.T) {
	const floor = 140 * time.Millisecond
	if got := videoReorderTimeoutForPathMode(false, true, true, true, 5*time.Millisecond, 0); got != floor {
		t.Fatalf("cold-start floor under low latency = %s, want %s", got, floor)
	}
	// Once the first frame is on screen, the preset applies.
	if got := videoReorderTimeoutForPathMode(false, true, false, true, 14*time.Millisecond, 0); got > 25*time.Millisecond {
		t.Fatalf("post-cold-start low-latency timeout = %s, want <= 25ms", got)
	}
	// Default mode is byte-for-byte the old behavior.
	if got := videoReorderTimeoutForPathColdStart(false, true, false, 5*time.Millisecond, 0); got != 50*time.Millisecond {
		t.Fatalf("balanced post-cold-start timeout = %s, want 50ms", got)
	}
}

// P3: only the low-latency preset may present a depth-2 queue at half an
// interval; the default keeps waiting for the 75% burst pace.
func TestPlayoutHalfIntervalPresentIsOptIn(t *testing.T) {
	frame := func(tag byte) *decodedVideoFrame { return &decodedVideoFrame{buffer: []byte{tag}} }
	interval := playoutFrameInterval(60)
	t0 := time.Unix(1_700_000_000, 0)

	setup := func(lowLatency bool) *videoPlayoutPacer {
		p := &videoPlayoutPacer{lowLatency: lowLatency}
		p.push(frame(1))
		p.pop(t0) // establishes lastPresentedAt = t0
		p.push(frame(2))
		p.push(frame(3)) // depth 2
		return p
	}

	half := t0.Add(interval/2 + time.Millisecond)
	if ready, wait := setup(true).nextAction(half, 60, false); !ready || wait != 0 {
		t.Fatalf("low-latency depth-2 at half interval = (ready=%v, wait=%s), want immediate present", ready, wait)
	}
	if ready, wait := setup(false).nextAction(half, 60, false); ready || wait <= 0 {
		t.Fatalf("default depth-2 at half interval = (ready=%v, wait=%s), want to keep pacing", ready, wait)
	}
	// The half-interval shortcut must not fire while the UI still holds a pending
	// frame: the pacer must not clobber it. A positive pacing wait is the correct
	// answer; what must never happen is an immediate present at half interval.
	if ready, wait := setup(true).nextAction(t0.Add(interval/2+time.Millisecond), 60, true); ready {
		t.Fatalf("low-latency with pending frame became immediately ready (wait=%s); it must not clobber pending", wait)
	}
}
