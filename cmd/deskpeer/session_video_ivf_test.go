package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

func TestVideoIVFWriterUsesIVFTimebase(t *testing.T) {
	var buffer bytes.Buffer
	writer, err := newVideoIVFWriter(&buffer, protocol.VideoCodecVP9, 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	header := buffer.Bytes()
	if len(header) < 32 || string(header[8:12]) != "VP90" {
		t.Fatalf("unexpected IVF header: %x", header)
	}
	if got := binary.LittleEndian.Uint32(header[16:20]); got != 90000 {
		t.Fatalf("timebase denominator = %d, want 90000", got)
	}
	if got := binary.LittleEndian.Uint32(header[20:24]); got != 1 {
		t.Fatalf("timebase numerator = %d, want 1", got)
	}
}

func TestVideoIVFWriterPreservesRTPPTS(t *testing.T) {
	var buffer bytes.Buffer
	writer, err := newVideoIVFWriter(&buffer, protocol.VideoCodecVP8, 320, 240)
	if err != nil {
		t.Fatal(err)
	}
	packetizer, err := videostream.NewPacketizer(protocol.VideoCodecVP8, 30)
	if err != nil {
		t.Fatal(err)
	}
	frame := []byte{0x10, 0x00, 0x00, 0x9d, 0x01, 0x2a, 0x40, 0x01}
	for i := 0; i < 2; i++ {
		for _, packet := range packetizer.Packetize(frame) {
			if err := writer.WriteRTP(packet); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	offset := 32
	var pts []uint64
	for i := 0; i < 2; i++ {
		if offset+12 > len(data) {
			t.Fatalf("truncated IVF frame %d", i)
		}
		size := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		pts = append(pts, binary.LittleEndian.Uint64(data[offset+4:offset+12]))
		offset += 12 + size
	}
	if len(pts) != 2 || pts[0] != 0 || pts[1] != 3000 {
		t.Fatalf("IVF PTS = %v, want [0 3000]", pts)
	}
}
