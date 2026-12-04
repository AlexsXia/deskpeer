package main

import (
	"math"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func TestMeasurePacketFPS(t *testing.T) {
	start := time.Now()
	last := start.Add(2 * time.Second).UnixNano()
	if got := measurePacketFPS(61, start.UnixNano(), last); math.Abs(got-30) > 0.001 {
		t.Fatalf("measured fps = %.3f, want 30", got)
	}
	if got := measurePacketFPS(1, start.UnixNano(), last); got != 0 {
		t.Fatalf("single-frame fps = %.3f, want 0", got)
	}
	if got := measurePacketFPS(10, 0, last); got != 0 {
		t.Fatalf("missing-start fps = %.3f, want 0", got)
	}
}

func TestRemoteICEBufferQueuesBeforeAnswerAndFlushesIPv6First(t *testing.T) {
	var applied []webrtc.ICECandidateInit
	apply := func(init webrtc.ICECandidateInit) error {
		applied = append(applied, init)
		return nil
	}

	var buf remoteICEBuffer
	v4 := protocol.ICEPayload{Candidate: "candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host", SDPMid: "0"}
	v6 := protocol.ICEPayload{Candidate: "candidate:2 1 udp 2122194687 240e:3b0:1234::1 50001 typ host", SDPMid: "0"}
	srflx := protocol.ICEPayload{Candidate: "candidate:3 1 udp 1686052607 14.216.58.66 50002 typ srflx", SDPMid: "0"}

	if err := buf.add(v4, apply); err != nil {
		t.Fatal(err)
	}
	if err := buf.add(v6, apply); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("expected candidates buffered before SetAnswer, got %d", len(applied))
	}

	buf.markReady(apply)
	if len(applied) != 2 {
		t.Fatalf("replayed len = %d, want 2", len(applied))
	}
	if !session.IsGlobalIPv6CandidateSDP(applied[0].Candidate) || session.IsGlobalIPv6CandidateSDP(applied[1].Candidate) {
		t.Fatalf("expected global IPv6 replayed first, got: %+v", applied)
	}

	if err := buf.add(srflx, apply); err != nil {
		t.Fatal(err)
	}
	if len(applied) != 3 {
		t.Fatalf("expected post-answer candidate applied immediately, len=%d", len(applied))
	}
}
