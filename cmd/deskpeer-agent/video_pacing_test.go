package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pion/rtp"
)

// dropTailLink models a bottleneck (home uplink shaper / TURN relay egress)
// draining at rateBps with a FIFO buffer of bufferBytes.
type dropTailLink struct {
	rateBps     float64
	bufferBytes float64
	queued      float64
	last        time.Duration
	sent, lost  int
}

func (l *dropTailLink) offer(at time.Duration, size int) {
	if at > l.last {
		l.queued -= (at - l.last).Seconds() * l.rateBps / 8
		if l.queued < 0 {
			l.queued = 0
		}
		l.last = at
	}
	l.sent++
	if l.queued+float64(size) > l.bufferBytes {
		l.lost++
		return
	}
	l.queued += float64(size)
}

func packetSizesForFrame(frameBytes, mtu int) []int {
	var sizes []int
	for frameBytes > 0 {
		size := min(frameBytes, mtu)
		sizes = append(sizes, size)
		frameBytes -= size
	}
	return sizes
}

// simulateStream sends a CBR stream (keyframe every 2 s, ~10x a P-frame, like
// SVT-AV1/libvpx screen content) through the bottleneck using the production
// pacing schedule; wireOverheadBytes models RTP+SRTP+TURN+UDP+IP headers.
func simulateStream(t *testing.T, targetBps, fps int, relay bool, wireOverheadBytes int, link *dropTailLink) (keyLost, keySent int) {
	t.Helper()
	const mtu = 1200
	interval := time.Second / time.Duration(fps)
	pFrame := targetBps / 8 / fps
	keyFrame := pFrame * 10
	var busyUntil time.Duration
	for frame := 0; frame < fps*6; frame++ {
		isKey := frame%(fps*2) == 0
		size := pFrame
		if isKey {
			size = keyFrame
		}
		sizes := packetSizesForFrame(size, mtu)
		start := max(time.Duration(frame)*interval, busyUntil)
		offsets := rtpFrameSendOffsets(sizes, targetBps, fps, relay)
		lostBefore := link.lost
		for i, packetSize := range sizes {
			link.offer(start+offsets[i], packetSize+wireOverheadBytes)
		}
		if isKey {
			keySent += len(sizes)
			keyLost += link.lost - lostBefore
		}
		busyUntil = start + offsets[len(offsets)-1]
	}
	return keyLost, keySent
}

// Old pacing pushed every frame out within min(frameInterval/2, 10ms) and TURN
// sent 4–8 Mbps raw video into a 4 Mbps server; keyframes lost 42–85% of their
// packets, causing frozen video, PLI storms, and <20 fps.
func TestRTPPacingDeliversKeyframesThroughBottleneck(t *testing.T) {
	for _, tc := range []struct {
		name         string
		targetBps    int
		fps          int
		relay        bool
		overheadByte int
		linkBps      float64
		bufferMs     float64
	}{
		{"p2p 1080p60 12M over 20M uplink", 12_000_000, 60, false, 60, 20_000_000, 50},
		{"turn 1080p30 2.8M over 4M relay", 2_800_000, 30, true, 90, 4_000_000, 50},
		{"turn 1080p30 3.2M max over 4M relay", 3_200_000, 30, true, 90, 4_000_000, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link := &dropTailLink{rateBps: tc.linkBps, bufferBytes: tc.linkBps / 8 * tc.bufferMs / 1000}
			keyLost, keySent := simulateStream(t, tc.targetBps, tc.fps, tc.relay, tc.overheadByte, link)
			if keyLost != 0 {
				t.Fatalf("keyframe packets lost at bottleneck: %d/%d (%.1f%%); total lost %d/%d",
					keyLost, keySent, 100*float64(keyLost)/float64(keySent), link.lost, link.sent)
			}
			if link.lost != 0 {
				t.Fatalf("packets lost at bottleneck: %d/%d", link.lost, link.sent)
			}
		})
	}
}

func TestRTPFrameSendOffsetsBoundsLatency(t *testing.T) {
	// Small frames go out immediately.
	if offsets := rtpFrameSendOffsets([]int{1200, 1200, 800}, 12_000_000, 60, false); offsets[2] != 0 {
		t.Fatalf("small frame offsets = %v, want all zero", offsets)
	}
	// An average 1080p60 P-frame (25 KB at 12 Mbps) finishes well inside one
	// frame interval.
	p := rtpFrameSendOffsets(packetSizesForFrame(25_000, 1200), 12_000_000, 60, false)
	if last := p[len(p)-1]; last <= 0 || last > 10*time.Millisecond {
		t.Fatalf("P-frame send window = %s, want (0, 10ms]", last)
	}
	// A huge keyframe is spread but never beyond the per-fps window cap.
	k := rtpFrameSendOffsets(packetSizesForFrame(2_000_000, 1200), 12_000_000, 60, false)
	if last := k[len(k)-1]; last < 50*time.Millisecond || last > rtpFrameSendWindowCap(60, false) {
		t.Fatalf("keyframe send window = %s, want [50ms, %s]", last, rtpFrameSendWindowCap(60, false))
	}
	if got := rtpFrameSendWindowCap(30, false); got <= rtpFrameSendWindowCap(60, false) || got > 150*time.Millisecond {
		t.Fatalf("30fps window cap = %s, want (%s, 150ms]", got, rtpFrameSendWindowCap(60, false))
	}
	// Relay pacing rate stays tight around targetBps so a 2.8 Mbps TURN stream
	// does not burst at 6 Mbps into a 4 Mbps relay.
	if got := rtpPacingRateBps(2_800_000, true); got >= 4_000_000 {
		t.Fatalf("relay pacing rate for 2.8M = %d, want < 4000000", got)
	}
	// Offsets are monotonic.
	for i := 1; i < len(k); i++ {
		if k[i] < k[i-1] {
			t.Fatalf("offsets not monotonic at %d: %s < %s", i, k[i], k[i-1])
		}
	}
}

func TestWritePacedRTPStopsOnCancel(t *testing.T) {
	packets := make([]*rtp.Packet, 200)
	for i := range packets {
		packets[i] = &rtp.Packet{Payload: make([]byte, 1100)}
	}
	ctx, cancel := context.WithCancel(context.Background())
	written := 0
	err := writePacedRTP(ctx, packets, 1_000_000, 30, true, func(*rtp.Packet) error {
		written++
		if written == 10 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("writePacedRTP err = %v, want context.Canceled", err)
	}
	if written >= len(packets) {
		t.Fatalf("writePacedRTP kept writing after cancel: %d", written)
	}
}
