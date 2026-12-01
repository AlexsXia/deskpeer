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
