package h264stream

import (
	"bytes"
	"io"
	"testing"
)

func TestAccessUnitReaderGroupsParameterSetsAndSlices(t *testing.T) {
	stream := []byte{
		0, 0, 0, 1, 0x67, 0x42, 0x00, 0x1f,
		0, 0, 1, 0x68, 0xce, 0x3c, 0x80,
		0, 0, 1, 0x65, 0x80, 0x01,
		0, 0, 1, 0x41, 0x80, 0x02,
		0, 0, 1, 0x41, 0x80, 0x03,
	}
	reader := NewAccessUnitReader(bytes.NewReader(stream))
	first, err := reader.ReadAccessUnit()
	if err != nil {
		t.Fatal(err)
	}
	if got := countNALTypes(first); got[7] != 1 || got[8] != 1 || got[5] != 1 {
		t.Fatalf("first access unit NAL types = %#v", got)
	}
	second, err := reader.ReadAccessUnit()
	if err != nil {
		t.Fatal(err)
	}
	if got := countNALTypes(second); got[1] != 1 || len(got) != 1 {
		t.Fatalf("second access unit NAL types = %#v", got)
	}
	third, err := reader.ReadAccessUnit()
	if err != nil {
		t.Fatal(err)
	}
	if got := countNALTypes(third); got[1] != 1 {
		t.Fatalf("third access unit NAL types = %#v", got)
	}
	if _, err := reader.ReadAccessUnit(); err != io.EOF {
		t.Fatalf("end error = %v", err)
	}
}

func TestPacketizerSetsMarkerAndAdvancesTimestamp(t *testing.T) {
	packetizer := NewPacketizer(30)
	au := []byte{0, 0, 0, 1, 0x65, 0x80, 0x01, 0x02, 0x03}
	first := packetizer.Packetize(au)
	if len(first) == 0 || !first[len(first)-1].Header.Marker {
		t.Fatalf("first packet group = %#v", first)
	}
	firstTimestamp := first[0].Timestamp
	second := packetizer.Packetize(au)
	if len(second) == 0 {
		t.Fatal("second packet group is empty")
	}
	if second[0].Timestamp != firstTimestamp+3000 {
		t.Fatalf("timestamps = %d then %d", firstTimestamp, second[0].Timestamp)
	}
	if second[0].SequenceNumber != first[len(first)-1].SequenceNumber+1 {
		t.Fatalf("sequence = %d after %d", second[0].SequenceNumber, first[len(first)-1].SequenceNumber)
	}
}

func countNALTypes(au []byte) map[byte]int {
	out := map[byte]int{}
	for i := 0; i+3 < len(au); {
		if au[i] == 0 && au[i+1] == 0 && au[i+2] == 1 {
			i += 3
		} else if i+4 < len(au) && au[i] == 0 && au[i+1] == 0 && au[i+2] == 0 && au[i+3] == 1 {
			i += 4
		} else {
			i++
			continue
		}
		if i < len(au) {
			out[au[i]&0x1f]++
		}
	}
	return out
}
