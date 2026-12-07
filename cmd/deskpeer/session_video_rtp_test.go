package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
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
	// Low/unknown RTT keeps the baseline 100ms P2P / 180ms relay floors.
	if got := videoReorderTimeoutForRTT(false, 0); got != 100*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(false, 0) = %s, want 100ms", got)
	}
	if got := videoReorderTimeoutForRTT(false, 10*time.Millisecond); got != 100*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(false, 10ms) = %s, want 100ms", got)
	}
	// Higher WAN P2P RTT (e.g. 80ms) expands enough for 1st-attempt NACK recovery (>120ms).
	if got := videoReorderTimeoutForRTT(false, 80*time.Millisecond); got != 165*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(false, 80ms) = %s, want 165ms", got)
	}
	// Extreme RTT stays capped so frozen streams do not stall indefinitely.
	if got := videoReorderTimeoutForRTT(false, 500*time.Millisecond); got != 260*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(false, 500ms) = %s, want 260ms", got)
	}
	// High-RTT relay (e.g. 110ms TURN) expands enough for a 2nd NACK attempt.
	if got := videoReorderTimeoutForRTT(true, 110*time.Millisecond); got != 270*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(true, 110ms) = %s, want 270ms", got)
	}
	if got := videoReorderTimeoutForRTT(true, 500*time.Millisecond); got != 350*time.Millisecond {
		t.Fatalf("videoReorderTimeoutForRTT(true, 500ms) = %s, want 350ms", got)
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

func TestRTPFrameAssemblerAV1RecoversOnFragmentedFrameHeaderKeyframe(t *testing.T) {
	// AV1 aggregation header bits: Z(0x80), Y(0x40), W(0x30), N(0x08).
	// Keyframe OBU_FRAME (type=6 => 0x30, uncompressed first byte 0x10 => frame_type=KEY_FRAME).
	fragKeyStart := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 20, Timestamp: 18000, Marker: false},
		Payload: []byte{0x50, 0x30, 0x10, 0xaa, 0xbb},
	}
	fragKeyEnd := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 21, Timestamp: 18000, Marker: true},
		Payload: []byte{0x90, 0xcc, 0xdd},
	}

	// Before any initial sequence header keyframe is seen, a fragmented OBU_FRAME keyframe without N=1 must be dropped.
	fresh := newRTPFrameAssembler(protocol.VideoCodecAV1)
	var freshEmitted [][]*rtp.Packet
	if !fresh.pushBatch([]*rtp.Packet{fragKeyStart, fragKeyEnd}, false, func(pkts []*rtp.Packet) error {
		freshEmitted = append(freshEmitted, append([]*rtp.Packet(nil), pkts...))
		return nil
	}) {
		t.Fatal("fresh pushBatch returned false")
	}
	if len(freshEmitted) != 0 {
		t.Fatalf("expected fragmented OBU_FRAME without sequence header dropped initially, got %+v", freshEmitted)
	}

	// After initial sequence-header keyframe and a packet gap, inter P-frames stay dropped,
	// while a fragmented OBU_FRAME keyframe (including with obu_has_size_field=1) recovers.
	recovered := newRTPFrameAssembler(protocol.VideoCodecAV1)
	var emitted [][]*rtp.Packet
	write := func(pkts []*rtp.Packet) error {
		emitted = append(emitted, append([]*rtp.Packet(nil), pkts...))
		return nil
	}
	initSeqKey := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 1, Timestamp: 9000, Marker: true},
		Payload: []byte{0x18, 0x0a, 0x01, 0x30, 0x10},
	}
	if !recovered.pushBatch([]*rtp.Packet{initSeqKey}, false, write) {
		t.Fatal("initSeqKey pushBatch failed")
	}
	if recovered.waitingForKeyframe() {
		t.Fatal("assembler still waiting for keyframe after initSeqKey")
	}

	fragPStart := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 10, Timestamp: 12000, Marker: false},
		Payload: []byte{0x50, 0x30, 0x30, 0x01},
	}
	fragPEnd := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 11, Timestamp: 12000, Marker: true},
		Payload: []byte{0x90, 0x02},
	}
	if !recovered.pushBatch([]*rtp.Packet{fragPStart, fragPEnd}, true, write) {
		t.Fatal("fragP pushBatch failed")
	}
	if len(emitted) != 1 || !recovered.waitingForKeyframe() {
		t.Fatalf("expected gap P-frame dropped and waitingForKeyframe=true, emitted=%d waiting=%v", len(emitted), recovered.waitingForKeyframe())
	}

	if !recovered.pushBatch([]*rtp.Packet{fragKeyStart, fragKeyEnd}, false, write) {
		t.Fatal("fragKey pushBatch failed")
	}
	if len(emitted) != 2 || recovered.waitingForKeyframe() {
		t.Fatalf("expected fragmented OBU_FRAME keyframe recovery, emitted=%d waiting=%v", len(emitted), recovered.waitingForKeyframe())
	}

	// Also verify OBU_FRAME with has_size_field=1 (0x32 + LEB128 size 3 + 0x10).
	if !recovered.pushBatch([]*rtp.Packet{fragPStart, fragPEnd}, true, write) {
		t.Fatal("second gap pushBatch failed")
	}
	sizedKeyStart := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 30, Timestamp: 27000, Marker: false},
		Payload: []byte{0x50, 0x32, 0x03, 0x10, 0xaa},
	}
	sizedKeyEnd := &rtp.Packet{
		Header:  rtp.Header{SequenceNumber: 31, Timestamp: 27000, Marker: true},
		Payload: []byte{0x90, 0xbb},
	}
	if !recovered.pushBatch([]*rtp.Packet{sizedKeyStart, sizedKeyEnd}, false, write) {
		t.Fatal("sizedKey pushBatch failed")
	}
	if len(emitted) != 3 || recovered.waitingForKeyframe() {
		t.Fatalf("expected sized OBU_FRAME keyframe recovery, emitted=%d waiting=%v", len(emitted), recovered.waitingForKeyframe())
	}
}

