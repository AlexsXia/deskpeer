package videostream

import (
	"testing"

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
