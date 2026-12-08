package audio

import (
	"testing"
	"time"
)

func TestAudioJitterBufferPrefillsOnStartAndUnderrun(t *testing.T) {
	jb := newAudioJitterBuffer()
	t0 := time.Unix(1_700_000_000, 0)
	pkt := func(seq uint32) PCM {
		return PCM{SampleRate: 48000, Channels: 2, Sequence: seq, Data: []byte{byte(seq), 0, 0, 0}}
	}

	// First packet held for 2-packet (40ms) pre-fill.
	if batch := jb.Push(pkt(1), t0); len(batch) != 0 {
		t.Fatalf("first packet emitted immediately (%d), want 0 (prefill)", len(batch))
	}
	if !jb.HasPending() {
		t.Fatal("expected pending prefill packet after first Push")
	}

	// Second packet completes pre-fill and emits both in order.
	batch := jb.Push(pkt(2), t0.Add(20*time.Millisecond))
	if len(batch) != 2 || batch[0].Sequence != 1 || batch[1].Sequence != 2 {
		t.Fatalf("prefill batch = %+v, want [1, 2]", batch)
	}
	if jb.HasPending() {
		t.Fatal("expected no pending packets after prefill flush")
	}

	// Steady-state packet 20ms later passes through immediately.
	steady := jb.Push(pkt(3), t0.Add(40*time.Millisecond))
	if len(steady) != 1 || steady[0].Sequence != 3 {
		t.Fatalf("steady packet = %+v, want [3]", steady)
	}

	// Underrun gap (>= 80ms) re-arms 2-packet pre-fill.
	if batch := jb.Push(pkt(4), t0.Add(150*time.Millisecond)); len(batch) != 0 {
		t.Fatalf("post-underrun packet emitted immediately (%d), want prefill", len(batch))
	}
	batch = jb.Push(pkt(5), t0.Add(170*time.Millisecond))
	if len(batch) != 2 || batch[0].Sequence != 4 || batch[1].Sequence != 5 {
		t.Fatalf("post-underrun batch = %+v, want [4, 5]", batch)
	}

	// Explicit Reset (e.g. SetMuted(true)) drops pending prefill and re-arms buffering.
	if batch := jb.Push(pkt(6), t0.Add(300*time.Millisecond)); len(batch) != 0 {
		t.Fatalf("expected prefill hold after gap, got %d", len(batch))
	}
	jb.Reset()
	if jb.HasPending() {
		t.Fatal("Reset did not clear pending prefill")
	}
	if batch := jb.Push(pkt(7), t0.Add(320*time.Millisecond)); len(batch) != 0 {
		t.Fatalf("post-Reset packet emitted immediately, want prefill hold")
	}
	// Lone packet can be flushed via FlushPending after timeout.
	flushed := jb.FlushPending(t0.Add(380 * time.Millisecond))
	if len(flushed) != 1 || flushed[0].Sequence != 7 {
		t.Fatalf("FlushPending = %+v, want [7]", flushed)
	}
}

func TestDrainPCMQueueClearsStaleBufferedAudio(t *testing.T) {
	q := make(chan PCM, 16)
	for i := 0; i < 10; i++ {
		q <- PCM{SampleRate: 48000, Channels: 2, Sequence: uint32(i), Data: []byte{1, 0, 2, 0}}
	}
	drainPCMQueue(q)
	if len(q) != 0 {
		t.Fatalf("queue still holds %d stale packets after drain", len(q))
	}
}