func TestRTPFrameAssemblerWaitingForKeyframeOnGapAndTruncation(t *testing.T) {
	assembler := newRTPFrameAssembler(protocol.VideoCodecVP8)
	write := func([]*rtp.Packet) error { return nil }

	key := func(seq uint16, ts uint32) *rtp.Packet {
		return &rtp.Packet{Header: rtp.Header{SequenceNumber: seq, Timestamp: ts, Marker: true}, Payload: []byte{0x10, 0x00}}
	}
	pStart := func(seq uint16, ts uint32, marker bool) *rtp.Packet {
		return &rtp.Packet{Header: rtp.Header{SequenceNumber: seq, Timestamp: ts, Marker: marker}, Payload: []byte{0x10, 0x01}}
	}

	if !assembler.pushBatch([]*rtp.Packet{key(1, 1000)}, false, write) || assembler.waitingForKeyframe() {
		t.Fatal("expected assembler active after initial keyframe")
	}

	// 1. Truncated prior frame followed by new timestamp P-frame transitions waitingForKeyframe -> true.
	if !assembler.pushBatch([]*rtp.Packet{pStart(2, 2000, false), pStart(3, 3000, true)}, false, write) {
		t.Fatal("truncation pushBatch failed")
	}
	if !assembler.waitingForKeyframe() {
		t.Fatal("expected waitingForKeyframe=true after truncated frame")
	}

	// Recover with keyframe, then trigger midBatchGap.
	if !assembler.pushBatch([]*rtp.Packet{key(4, 4000)}, false, write) || assembler.waitingForKeyframe() {
		t.Fatal("expected recovery on key(4)")
	}
	if !assembler.pushBatch([]*rtp.Packet{pStart(5, 5000, true), pStart(7, 6000, true)}, false, write) {
		t.Fatal("midBatchGap pushBatch failed")
	}
	if !assembler.waitingForKeyframe() {
		t.Fatal("expected waitingForKeyframe=true after midBatchGap")
	}

	// Recover with keyframe, then trigger explicit gap=true.
	if !assembler.pushBatch([]*rtp.Packet{key(8, 7000)}, false, write) || assembler.waitingForKeyframe() {
		t.Fatal("expected recovery on key(8)")
	}
	if !assembler.pushBatch([]*rtp.Packet{pStart(10, 8000, true)}, true, write) {
		t.Fatal("explicit gap pushBatch failed")
	}
	if !assembler.waitingForKeyframe() {
		t.Fatal("expected waitingForKeyframe=true after explicit gap")
	}
}

