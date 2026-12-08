package videostream

import (
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestPacketizerSequenceAndTimestampSurviveRestarts(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}
	first := packetizer.Packetize(frame)
	if len(first) == 0 {
		t.Fatal("no packets")
	}
	firstSeq := first[0].SequenceNumber
	firstTS := first[0].Timestamp
	packetizer.SetFPS(30)
	second := packetizer.Packetize(frame)
	if len(second) == 0 {
		t.Fatal("no packets after restart")
	}
	if second[0].SequenceNumber != firstSeq+uint16(len(first)) {
		t.Fatalf("sequence restarted: first=%d second=%d", firstSeq, second[0].SequenceNumber)
	}
	if second[0].Timestamp <= firstTS {
		t.Fatalf("timestamp did not advance: first=%d second=%d", firstTS, second[0].Timestamp)
	}
}

func TestPacketizeAtUsesWallClockIntervals(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Unix(1_700_000_000, 0)
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}
	p1 := packetizer.PacketizeAt(frame, t0)
	p2 := packetizer.PacketizeAt(frame, t0.Add(33*time.Millisecond))
	if len(p1) == 0 || len(p2) == 0 {
		t.Fatal("missing packets")
	}
	if diff := p2[0].Timestamp - p1[0].Timestamp; diff != 2970 {
		t.Fatalf("timestamp delta = %d, want 2970 for 33ms elapsed", diff)
	}
}

func TestPacketizeAtMicroBurstsDoNotDriftAheadOfWallClock(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Unix(1_700_000_000, 0)
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}

	// 100 burst frames spread across 50 ms wallclock (0.5 ms apart, all < 2ms).
	// Old code added p.step (1500 ticks) on every frame -> 148,500 ticks (1.65s!).
	// Wallclock-anchored clock must stay monotonic and within ~100 ticks of 4500.
	first := packetizer.PacketizeAt(frame, t0)
	prevTS := first[0].Timestamp
	for i := 1; i < 100; i++ {
		ts := packetizer.PacketizeAt(frame, t0.Add(time.Duration(i)*500*time.Microsecond))[0].Timestamp
		if int32(ts-prevTS) <= 0 {
			t.Fatalf("frame %d timestamp did not advance monotonically: prev=%d cur=%d", i, prevTS, ts)
		}
		prevTS = ts
	}
	finalWall := 50 * time.Millisecond
	final := packetizer.PacketizeAt(frame, t0.Add(finalWall))
	wantTicks := uint32(finalWall * 90000 / time.Second) // 4500
	gotTicks := final[0].Timestamp - first[0].Timestamp
	if gotTicks < wantTicks || gotTicks-wantTicks > 100 {
		t.Fatalf("100 burst frames in 50ms produced %d ticks, want within [%d, %d]", gotTicks, wantTicks, wantTicks+100)
	}

	// Even 100 frames at the exact same timestamp only drift <= 100 ticks and snap back on the next real tick.
	pSame, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	base := pSame.PacketizeAt(frame, t0)[0].Timestamp
	prev := base
	for i := 1; i < 100; i++ {
		cur := pSame.PacketizeAt(frame, t0)[0].Timestamp
		if cur != prev+1 {
			t.Fatalf("same-time burst %d: got %d, want %d", i, cur, prev+1)
		}
		prev = cur
	}
	if prev-base != 99 {
		t.Fatalf("same-time burst drift = %d, want 99", prev-base)
	}
	recovered := pSame.PacketizeAt(frame, t0.Add(50*time.Millisecond))[0].Timestamp
	if recovered-base != 4500 {
		t.Fatalf("post-burst recovery timestamp delta = %d, want exact 4500", recovered-base)
	}
}

