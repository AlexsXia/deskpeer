package main

import (
	"testing"
	"time"

	"github.com/pion/rtp"
)

func packet(sequence uint16) *rtp.Packet {
	return &rtp.Packet{Header: rtp.Header{SequenceNumber: sequence}, Payload: []byte{1}}
}

func TestRTPReordererEmitsOutOfOrderPacketsInSequence(t *testing.T) {
	reorderer := newRTPReorderer()
	if got, gap := reorderer.push(packet(100)); len(got) != 1 || gap {
		t.Fatalf("first push ready=%v gap=%v", len(got), gap)
	}
	if got, _ := reorderer.push(packet(102)); len(got) != 0 {
		t.Fatalf("out-of-order push emitted %d packets", len(got))
	}
	if got, gap := reorderer.push(packet(101)); len(got) != 2 || gap {
		t.Fatalf("contiguous push ready=%d gap=%v", len(got), gap)
	}
}

func TestRTPReordererFlushesGapAndLargeGap(t *testing.T) {
	reorderer := newRTPReorderer()
	_, _ = reorderer.push(packet(10))
	_, _ = reorderer.push(packet(12))
	ready, gap := reorderer.flush()
	if len(ready) != 1 || !gap || ready[0].SequenceNumber != 12 {
		t.Fatalf("flush ready=%v gap=%v", ready, gap)
	}
	ready, gap = reorderer.push(packet(uint16(13 + rtpReorderWindow + 100)))
	if len(ready) != 1 || !gap || ready[0].SequenceNumber != uint16(13+rtpReorderWindow+100) {
		t.Fatalf("large gap ready=%v gap=%v", ready, gap)
	}
}

func TestRTPReordererHandlesSequenceWrapAndDuplicates(t *testing.T) {
	reorderer := newRTPReorderer()
	_, _ = reorderer.push(packet(65534))
	if ready, gap := reorderer.push(packet(0)); len(ready) != 0 || gap {
		t.Fatalf("wrapped packet pending ready=%d gap=%v", len(ready), gap)
	}
	ready, gap := reorderer.push(packet(65535))
	if len(ready) != 2 || gap || ready[0].SequenceNumber != 65535 || ready[1].SequenceNumber != 0 {
		t.Fatalf("wrapped drain ready=%v gap=%v", ready, gap)
	}
	if ready, gap := reorderer.push(packet(65535)); len(ready) != 0 || gap {
		t.Fatalf("duplicate packet ready=%d gap=%v", len(ready), gap)
	}
}

func TestRTPReordererFlushPreservesFuturePacketsAfterGap(t *testing.T) {
	reorderer := newRTPReorderer()
	_, _ = reorderer.push(packet(10))
	_, _ = reorderer.push(packet(12))
	_, _ = reorderer.push(packet(14))

	ready, gap := reorderer.flush()
	if len(ready) != 1 || !gap || ready[0].SequenceNumber != 12 {
		t.Fatalf("flush ready=%v gap=%v, want [12] gap=true", ready, gap)
	}
	if !reorderer.hasPending() {
		t.Fatal("expected future packet 14 to stay buffered after flushing gap")
	}

	ready, gap = reorderer.push(packet(13))
	if len(ready) != 2 || gap || ready[0].SequenceNumber != 13 || ready[1].SequenceNumber != 14 {
		t.Fatalf("push(13) ready=%v gap=%v, want [13 14] gap=false", ready, gap)
	}
}

func TestRTPReordererFlushExpiredOnlyFlushesTimedOutGaps(t *testing.T) {
	reorderer := newRTPReorderer()
	t0 := time.Unix(1_700_000_000, 0)
	_, _ = reorderer.pushAt(packet(10), t0)
	_, _ = reorderer.pushAt(packet(12), t0)
	_, _ = reorderer.pushAt(packet(14), t0.Add(50*time.Millisecond))

	if ready, gap := reorderer.flushExpired(t0.Add(60*time.Millisecond), 70*time.Millisecond); len(ready) != 0 || gap {
		t.Fatalf("premature flushExpired ready=%v gap=%v", ready, gap)
	}
	ready, gap := reorderer.flushExpired(t0.Add(75*time.Millisecond), 70*time.Millisecond)
	if len(ready) != 1 || !gap || ready[0].SequenceNumber != 12 {
		t.Fatalf("flushExpired at 75ms ready=%v gap=%v, want [12] gap=true", ready, gap)
	}
	if !reorderer.hasPending() {
		t.Fatal("expected packet 14 arriving later to stay buffered")
	}
}

func TestRTPReordererNextDeadlineTracksLowestPendingSequence(t *testing.T) {
	reorderer := newRTPReorderer()
	t0 := time.Unix(1_700_000_000, 0)
	timeout := 120 * time.Millisecond
	_, _ = reorderer.pushAt(packet(10), t0)
	// Future packet 14 arrives before packet 12; deadline must follow packet 12
	// because flushNext waits for the lowest pending sequence number.
	_, _ = reorderer.pushAt(packet(14), t0)
	_, _ = reorderer.pushAt(packet(12), t0.Add(50*time.Millisecond))

	deadline, ok := reorderer.nextDeadline(timeout)
	want := t0.Add(50*time.Millisecond + timeout)
	if !ok || !deadline.Equal(want) {
		t.Fatalf("nextDeadline = (%v, %v), want (%v, true)", deadline, ok, want)
	}
}

func TestRTPReordererHoldsHighBitrateWindowUntilNACKArrives(t *testing.T) {
	if rtpReorderWindow != 4096 {
		t.Fatalf("rtpReorderWindow = %d, want 4096", rtpReorderWindow)
	}
	reorderer := newRTPReorderer()
	if ready, gap := reorderer.push(packet(100)); len(ready) != 1 || gap {
		t.Fatalf("initial push ready=%d gap=%v", len(ready), gap)
	}

	// Simulate >50 Mbps stream where 2048 packets arrive while waiting for NACK of seq 101.
	const buffered = 2048
	for i := 0; i < buffered; i++ {
		seq := uint16(102 + i)
		if ready, gap := reorderer.push(packet(seq)); len(ready) != 0 || gap {
			t.Fatalf("push(%d) prematurely flushed ready=%d gap=%v", seq, len(ready), gap)
		}
	}
	if !reorderer.hasPending() {
		t.Fatal("expected pending packets while awaiting NACK")
	}

	ready, gap := reorderer.push(packet(101))
	if gap || len(ready) != buffered+1 {
		t.Fatalf("push(101) ready=%d gap=%v, want %d gap=false", len(ready), gap, buffered+1)
	}
	if ready[0].SequenceNumber != 101 || ready[len(ready)-1].SequenceNumber != uint16(101+buffered) {
		t.Fatalf("drained range = [%d..%d], want [101..%d]", ready[0].SequenceNumber, ready[len(ready)-1].SequenceNumber, 101+buffered)
	}
	if reorderer.hasPending() {
		t.Fatal("expected reorderer to drain completely after NACK recovery")
	}

	// Boundary check: delta == rtpReorderWindow stays buffered; delta == rtpReorderWindow+1 flushes with gap.
	base := uint16(102 + buffered)
	if ready, gap := reorderer.push(packet(base + rtpReorderWindow)); len(ready) != 0 || gap {
		t.Fatalf("push(base+window) ready=%d gap=%v, want buffered", len(ready), gap)
	}
	if ready, gap := reorderer.push(packet(base + rtpReorderWindow + 1)); len(ready) != 1 || !gap {
		t.Fatalf("push(base+window+1) ready=%d gap=%v, want flush with gap", len(ready), gap)
	}
}