func TestPeriodicPLIAndDecoderStallWatchdog(t *testing.T) {
	if !shouldRequestPeriodicPLI(true, false, 0) {
		t.Fatal("shouldRequestPeriodicPLI must be true whenever waiting for keyframe")
	}
	if shouldRequestPeriodicPLI(false, false, 10*time.Second) {
		t.Fatal("shouldRequestPeriodicPLI must stay false before first frame when not waiting for keyframe")
	}
	if shouldRequestPeriodicPLI(false, true, videoRenderStallPLIThreshold-time.Millisecond) {
		t.Fatal("shouldRequestPeriodicPLI triggered before threshold")
	}
	if !shouldRequestPeriodicPLI(false, true, videoRenderStallPLIThreshold) {
		t.Fatal("shouldRequestPeriodicPLI did not trigger at threshold")
	}

	if isDecoderOutputStalled(false, 10, 10*time.Second) {
		t.Fatal("isDecoderOutputStalled must stay false before firstFrameReady")
	}
	if isDecoderOutputStalled(true, videoDecoderStallMinFrames-1, 10*time.Second) {
		t.Fatal("isDecoderOutputStalled triggered below min frames")
	}
	if isDecoderOutputStalled(true, videoDecoderStallMinFrames, videoDecoderStallTimeout-time.Millisecond) {
		t.Fatal("isDecoderOutputStalled triggered before stall timeout")
	}
	if !isDecoderOutputStalled(true, videoDecoderStallMinFrames, videoDecoderStallTimeout) {
		t.Fatal("isDecoderOutputStalled did not trigger at threshold")
	}

	// Startup stall watchdog catches hung/unsupported decoders before firstFrameReady.
	if isDecoderStartupStalled(false, videoDecoderStallMinFrames-1, 10*time.Second, true) {
		t.Fatal("isDecoderStartupStalled must not trigger before min frames are written")
	}
	if isDecoderStartupStalled(false, videoDecoderStallMinFrames, videoHardwareStartupStallTimeout-time.Millisecond, true) {
		t.Fatal("isDecoderStartupStalled triggered before hardware startup stall timeout")
	}
	if !isDecoderStartupStalled(false, videoDecoderStallMinFrames, videoHardwareStartupStallTimeout, true) {
		t.Fatal("isDecoderStartupStalled did not trigger for silent hardware decoder before firstFrameReady")
	}
	if isDecoderStartupStalled(false, videoDecoderStallMinFrames, videoSoftwareStartupStallTimeout-time.Millisecond, false) {
		t.Fatal("isDecoderStartupStalled triggered before software startup stall timeout")
	}
	if !isDecoderStartupStalled(false, videoDecoderStallMinFrames, videoSoftwareStartupStallTimeout, false) {
		t.Fatal("isDecoderStartupStalled did not trigger for silent software decoder before firstFrameReady")
	}
	if isDecoderStartupStalled(true, 10, 10*time.Second, true) {
		t.Fatal("isDecoderStartupStalled must stay false after firstFrameReady")
	}
}

func TestHelperSilentVideoDecoderProcess(t *testing.T) {
	if os.Getenv("DESKPEER_TEST_SILENT_DECODER") != "1" {
		return
	}
	// Simulates FFmpeg -c:v av1 -hwaccel d3d11va on a GPU without AV1 HW decode:
	// drains stdin forever while writing 0 bytes to stdout and never exiting.
	_, _ = io.Copy(io.Discard, os.Stdin)
	time.Sleep(10 * time.Second)
}