func TestPacketizeAtCapsIdleJumpAndPreservesMonotonicity(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Unix(1_700_000_000, 0)
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}

	p0 := packetizer.PacketizeAt(frame, t0)[0].Timestamp
	// 5s idle gap must cap at 90000 ticks (1s) and re-anchor baseTime.
	p1 := packetizer.PacketizeAt(frame, t0.Add(5*time.Second))[0].Timestamp
	if p1-p0 != 90000 {
		t.Fatalf("5s idle jump delta = %d, want 90000", p1-p0)
	}
	// Next frame 20ms later must advance by 1800 ticks (not 4s catch-up!).
	p2 := packetizer.PacketizeAt(frame, t0.Add(5*time.Second+20*time.Millisecond))[0].Timestamp
	if p2-p1 != 1800 {
		t.Fatalf("post-idle 20ms delta = %d, want 1800", p2-p1)
	}
}

func TestPacketizerAttachesZeroPlayoutDelayExtensionWhenConfigured(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}

	// Default (extID=0): no header extension attached.
	noExt := packetizer.Packetize(frame)
	if len(noExt) == 0 || noExt[0].Extension {
		t.Fatalf("expected no extension by default, got Extension=%v", len(noExt) > 0 && noExt[0].Extension)
	}

	// Configured extID=5: attaches 3-byte zero playout-delay (min=0, max=0).
	packetizer.SetPlayoutDelayExtID(5)
	withExt := packetizer.Packetize(frame)
	if len(withExt) == 0 {
		t.Fatal("missing packets")
	}
	ext := withExt[0].Header.GetExtension(5)
	if len(ext) != 3 || ext[0] != 0 || ext[1] != 0 || ext[2] != 0 {
		t.Fatalf("playout-delay extension = %x, want 000000", ext)
	}
}

func TestPacketizeAtZeroTimeAdvancesTimestampOnlyForNonEmptyFrames(t *testing.T) {
	packetizer, err := NewPacketizer(protocol.VideoCodecVP8, 60)
	if err != nil {
		t.Fatal(err)
	}
	frame := []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01}

	// Empty frame must not advance timestamp.
	empty := packetizer.PacketizeAt(nil, time.Time{})
	if len(empty) != 0 {
		t.Fatalf("expected 0 packets for empty frame, got %d", len(empty))
	}
	first := packetizer.PacketizeAt(frame, time.Time{})
	if len(first) == 0 {
		t.Fatal("missing first packet")
	}
	if first[0].Timestamp != 0 {
		t.Fatalf("empty frame unexpectedly advanced timestamp to %d", first[0].Timestamp)
	}
	// Non-empty frame with zero time must advance timestamp by p.step (1500 at 60fps).
	second := packetizer.PacketizeAt(frame, time.Time{})
	if len(second) == 0 {
		t.Fatal("missing second packet")
	}
	if diff := second[0].Timestamp - first[0].Timestamp; diff != 1500 {
		t.Fatalf("zero-time non-empty frame delta = %d, want 1500", diff)
	}
}

func TestRTPMTUFitsIPv6MinimumMTUWithExtensionsAndOverhead(t *testing.T) {
	if RTPMTU != 1160 {
		t.Fatalf("RTPMTU = %d, want 1160", RTPMTU)
	}
	packetizer, err := NewPacketizer(protocol.VideoCodecVP9, 60)
	if err != nil {
		t.Fatal(err)
	}
	packetizer.SetPlayoutDelayExtID(5)
	largeFrame := make([]byte, 4096)
	copy(largeFrame, []byte{0x82, 0x49, 0x83, 0x42, 0x00, 0x01})
	pkts := packetizer.Packetize(largeFrame)
	if len(pkts) < 3 {
		t.Fatalf("expected multi-packet frame, got %d packets", len(pkts))
	}
	// SRTP auth tag (10..16B) + TURN ChannelData (4B) + UDP (8B) + IPv6 (40B) = 68B worst-case.
	const worstCaseWireOverhead = 16 + 4 + 8 + 40
	for i, pkt := range pkts {
		wireSize := pkt.MarshalSize() + worstCaseWireOverhead
		if wireSize > 1280 {
			t.Fatalf("packet %d wireSize = %d bytes (marshal=%d + overhead=%d) exceeds 1280-byte IPv6 minimum MTU",
				i, wireSize, pkt.MarshalSize(), worstCaseWireOverhead)
		}
	}
}
