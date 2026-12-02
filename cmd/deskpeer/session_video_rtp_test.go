package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/rtp"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestParseY4MHeader(t *testing.T) {
	width, height, err := parseY4MHeader("YUV4MPEG2 W1920 H1080 F60:1 Ip A1:1 C420mpeg2 XYSCSS=420MPEG2\n")
	if err != nil {
		t.Fatal(err)
	}
	if width != 1920 || height != 1080 {
		t.Fatalf("size = %dx%d", width, height)
	}
}

func TestReadY4MFramesQueuesNV12Frame(t *testing.T) {
	cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 1), videoFree: make(chan []byte, 3)}
	var data bytes.Buffer
	data.WriteString("YUV4MPEG2 W2 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write([]byte{16, 32, 64, 128, 90, 210})
	if err := cs.readY4MFrames(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	frame := <-cs.videoFrames
	if frame.image.Width != 2 || frame.image.Height != 2 || frame.image.Format != ui.NV12 {
		t.Fatalf("frame = %#v", frame)
	}
	if len(frame.image.Planes[0]) != 4 || len(frame.image.Planes[1]) != 2 || len(frame.image.Planes[2]) != 0 {
		t.Fatalf("planes = %d/%d/%d", len(frame.image.Planes[0]), len(frame.image.Planes[1]), len(frame.image.Planes[2]))
	}
	if frame.image.Planes[1][0] != 90 || frame.image.Planes[1][1] != 210 {
		t.Fatalf("NV12 chroma = %v, want [90 210]", frame.image.Planes[1])
	}
	if frame.image.Strides != [3]int{2, 2, 0} {
		t.Fatalf("strides = %v, want [2 2 0]", frame.image.Strides)
	}
}

func TestReadY4MFramesAcceptsResolutionChanges(t *testing.T) {
	cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 2), videoFree: make(chan []byte, 3)}
	var data bytes.Buffer
	data.WriteString("YUV4MPEG2 W2 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write([]byte{16, 32, 64, 128, 128, 128})
	data.WriteString("YUV4MPEG2 W4 H2 F30:1 Ip A1:1 C420mpeg2\nFRAME\n")
	data.Write(make([]byte, 4*2+2*(2*1)))
	if err := cs.readY4MFrames(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	first := <-cs.videoFrames
	second := <-cs.videoFrames
	if first.image.Width != 2 || first.image.Height != 2 {
		t.Fatalf("first frame = %dx%d", first.image.Width, first.image.Height)
	}
	if second.image.Width != 4 || second.image.Height != 2 {
		t.Fatalf("second frame = %dx%d", second.image.Width, second.image.Height)
	}
}

func TestParseY4MHeaderRejectsOversizedFrames(t *testing.T) {
	for _, header := range []string{
		"YUV4MPEG2 W8193 H1080 F60:1 C420mpeg2",
		"YUV4MPEG2 W8000 H6000 F30:1 C420mpeg2",
	} {
		if _, _, err := parseY4MHeader(header); err == nil {
			t.Fatalf("parseY4MHeader(%q) accepted an oversized frame", header)
		}
	}
}

func TestRTPFrameAssemblerKeepsKeyframeAfterGapAtFrameBoundary(t *testing.T) {
	t.Run("vp8", func(t *testing.T) {
		assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
		var emitted [][]*rtp.Packet
		write := func(pkts []*rtp.Packet) error {
			cp := append([]*rtp.Packet(nil), pkts...)
			emitted = append(emitted, cp)
			return nil
		}

		// Trailing packet of broken P-frame is dropped until marker, then
		// an immediately following keyframe (S=1, P-bit=0) at batch[0] of a gap
		// must NOT be discarded.
		contP := &rtp.Packet{Header: rtp.Header{SequenceNumber: 10, Marker: true}, Payload: []byte{0x00, 0x01}}
		keyStart := &rtp.Packet{Header: rtp.Header{SequenceNumber: 11, Marker: false}, Payload: []byte{0x10, 0x00}}
		keyEnd := &rtp.Packet{Header: rtp.Header{SequenceNumber: 12, Marker: true}, Payload: []byte{0x00, 0x02}}

		if !assembler.pushBatch([]*rtp.Packet{contP}, true, write) {
			t.Fatal("pushBatch(contP) returned false")
		}
		if len(emitted) != 0 {
			t.Fatalf("continuation fragment should not emit, got %d", len(emitted))
		}
		if !assembler.pushBatch([]*rtp.Packet{keyStart, keyEnd}, true, write) {
			t.Fatal("pushBatch(keyframe) returned false")
		}
		if len(emitted) != 1 || len(emitted[0]) != 2 || emitted[0][0].SequenceNumber != 11 {
			t.Fatalf("expected keyframe starting after gap to emit, got %+v", emitted)
		}
	})

	t.Run("vp9", func(t *testing.T) {
		assembler := newRTPFrameAssembler(protocol.VideoCodecVP9)
		var emitted [][]*rtp.Packet
		write := func(pkts []*rtp.Packet) error {
			cp := append([]*rtp.Packet(nil), pkts...)
			emitted = append(emitted, cp)
			return nil
		}

		// VP9 descriptor: B=1, P=0 -> keyframe start (0x08), B=0 -> continuation (0x00).
		midFrag := &rtp.Packet{Header: rtp.Header{SequenceNumber: 20, Marker: false}, Payload: []byte{0x00, 0xaa}}
		keyPkt := &rtp.Packet{Header: rtp.Header{SequenceNumber: 22, Marker: true}, Payload: []byte{0x08, 0xbb}}

		if !assembler.pushBatch([]*rtp.Packet{midFrag}, true, write) {
			t.Fatal("pushBatch(midFrag) returned false")
		}
		if !assembler.pushBatch([]*rtp.Packet{keyPkt}, true, write) {
			t.Fatal("pushBatch(keyPkt) returned false")
		}
		if len(emitted) != 1 || len(emitted[0]) != 1 || emitted[0][0].SequenceNumber != 22 {
			t.Fatalf("expected single-packet VP9 keyframe after gap, got %+v", emitted)
		}
	})
}

func TestRTPFrameAssemblerDropsInitialPartialAndDeltaFrames(t *testing.T) {
	assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
	var emitted [][]*rtp.Packet
	write := func(pkts []*rtp.Packet) error {
		emitted = append(emitted, append([]*rtp.Packet(nil), pkts...))
		return nil
	}

	// Mid-frame continuation fragment followed by a complete P-frame must be dropped
	// until the first complete keyframe arrives.
	frag := &rtp.Packet{Header: rtp.Header{SequenceNumber: 1, Marker: true}, Payload: []byte{0x00, 0x01}}
	pFrame := &rtp.Packet{Header: rtp.Header{SequenceNumber: 2, Marker: true}, Payload: []byte{0x10, 0x01}}
	keyFrame := &rtp.Packet{Header: rtp.Header{SequenceNumber: 3, Marker: true}, Payload: []byte{0x10, 0x00}}

	if !assembler.pushBatch([]*rtp.Packet{frag, pFrame}, false, write) {
		t.Fatal("pushBatch returned false")
	}
	if len(emitted) != 0 {
		t.Fatalf("expected initial partial/P frames dropped, got %d", len(emitted))
	}
	if !assembler.pushBatch([]*rtp.Packet{keyFrame}, false, write) {
		t.Fatal("pushBatch(keyFrame) returned false")
	}
	if len(emitted) != 1 || emitted[0][0].SequenceNumber != 3 {
		t.Fatalf("expected first keyframe emitted, got %+v", emitted)
	}
}

func TestRTPFrameAssemblerDiscardsTruncatedPriorFrameOnTimestampChange(t *testing.T) {
	assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
	var emitted [][]*rtp.Packet
	write := func(pkts []*rtp.Packet) error {
		emitted = append(emitted, append([]*rtp.Packet(nil), pkts...))
		return nil
	}

	// First establish baseline keyframe, then feed truncated frame without Marker.
	initKey := &rtp.Packet{Header: rtp.Header{SequenceNumber: 1, Timestamp: 1000, Marker: true}, Payload: []byte{0x10, 0x00}}
	truncatedStart := &rtp.Packet{Header: rtp.Header{SequenceNumber: 2, Timestamp: 2000, Marker: false}, Payload: []byte{0x10, 0x01}}
	nextKeyframe := &rtp.Packet{Header: rtp.Header{SequenceNumber: 3, Timestamp: 3000, Marker: true}, Payload: []byte{0x10, 0x00}}
	if !assembler.pushBatch([]*rtp.Packet{initKey, truncatedStart, nextKeyframe}, false, write) {
		t.Fatal("pushBatch returned false")
	}
	if len(emitted) != 2 || len(emitted[1]) != 1 || emitted[1][0].SequenceNumber != 3 {
		t.Fatalf("expected truncated frame discarded and keyframe emitted cleanly, got %+v", emitted)
	}
}

func TestComputeStreamFPSNormalizesElapsedWindow(t *testing.T) {
	if got := computeStreamFPS(60, time.Second); got != 60 {
		t.Fatalf("computeStreamFPS(60, 1s) = %d, want 60", got)
	}
	if got := computeStreamFPS(81, 1350*time.Millisecond); got != 60 {
		t.Fatalf("computeStreamFPS(81, 1.35s) = %d, want 60", got)
	}
	if got := computeStreamFPS(0, time.Second); got != 0 {
		t.Fatalf("computeStreamFPS(0, 1s) = %d, want 0", got)
	}
	if got := computeStreamFPS(10, 0); got != 0 {
		t.Fatalf("computeStreamFPS(10, 0s) = %d, want 0", got)
	}
}

func TestVideoReorderTimeoutP2PAndRelay(t *testing.T) {
	if got := videoReorderTimeout(false); got != 100*time.Millisecond {
		t.Fatalf("videoReorderTimeout(false) = %s, want 100ms", got)
	}
	if got := videoReorderTimeout(true); got != 180*time.Millisecond {
		t.Fatalf("videoReorderTimeout(true) = %s, want 180ms", got)
	}
}

func TestRTPFrameAssemblerAV1MultiOBUAndMidBatchGap(t *testing.T) {
	t.Run("av1_multi_obu_same_timestamp_kept", func(t *testing.T) {
		assembler := newRTPFrameAssembler(protocol.VideoCodecAV1)
		var emitted [][]*rtp.Packet
		write := func(pkts []*rtp.Packet) error {
			emitted = append(emitted, append([]*rtp.Packet(nil), pkts...))
			return nil
		}
		// AV1 aggregation header: N=1 (0x08), Z=0 (new OBU start), W=1 -> 0x18; second packet Z=0 (0x10) same Timestamp.
		p1 := &rtp.Packet{Header: rtp.Header{SequenceNumber: 100, Timestamp: 9000, Marker: false}, Payload: []byte{0x18, 0x0a, 0x01}}
		p2 := &rtp.Packet{Header: rtp.Header{SequenceNumber: 101, Timestamp: 9000, Marker: true}, Payload: []byte{0x10, 0x32, 0x02}}
		if !assembler.pushBatch([]*rtp.Packet{p1, p2}, false, write) {
			t.Fatal("pushBatch failed")
		}
		if len(emitted) != 1 || len(emitted[0]) != 2 {
			t.Fatalf("AV1 multi-OBU frame should emit as 2 packets, got %+v", emitted)
		}
	})

	t.Run("mid_batch_seq_gap_discards_corrupt_frame", func(t *testing.T) {
		assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
		var emitted [][]*rtp.Packet
		write := func(pkts []*rtp.Packet) error {
			emitted = append(emitted, append([]*rtp.Packet(nil), pkts...))
			return nil
		}
		keyStart := &rtp.Packet{Header: rtp.Header{SequenceNumber: 101, Timestamp: 1000, Marker: false}, Payload: []byte{0x10, 0x00}}
		keyTailAfterGap := &rtp.Packet{Header: rtp.Header{SequenceNumber: 103, Timestamp: 1000, Marker: true}, Payload: []byte{0x00, 0x02}}
		if !assembler.pushBatch([]*rtp.Packet{keyStart, keyTailAfterGap}, false, write) {
			t.Fatal("pushBatch failed")
		}
		if len(emitted) != 0 {
			t.Fatalf("mid-batch seq gap should drop corrupt frame, got %+v", emitted)
		}
	})
}