func TestSuperviseDecoderPipesUnblocksSilentDecoderOnFeedStall(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperSilentVideoDecoderProcess$")
	cmd.Env = append(os.Environ(), "DESKPEER_TEST_SILENT_DECODER=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	})

	stallErr := errors.New("video hardware decoder produced no output after 3 frames")
	done := make(chan struct{})
	var gotReadErr, gotFeedErr error
	go func() {
		defer close(done)
		gotReadErr, gotFeedErr = superviseDecoderPipes(
			ctx,
			stdin,
			func() {
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
			},
			nil,
			func() error {
				time.Sleep(30 * time.Millisecond)
				return stallErr
			},
			func() error {
				buf := make([]byte, 64)
				_, err := stdout.Read(buf)
				return err
			},
		)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("superviseDecoderPipes deadlocked on silent decoder stdout after feed returned stall error")
	}
	if !errors.Is(gotFeedErr, stallErr) {
		t.Fatalf("feedErr = %v, want %v (readErr=%v)", gotFeedErr, stallErr, gotReadErr)
	}
}

func TestParseY4MHeaderFormatC444AndRange(t *testing.T) {
	w, h, yuv444, fullRange, err := parseY4MHeaderFormat("YUV4MPEG2 W1920 H1080 F60:1 Ip A0:0 C444 XYSCSS=444 XCOLORRANGE=LIMITED\n")
	if err != nil {
		t.Fatal(err)
	}
	if w != 1920 || h != 1080 || !yuv444 || fullRange {
		t.Fatalf("parsed C444 limited = (%dx%d, yuv444=%v, full=%v)", w, h, yuv444, fullRange)
	}

	_, _, yuv444Full, fullRangeTrue, err := parseY4MHeaderFormat("YUV4MPEG2 W1280 H720 F30:1 C444 XCOLORRANGE=FULL\n")
	if err != nil || !yuv444Full || !fullRangeTrue {
		t.Fatalf("parsed C444 full = (yuv444=%v, full=%v, err=%v)", yuv444Full, fullRangeTrue, err)
	}

	_, _, c420, _, err := parseY4MHeaderFormat("YUV4MPEG2 W1920 H1080 F60:1 C420jpeg\n")
	if err != nil || c420 {
		t.Fatalf("parsed C420 = (yuv444=%v, err=%v)", c420, err)
	}
}

func TestConvertYUV444ToRGBAAccuracy(t *testing.T) {
	// 2x1 limited range BT.709: pixel 0 black (Y=16,U=128,V=128), pixel 1 white (Y=235,U=128,V=128).
	dst := make([]byte, 2*4)
	convertYUV444ToRGBA(dst, []byte{16, 235}, []byte{128, 128}, []byte{128, 128}, 2, 1, false)
	if dst[0] != 0 || dst[1] != 0 || dst[2] != 0 || dst[3] != 255 {
		t.Fatalf("black RGBA = %v, want [0 0 0 255]", dst[:4])
	}
	if dst[4] != 255 || dst[5] != 255 || dst[6] != 255 || dst[7] != 255 {
		t.Fatalf("white RGBA = %v, want [255 255 255 255]", dst[4:8])
	}

	// BT.709 limited red (Y=63, U=102, V=240).
	red := make([]byte, 4)
	convertYUV444ToRGBA(red, []byte{63}, []byte{102}, []byte{240}, 1, 1, false)
	if red[0] < 250 || red[1] > 4 || red[2] > 4 || red[3] != 255 {
		t.Fatalf("red RGBA = %v, want near [255 0 0 255]", red)
	}
}

func TestReadY4MFramesQueuesRGBAForC444AndHandlesSwitching(t *testing.T) {
	cs := &controllerSession{videoFrames: make(chan *decodedVideoFrame, 4), videoFree: make(chan []byte, 4)}
	var data bytes.Buffer
	// Frame 1: C444 2x2 (12 bytes payload -> 16 bytes RGBA)
	data.WriteString("YUV4MPEG2 W2 H2 F60:1 C444 XCOLORRANGE=LIMITED\nFRAME\n")
	data.Write([]byte{
		235, 235, 16, 16, // Y
		128, 128, 128, 128, // U
		128, 128, 128, 128, // V
	})
	// Frame 2: dynamic transition back to C420 2x2 (6 bytes payload -> NV12 ui.YUVImage)
	data.WriteString("YUV4MPEG2 W2 H2 F60:1 C420jpeg\nFRAME\n")
	data.Write([]byte{16, 32, 64, 128, 90, 210})

	if err := cs.readY4MFrames(context.Background(), &data); err != nil {
		t.Fatal(err)
	}
	f1 := <-cs.videoFrames
	if f1.rgba == nil || f1.image != nil || f1.rgba.Bounds().Dx() != 2 || f1.rgba.Bounds().Dy() != 2 {
		t.Fatalf("expected RGBA frame for C444, got %#v", f1)
	}
	if f1.rgba.Pix[0] != 255 || f1.rgba.Pix[8] != 0 {
		t.Fatalf("unexpected C444 RGBA luma pixels: %v", f1.rgba.Pix)
	}

	f2 := <-cs.videoFrames
	if f2.image == nil || f2.rgba != nil || f2.image.Format != ui.NV12 {
		t.Fatalf("expected NV12 ui.YUVImage after transition to C420, got %#v", f2)
	}
}
