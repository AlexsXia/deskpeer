package videostream

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/pion/rtp/codecs"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestAnnexBSplitterH264AndHEVC(t *testing.T) {
	if _, err := NewAnnexBSplitter(protocol.VideoCodecVP9); err == nil {
		t.Fatal("expected error for non-AnnexB codec vp9")
	}

	// H.264: SPS(7) + PPS(8) + IDR(5, first_mb=0 -> byte1|=0x80) | then P-slice(1, first_mb=0)
	h264Stream := []byte{
		0x00, 0x00, 0x00, 0x01, 0x67, 0x64, 0x00, 0x33, // SPS
		0x00, 0x00, 0x01, 0x68, 0xeb, 0xe3, 0xcb, // PPS (3-byte start code)
		0x00, 0x00, 0x00, 0x01, 0x65, 0x88, 0x84, 0x21, // IDR first_mb=0
		0x00, 0x00, 0x00, 0x01, 0x41, 0x9a, 0x22, 0x11, // P-slice first_mb=0
	}
	aus, err := SplitAnnexBAccessUnits(protocol.VideoCodecH264, h264Stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(aus) != 2 {
		t.Fatalf("SplitAnnexBAccessUnits(H264) len = %d, want 2", len(aus))
	}
	if !aus[0].IsKeyframe || aus[1].IsKeyframe {
		t.Fatalf("H264 keyframe flags = (%v, %v), want (true, false)", aus[0].IsKeyframe, aus[1].IsKeyframe)
	}
	if !bytes.Contains(aus[0].Data, []byte{0x67, 0x64, 0x00, 0x33}) || !bytes.Contains(aus[0].Data, []byte{0x65, 0x88, 0x84, 0x21}) {
		t.Fatalf("H264 AU[0] did not bundle SPS+PPS+IDR: %x", aus[0].Data)
	}

	// Incremental chunked Feed splitting across start code boundaries.
	splitter, err := NewAnnexBSplitter(protocol.VideoCodecH264)
	if err != nil {
		t.Fatal(err)
	}
	var streamed []AccessUnit
	for i := 0; i < len(h264Stream); i += 3 {
		end := min(len(h264Stream), i+3)
		streamed = append(streamed, splitter.Feed(h264Stream[i:end])...)
	}
	streamed = append(streamed, splitter.Flush()...)
	if len(streamed) != 2 || !bytes.Equal(streamed[0].Data, aus[0].Data) || !bytes.Equal(streamed[1].Data, aus[1].Data) {
		t.Fatalf("chunked H264 Feed/Flush mismatch: got %d AUs", len(streamed))
	}
	splitter.Reset()
	if rem := splitter.Flush(); len(rem) != 0 {
		t.Fatalf("Flush after Reset = %d AUs, want 0", len(rem))
	}

	// HEVC: VPS(32 -> 0x40) + SPS(33 -> 0x42) + PPS(34 -> 0x44) + IDR_W_RADL(19 -> 0x26, first_slice=1 -> byte2|=0x80) | TRAIL_R(1 -> 0x02)
	hevcStream := []byte{
		0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0x0c, // VPS
		0x00, 0x00, 0x00, 0x01, 0x42, 0x01, 0x01, // SPS
		0x00, 0x00, 0x00, 0x01, 0x44, 0x01, 0xc1, // PPS
		0x00, 0x00, 0x00, 0x01, 0x26, 0x01, 0xaf, 0x10, // IDR_W_RADL
		0x00, 0x00, 0x00, 0x01, 0x02, 0x01, 0xd0, 0x20, // TRAIL_R
	}
	hevcAUs, err := SplitAnnexBAccessUnits(protocol.VideoCodecHEVC, hevcStream)
	if err != nil {
		t.Fatal(err)
	}
	if len(hevcAUs) != 2 {
		t.Fatalf("SplitAnnexBAccessUnits(HEVC) len = %d, want 2", len(hevcAUs))
	}
	if !hevcAUs[0].IsKeyframe || hevcAUs[1].IsKeyframe {
		t.Fatalf("HEVC keyframe flags = (%v, %v), want (true, false)", hevcAUs[0].IsKeyframe, hevcAUs[1].IsKeyframe)
	}
}

func TestPacketPoolLifecycleAndOverflow(t *testing.T) {
	pool := NewPacketPool(4)
	if pool.Capacity() != 4 || pool.Available() != 4 {
		t.Fatalf("initial pool = (cap=%d, avail=%d), want (4, 4)", pool.Capacity(), pool.Available())
	}
	pkts := make([]*PooledPacket, 4)
	for i := range pkts {
		pkts[i] = pool.Acquire()
		pkts[i].PayloadLen = 10
	}
	if pool.Available() != 0 || pool.OverflowAllocs() != 0 {
		t.Fatalf("exhausted pool = (avail=%d, overflow=%d), want (0, 0)", pool.Available(), pool.OverflowAllocs())
	}
	overflow := pool.Acquire()
	if pool.OverflowAllocs() != 1 {
		t.Fatalf("OverflowAllocs = %d, want 1", pool.OverflowAllocs())
	}
	overflow.Release() // safe no-op for heap overflow

	staleRef := pkts[0]
	ReleaseAll(pkts)
	if pool.Available() != 4 {
		t.Fatalf("after ReleaseAll avail = %d, want 4", pool.Available())
	}
	staleRef.Release() // double-release must not corrupt free list
	if pool.Available() != 4 {
		t.Fatalf("double-release corrupted pool avail = %d, want 4", pool.Available())
	}
}

func TestPacketPoolABAGenerationSafety(t *testing.T) {
	pool := NewPacketPool(1)
	pktA, genA := pool.AcquireWithGen()
	pktA.PayloadLen = 42
	pktA.ReleaseGen(genA)
	if pool.Available() != 1 {
		t.Fatalf("Available after ReleaseGen(genA) = %d, want 1", pool.Available())
	}

	pktB, genB := pool.AcquireWithGen()
	if pktB != pktA {
		t.Fatal("expected single-slot pool to reuse slot 0")
	}
	if genB == genA {
		t.Fatalf("generation did not advance across reuse: genA=%d genB=%d", genA, genB)
	}
	pktB.PayloadLen = 99

	// Stale owner A double-releasing with its captured genA must NOT free active pktB!
	pktA.ReleaseGen(genA)
	if pool.Available() != 0 {
		t.Fatalf("ABA double-release freed active slot: avail = %d, want 0", pool.Available())
	}
	if pktB.Generation != genB || pktB.PayloadLen != 99 {
		t.Fatalf("ABA double-release mutated active packet: gen=%d len=%d", pktB.Generation, pktB.PayloadLen)
	}

	// Owner B releasing with genB returns the slot cleanly; repeated ReleaseGen(genB) is a no-op.
	pktB.ReleaseGen(genB)
	if pool.Available() != 1 {
		t.Fatalf("Available after ReleaseGen(genB) = %d, want 1", pool.Available())
	}
	pktB.ReleaseGen(genB)
	if pool.Available() != 1 {
		t.Fatalf("repeated ReleaseGen(genB) corrupted pool: avail = %d, want 1", pool.Available())
	}
}

func buildTestVP9Keyframe(profile uint8, width, height uint16, totalLen int) []byte {
	if totalLen < 32 {
		totalLen = 32
	}
	buf := make([]byte, totalLen)
	bitPos := 0
	writeBits := func(val uint32, n int) {
		for i := n - 1; i >= 0; i-- {
			if (val>>uint(i))&1 != 0 {
				buf[bitPos>>3] |= 1 << uint(7-(bitPos&7))
			}
			bitPos++
		}
	}
	writeBits(2, 2)                 // frame_marker = 2
	writeBits(uint32(profile&1), 1) // profile_low_bit
	writeBits(uint32(profile>>1), 1) // profile_high_bit
	if profile == 3 {
		writeBits(0, 1) // reserved_zero
	}
	writeBits(0, 1) // show_existing_frame = 0
	writeBits(0, 1) // frame_type = 0 (KEY_FRAME)
	writeBits(1, 1) // show_frame = 1
	writeBits(0, 1) // error_resilient_mode = 0
	writeBits(0x49, 8)
	writeBits(0x83, 8)
	writeBits(0x42, 8)
	if profile >= 2 {
		writeBits(0, 1) // 10-bit
	}
	writeBits(2, 3) // color_space = BT.709
	writeBits(0, 1) // color_range = studio
	if profile == 1 || profile == 3 {
		writeBits(0, 1) // subsampling_x
		writeBits(0, 1) // subsampling_y
		writeBits(0, 1) // reserved_zero
	}
	writeBits(uint32(width-1), 16)
	writeBits(uint32(height-1), 16)
	for i := (bitPos + 7) / 8; i < len(buf); i++ {
		buf[i] = byte((i*37 + 11) & 0xFF)
	}
	return buf
}

func TestPacketizeVP9IntoRFC9628HeadersAndZeroAllocs(t *testing.T) {
	pool := NewPacketPool(128)
	p, err := NewPacketizer(protocol.VideoCodecVP9, 60)
	if err != nil {
		t.Fatal(err)
	}

	kf0 := buildTestVP9Keyframe(0, 1920, 1080, 3000)
	kf1 := buildTestVP9Keyframe(1, 2560, 1440, 2600)
	pFrame := make([]byte, 2500)
	pFrame[0] = 0x86 // frame_marker=2, profile=0, show_existing=0, frame_type=1 (inter), show=1
	for i := 1; i < len(pFrame); i++ {
		pFrame[i] = byte((i*13 + 5) & 0xFF)
	}

	// 1) Profile 0 keyframe: P=0, I=1, V=1 with SS (1920x1080) on pkt 0, V=0 on continuation.
	out0, err := p.PacketizeInto(protocol.VideoCodecVP9, kf0, RTPMTU, pool, nil)
	if err != nil {
		t.Fatalf("PacketizeInto(kf0): %v", err)
	}
	if len(out0) < 3 {
		t.Fatalf("kf0 packets = %d, want >= 3", len(out0))
	}
	var reassembled []byte
	var picID0 uint16
	for i, pkt := range out0 {
		var vp9Pkt codecs.VP9Packet
		payload, uerr := vp9Pkt.Unmarshal(pkt.Payload())
		if uerr != nil {
			t.Fatalf("kf0 pkt[%d] VP9 Unmarshal: %v", i, uerr)
		}
		if !vp9Pkt.I || vp9Pkt.P {
			t.Fatalf("kf0 pkt[%d] flags I=%v P=%v, want I=true P=false", i, vp9Pkt.I, vp9Pkt.P)
		}
		if i == 0 {
			picID0 = vp9Pkt.PictureID
			if !vp9Pkt.B || !vp9Pkt.V {
				t.Fatalf("kf0 pkt[0] B=%v V=%v, want B=true V=true", vp9Pkt.B, vp9Pkt.V)
			}
			if !vp9Pkt.Y || !vp9Pkt.G || vp9Pkt.NG != 1 || len(vp9Pkt.Width) != 1 || vp9Pkt.Width[0] != 1920 || vp9Pkt.Height[0] != 1080 {
				t.Fatalf("kf0 pkt[0] SS mismatch: Y=%v G=%v NG=%d W=%v H=%v", vp9Pkt.Y, vp9Pkt.G, vp9Pkt.NG, vp9Pkt.Width, vp9Pkt.Height)
			}
		} else {
			if vp9Pkt.PictureID != picID0 || vp9Pkt.B || vp9Pkt.V {
				t.Fatalf("kf0 pkt[%d] picID=%d (want %d) B=%v V=%v", i, vp9Pkt.PictureID, picID0, vp9Pkt.B, vp9Pkt.V)
			}
		}
		if wantE := (i == len(out0)-1); vp9Pkt.E != wantE {
			t.Fatalf("kf0 pkt[%d] E=%v, want %v", i, vp9Pkt.E, wantE)
		}
		reassembled = append(reassembled, payload...)
	}
	if !bytes.Equal(reassembled, kf0) {
		t.Fatal("kf0 reassembled VP9 frame mismatch")
	}
	ReleaseAll(out0)

	// 2) Profile 1 (4:4:4) keyframe: monotonic PictureID and 2560x1440 SS.
	out1, err := p.PacketizeInto(protocol.VideoCodecVP9, kf1, RTPMTU, pool, nil)
	if err != nil {
		t.Fatalf("PacketizeInto(kf1): %v", err)
	}
	var vp9Pkt1 codecs.VP9Packet
	if _, err := vp9Pkt1.Unmarshal(out1[0].Payload()); err != nil {
		t.Fatalf("kf1 VP9 Unmarshal: %v", err)
	}
	if vp9Pkt1.P || !vp9Pkt1.I || !vp9Pkt1.V || vp9Pkt1.PictureID != (picID0+1)&0x7FFF {
		t.Fatalf("kf1 header mismatch: P=%v I=%v V=%v picID=%d", vp9Pkt1.P, vp9Pkt1.I, vp9Pkt1.V, vp9Pkt1.PictureID)
	}
	if len(vp9Pkt1.Width) != 1 || vp9Pkt1.Width[0] != 2560 || vp9Pkt1.Height[0] != 1440 {
		t.Fatalf("kf1 dims = (%v, %v), want (2560, 1440)", vp9Pkt1.Width, vp9Pkt1.Height)
	}
	ReleaseAll(out1)

	// 3) P-frame: P=1, I=1, V=0, monotonic PictureID.
	outP, err := p.PacketizeInto(protocol.VideoCodecVP9, pFrame, RTPMTU, pool, nil)
	if err != nil {
		t.Fatalf("PacketizeInto(pFrame): %v", err)
	}
	reassembled = reassembled[:0]
	for i, pkt := range outP {
		var vp9Pkt codecs.VP9Packet
		payload, uerr := vp9Pkt.Unmarshal(pkt.Payload())
		if uerr != nil {
			t.Fatalf("pFrame pkt[%d] VP9 Unmarshal: %v", i, uerr)
		}
		if !vp9Pkt.I || !vp9Pkt.P || vp9Pkt.V {
			t.Fatalf("pFrame pkt[%d] flags I=%v P=%v V=%v, want I=true P=true V=false", i, vp9Pkt.I, vp9Pkt.P, vp9Pkt.V)
		}
		if vp9Pkt.PictureID != (picID0+2)&0x7FFF {
			t.Fatalf("pFrame pkt[%d] PictureID=%d, want %d", i, vp9Pkt.PictureID, (picID0+2)&0x7FFF)
		}
		reassembled = append(reassembled, payload...)
	}
	if !bytes.Equal(reassembled, pFrame) {
		t.Fatal("pFrame reassembled VP9 frame mismatch")
	}
	ReleaseAll(outP)

	// 4) Zero allocations for both keyframe (with SS) and P-frame.
	dst := make([]*PooledPacket, 0, 16)
	for _, tc := range []struct {
		name  string
		frame []byte
	}{{"keyframe", kf0}, {"pframe", pFrame}} {
		allocs := testing.AllocsPerRun(50, func() {
			out, err := p.PacketizeInto(protocol.VideoCodecVP9, tc.frame, RTPMTU, pool, dst[:0])
			if err != nil {
				t.Fatal(err)
			}
			ReleaseAll(out)
			dst = out[:0]
		})
		if allocs != 0 {
			t.Fatalf("VP9 %s PacketizeInto allocs = %v, want 0", tc.name, allocs)
		}
	}
}

func TestPacketizeIntoAllFiveCodecsAndExtensions(t *testing.T) {
	pool := NewPacketPool(128)
	var dst []*PooledPacket

	// Build multi-packet frames for all 5 codecs.
	av1Frame := make([]byte, 3000)
	av1Frame[0] = 0x0A // sequence header OBU with has_size=1
	av1Frame[1] = 0x08 // size 8
	// Put a second OBU with remaining bytes.
	av1Frame[10] = 0x32 // frame OBU with has_size=1
	av1Frame[11] = 0x80 | 0x56
	av1Frame[12] = 0x17 // 23*128 + 86 = 3030 > remaining, so fallback or valid size:
	// Make exact valid 2-OBU stream totaling 3000 bytes: 10 + 1 + 2 + 2987 = 3000.
	av1Frame[11] = byte((2987 & 0x7F) | 0x80)
	av1Frame[12] = byte(2987 >> 7)

	h264Frame := append([]byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x64, 0x00, 0x33, 0x00, 0x00, 0x00, 0x01, 0x65}, make([]byte, 3000)...)
	hevcFrame := append([]byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0x0c, 0x00, 0x00, 0x00, 0x01, 0x26, 0x01}, make([]byte, 3000)...)
	vpxFrame := make([]byte, 3000)
	vpxFrame[0] = 0x82

	cases := []struct {
		codec protocol.VideoCodec
		frame []byte
	}{
		{protocol.VideoCodecVP8, vpxFrame},
		{protocol.VideoCodecVP9, vpxFrame},
		{protocol.VideoCodecAV1, av1Frame},
		{protocol.VideoCodecH264, h264Frame},
		{protocol.VideoCodecHEVC, hevcFrame},
	}

	for _, tc := range cases {
		p, err := NewPacketizer(tc.codec, 120)
		if err != nil {
			t.Fatalf("NewPacketizer(%s): %v", tc.codec, err)
		}
		p.SetPlayoutDelayExtID(5)
		out, err := p.PacketizeInto(tc.codec, tc.frame, RTPMTU, pool, dst)
		if err != nil {
			t.Fatalf("PacketizeInto(%s): %v", tc.codec, err)
		}
		if len(out) < 2 {
			t.Fatalf("PacketizeInto(%s) produced %d packets, want >= 2", tc.codec, len(out))
		}
		for i, pkt := range out {
			if pkt.PayloadLen <= 0 || pkt.PayloadLen > RTPMTU {
				t.Fatalf("%s pkt[%d] PayloadLen = %d, want (0..%d]", tc.codec, i, pkt.PayloadLen, RTPMTU)
			}
			wantMarker := i == len(out)-1
			if pkt.Header.Marker != wantMarker {
				t.Fatalf("%s pkt[%d] Marker = %v, want %v", tc.codec, i, pkt.Header.Marker, wantMarker)
			}
			ext := pkt.Header.GetExtension(5)
			if len(ext) != 3 {
				t.Fatalf("%s pkt[%d] missing playout-delay extension", tc.codec, i)
			}
		}
		// Verify H264 FU-A (type 28) and HEVC FU (type 49) markers on fragmented NAL.
		if tc.codec == protocol.VideoCodecH264 {
			if typ := out[1].Buf[0] & 0x1F; typ != 28 {
				t.Fatalf("H264 fragmented NAL type = %d, want 28 (FU-A)", typ)
			}
		}
		if tc.codec == protocol.VideoCodecHEVC {
			if typ := (out[1].Buf[0] >> 1) & 0x3F; typ != 49 {
				t.Fatalf("HEVC fragmented NAL type = %d, want 49 (FU)", typ)
			}
		}
		dst = out[:0]
		ReleaseAll(out)
	}
	if pool.Available() != 128 || pool.OverflowAllocs() != 0 {
		t.Fatalf("pool leak/overflow: avail=%d overflow=%d", pool.Available(), pool.OverflowAllocs())
	}
}

func TestGF256AndFECXORAndCauchyRSRecovery(t *testing.T) {
	for a := 1; a < 256; a++ {
		inv := gfInv(byte(a))
		if gfMul(byte(a), inv) != 1 {
			t.Fatalf("gfMul(%d, gfInv(%d)) != 1", a, a)
		}
	}

	// Adaptive params: XOR on <=1% or K<=4, RS on >1%.
	if mode, m := AdaptiveFECParams(10, 0.01); mode != FECModeXOR || m != 1 {
		t.Fatalf("1%% loss params = (%d, %d), want (XOR, 1)", mode, m)
	}
	if mode, m := AdaptiveFECParams(40, 0.05); mode != FECModeRS || m < 3 {
		t.Fatalf("5%% loss params (K=40) = (%d, %d), want (RS, >=3)", mode, m)
	}

	pool := NewPacketPool(256)
	enc := NewFECEncoder()
	dec := NewFECDecoder()

	makeDataPackets := func(k int, baseSeq uint16) ([]*PooledPacket, [][]byte) {
		pkts := make([]*PooledPacket, k)
		orig := make([][]byte, k)
		for i := 0; i < k; i++ {
			pkt := pool.Acquire()
			n := 200 + (i*37)%900
			pkt.Header.SequenceNumber = baseSeq + uint16(i)
			pkt.Header.Timestamp = 90000
			pkt.Header.Marker = (i == k-1)
			pkt.PayloadLen = n
			for j := 0; j < n; j++ {
				pkt.Buf[j] = byte((i*17 + j*31 + 7) & 0xFF)
			}
			pkts[i] = pkt
			orig[i] = append([]byte(nil), pkt.Payload()...)
		}
		return pkts, orig
	}

	// 1. XOR single-packet 0-RTT recovery (1% loss mode).
	xorPkts, xorOrig := makeDataPackets(16, 100)
	parityXOR, err := enc.EncodeInto(1, 100, xorPkts, 0.01, pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(parityXOR) != 1 || parityXOR[0].Header.PayloadType != FECPayloadTypeNum {
		t.Fatalf("XOR parity count = %d", len(parityXOR))
	}
	hdr, err := ParseFECPacketHeader(parityXOR[0].Payload())
	if err != nil || hdr.Mode != FECModeXOR || hdr.DataCount != 16 || hdr.ParityCount != 1 {
		t.Fatalf("ParseFECPacketHeader = (%+v, %v)", hdr, err)
	}
	xorPkts[7].Release()
	xorPkts[7] = nil
	recN, err := dec.RecoverInto(100, xorPkts, len(xorPkts), parityXOR, pool)
	if err != nil || recN != 1 {
		t.Fatalf("XOR RecoverInto = (%d, %v), want (1, nil)", recN, err)
	}
	if !bytes.Equal(xorPkts[7].Payload(), xorOrig[7]) {
		t.Fatal("XOR recovered payload mismatch")
	}
	ReleaseAll(xorPkts)
	ReleaseAll(parityXOR)

	// 2. Cauchy Reed-Solomon multi-packet burst recovery under 5% loss (up to M lost shards).
	const k = 40
	rsPkts, rsOrig := makeDataPackets(k, 5000)
	parityRS, err := enc.EncodeInto(42, 5000, rsPkts, 0.05, pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := len(parityRS)
	if m < 3 {
		t.Fatalf("expected M >= 3 parity shards for K=40 at 5%% loss, got %d", m)
	}
	// Drop a multi-packet burst of M shards (indices 2, 3, 19, ... up to m).
	dropped := []int{2, 3, 19}
	for len(dropped) < m {
		dropped = append(dropped, 25+len(dropped))
	}
	for _, idx := range dropped {
		rsPkts[idx].Release()
		rsPkts[idx] = nil
	}
	recRS, err := dec.RecoverInto(5000, rsPkts, k, parityRS, pool)
	if err != nil || recRS != len(dropped) {
		t.Fatalf("RS RecoverInto = (%d, %v), want (%d, nil)", recRS, err, len(dropped))
	}
	for _, idx := range dropped {
		if !bytes.Equal(rsPkts[idx].Payload(), rsOrig[idx]) {
			t.Fatalf("RS recovered shard %d payload mismatch", idx)
		}
	}

	// Dropping M+1 shards must fail deterministically with ErrFECInsufficientParity.
	rsPkts[0].Release()
	rsPkts[0] = nil
	for _, idx := range dropped {
		rsPkts[idx].Release()
		rsPkts[idx] = nil
	}
	if _, err := dec.RecoverInto(5000, rsPkts, k, parityRS, pool); !errors.Is(err, ErrFECInsufficientParity) {
		t.Fatalf("expected ErrFECInsufficientParity for M+1 losses, got %v", err)
	}
	ReleaseAll(rsPkts)
	ReleaseAll(parityRS)

	if pool.Available() != 256 {
		t.Fatalf("pool leak: available = %d, want 256", pool.Available())
	}
}

func TestFECRecoverRawIntoNoAliasingLastBlockFlagAndFrameIDMismatch(t *testing.T) {
	enc := NewFECEncoder()
	dec := NewFECDecoder()

	// 1. Sequential single-packet losses (c=0 then c=1) followed by dual-packet RS loss (c=0,1)
	// with nil dst entries (cap==0): dst[0] must NEVER alias d.recovered[0] across calls.
	const k = 12
	orig := make([][]byte, k)
	for i := 0; i < k; i++ {
		buf := make([]byte, 300+i*19)
		for j := range buf {
			buf[j] = byte((i*41 + j*17 + 9) & 0xFF)
		}
		orig[i] = buf
	}
	rawParity := make([][]byte, MaxFECParityShards)
	for i := range rawParity {
		rawParity[i] = make([]byte, 0, maxPooledPacketBytes)
	}
	m, err := enc.EncodeRawInto(55, 1000, orig, 0.15, rawParity)
	if err != nil || m < 2 {
		t.Fatalf("EncodeRawInto = (%d, %v), want >= 2 parity shards", m, err)
	}
	parity := rawParity[:m]

	// Single-packet loss c=0 with nil dst[0].
	shards := append([][]byte(nil), orig...)
	dst := make([][]byte, k)
	shards[0] = nil
	if n, err := dec.RecoverRawInto(1000, shards, parity, dst); err != nil || n != 1 {
		t.Fatalf("RecoverRawInto(c=0) = (%d, %v), want (1, nil)", n, err)
	}
	saved0 := dst[0]
	if !bytes.Equal(saved0, orig[0]) {
		t.Fatal("c=0 recovered payload mismatch")
	}

	// Sequential single-packet loss c=1 with nil dst[1]: must NOT corrupt saved0!
	shards[1] = nil
	if n, err := dec.RecoverRawInto(1000, shards, parity, dst); err != nil || n != 1 {
		t.Fatalf("RecoverRawInto(c=1) = (%d, %v), want (1, nil)", n, err)
	}
	if !bytes.Equal(saved0, orig[0]) {
		t.Fatal("RecoverRawInto(c=1) corrupted previously recovered dst[0] via d.recovered aliasing")
	}
	if !bytes.Equal(dst[1], orig[1]) {
		t.Fatal("c=1 recovered payload mismatch")
	}

	// Dual-packet RS loss c=0,1 with fresh nil dst.
	shards2 := append([][]byte(nil), orig...)
	shards2[0] = nil
	shards2[1] = nil
	dst2 := make([][]byte, k)
	if n, err := dec.RecoverRawInto(1000, shards2, parity, dst2); err != nil || n != 2 {
		t.Fatalf("RecoverRawInto(c=0,1) = (%d, %v), want (2, nil)", n, err)
	}
	if !bytes.Equal(dst2[0], orig[0]) || !bytes.Equal(dst2[1], orig[1]) {
		t.Fatal("dual-packet RS recovery mismatch")
	}
	if !bytes.Equal(saved0, orig[0]) {
		t.Fatal("dual-packet RS recovery overwrote earlier saved0 slice")
	}

	// 2. FECFlagLastBlock on exact k == 240 frame and multi-block k == 260 frame.
	pool := NewPacketPool(512)
	makeBlock := func(n int, base uint16) []*PooledPacket {
		out := make([]*PooledPacket, n)
		for i := 0; i < n; i++ {
			pkt := pool.Acquire()
			pkt.Header.SequenceNumber = base + uint16(i)
			pkt.Header.Timestamp = 90000
			pkt.PayloadLen = 32
			pkt.Buf[0] = byte(i)
			out[i] = pkt
		}
		return out
	}
	frame240 := makeBlock(MaxFECDataShards, 2000)
	par240, err := enc.EncodeInto(7, 2000, frame240, 0.01, pool, nil)
	if err != nil || len(par240) != 1 {
		t.Fatalf("EncodeInto(k=240) = (%d, %v)", len(par240), err)
	}
	hdr240, err := ParseFECPacketHeader(par240[0].Payload())
	if err != nil {
		t.Fatal(err)
	}
	if hdr240.Reserved&FECFlagLastBlock == 0 {
		t.Fatalf("k==240 parity Reserved = 0x%02x, want FECFlagLastBlock (0x%02x) set", hdr240.Reserved, FECFlagLastBlock)
	}
	ReleaseAll(frame240)
	ReleaseAll(par240)

	frame260 := makeBlock(MaxFECDataShards+20, 3000)
	par260, err := enc.EncodeInto(8, 3000, frame260, 0.01, pool, nil)
	if err != nil || len(par260) != 2 {
		t.Fatalf("EncodeInto(k=260) = (%d, %v), want 2 parity blocks", len(par260), err)
	}
	hdrB0, err := ParseFECPacketHeader(par260[0].Payload())
	if err != nil {
		t.Fatal(err)
	}
	hdrB1, err := ParseFECPacketHeader(par260[1].Payload())
	if err != nil {
		t.Fatal(err)
	}
	if hdrB0.Reserved&FECFlagLastBlock != 0 {
		t.Fatalf("block 0 of k=260 unexpectedly set FECFlagLastBlock: 0x%02x", hdrB0.Reserved)
	}
	if hdrB1.Reserved&FECFlagLastBlock == 0 {
		t.Fatalf("block 1 of k=260 missing FECFlagLastBlock: 0x%02x", hdrB1.Reserved)
	}
	ReleaseAll(frame260)
	ReleaseAll(par260)

	// 3. Mixed FrameID rejection in both RecoverRawInto and RecoverInto.
	mixedPar := make([][]byte, len(parity))
	for i := range parity {
		mixedPar[i] = append([]byte(nil), parity[i]...)
	}
	// Mutate shard 1's FrameID from 55 -> 56.
	binary.BigEndian.PutUint16(mixedPar[1][2:4], 56)
	shardsMix := append([][]byte(nil), orig...)
	shardsMix[0] = nil
	if _, err := dec.RecoverRawInto(1000, shardsMix, mixedPar, make([][]byte, k)); !errors.Is(err, ErrFECFrameIDMismatch) {
		t.Fatalf("RecoverRawInto mixed FrameID err = %v, want ErrFECFrameIDMismatch", err)
	}

	pktsMix := makeBlock(k, 4000)
	parMix, err := enc.EncodeInto(90, 4000, pktsMix, 0.15, pool, nil)
	if err != nil || len(parMix) < 2 {
		t.Fatalf("EncodeInto(mixed) = (%d, %v)", len(parMix), err)
	}
	binary.BigEndian.PutUint16(parMix[1].Buf[2:4], 91)
	pktsMix[0].Release()
	pktsMix[0] = nil
	if _, err := dec.RecoverInto(4000, pktsMix, k, parMix, pool); !errors.Is(err, ErrFECFrameIDMismatch) {
		t.Fatalf("RecoverInto mixed FrameID err = %v, want ErrFECFrameIDMismatch", err)
	}
	ReleaseAll(pktsMix)
	ReleaseAll(parMix)
	if pool.Available() != 512 {
		t.Fatalf("pool leak: avail = %d, want 512", pool.Available())
	}
}

func TestAdaptiveFECParamsWithMinParityAndMultiBlockKeyframeRSRecovery(t *testing.T) {
	// Even at 0% reported loss, minParity=4 promotes to RS M=4 for keyframes.
	mode, m := AdaptiveFECParamsWithMinParity(240, 0.0, 4)
	if mode != FECModeRS || m != 4 {
		t.Fatalf("AdaptiveFECParamsWithMinParity(240, 0, 4) = (%d, %d), want (RS, 4)", mode, m)
	}
	mode2, m2 := AdaptiveFECParamsWithMinParity(3, 0.0, 2)
	if mode2 != FECModeRS || m2 != 2 {
		t.Fatalf("AdaptiveFECParamsWithMinParity(3, 0, 2) = (%d, %d), want (RS, 2)", mode2, m2)
	}

	pool := NewPacketPool(1024)
	enc := NewFECEncoder()
	dec := NewFECDecoder()
	const totalK = 300 // 2 blocks: [0..239] (non-last) and [240..299] (last)
	const baseSeq uint16 = 2000
	pkts := make([]*PooledPacket, totalK)
	originals := make([][]byte, totalK)
	for i := 0; i < totalK; i++ {
		p := pool.Acquire()
		p.Header.SequenceNumber = baseSeq + uint16(i)
		p.Header.Timestamp = 540000
		p.Header.Marker = (i == totalK-1)
		p.PayloadLen = 24 + (i % 19)
		for b := 0; b < p.PayloadLen; b++ {
			p.Buf[b] = byte((i*13 + b*7 + 5) & 0xff)
		}
		pkts[i] = p
		originals[i] = append([]byte(nil), p.Payload()...)
	}

	par0, err := enc.EncodeBlockInto(55, baseSeq, pkts[:MaxFECDataShards], false, 0.0, 4, pool, nil)
	if err != nil || len(par0) != 4 {
		t.Fatalf("EncodeBlockInto(block0) = (%d, %v), want 4", len(par0), err)
	}
	hdr0, err := ParseFECPacketHeader(par0[0].Payload())
	if err != nil || (hdr0.Reserved&FECFlagLastBlock) != 0 {
		t.Fatalf("block0 header Reserved = 0x%x (err=%v), want LastBlock unset", hdr0.Reserved, err)
	}

	par1, err := enc.EncodeBlockInto(55, baseSeq+MaxFECDataShards, pkts[MaxFECDataShards:], true, 0.0, 4, pool, nil)
	if err != nil || len(par1) != 4 {
		t.Fatalf("EncodeBlockInto(block1) = (%d, %v), want 4", len(par1), err)
	}
	hdr1, err := ParseFECPacketHeader(par1[0].Payload())
	if err != nil || (hdr1.Reserved&FECFlagLastBlock) == 0 {
		t.Fatalf("block1 header Reserved = 0x%x (err=%v), want LastBlock set", hdr1.Reserved, err)
	}

	// Drop 4 consecutive packets in block 0 AND 4 consecutive packets (including last) in block 1.
	drops := []int{10, 11, 12, 13, 296, 297, 298, 299}
	for _, idx := range drops {
		pkts[idx].Release()
		pkts[idx] = nil
	}
	allPar := append(append([]*PooledPacket(nil), par0...), par1...)
	nRec, err := dec.RecoverInto(baseSeq, pkts, totalK, allPar, pool)
	if err != nil || nRec != len(drops) {
		t.Fatalf("RecoverInto = (%d, %v), want (%d, nil)", nRec, err, len(drops))
	}
	for _, idx := range drops {
		if pkts[idx] == nil || string(pkts[idx].Payload()) != string(originals[idx]) {
			t.Fatalf("recovered shard %d payload mismatch", idx)
		}
	}
	if !pkts[totalK-1].Header.Marker {
		t.Fatal("expected last recovered shard to preserve Marker=true")
	}
	ReleaseAll(pkts)
	ReleaseAll(allPar)
	if pool.Available() != 1024 {
		t.Fatalf("pool leak: avail = %d, want 1024", pool.Available())
	}
}

func BenchmarkPacketizeSteadyState(b *testing.B) {
	pool := NewPacketPool(2048)
	vpxFrame := make([]byte, 32*1024)
	vpxFrame[0] = 0x82
	vp9KeyFrame := buildTestVP9Keyframe(0, 1920, 1080, 32*1024)
	h264Frame := make([]byte, 32*1024)
	copy(h264Frame, []byte{0x00, 0x00, 0x00, 0x01, 0x65, 0x88})
	hevcFrame := make([]byte, 32*1024)
	copy(hevcFrame, []byte{0x00, 0x00, 0x00, 0x01, 0x26, 0x01, 0xaf})
	av1Frame := make([]byte, 32*1024)
	av1Frame[0] = 0x32 // frame OBU with size=1
	binary.PutUvarint(av1Frame[1:], uint64(len(av1Frame)-3))
	// Use 2-byte LEB128 exact length (32768-3 = 32765 -> 0xFD 0xFF 0x01 = 3 bytes, so adjust):
	av1Frame[1] = byte(((len(av1Frame) - 4) & 0x7F) | 0x80)
	av1Frame[2] = byte(((len(av1Frame) - 4) >> 7) | 0x80)
	av1Frame[3] = byte((len(av1Frame) - 4) >> 14)

	cases := []struct {
		name  string
		codec protocol.VideoCodec
		frame []byte
	}{
		{"VP8", protocol.VideoCodecVP8, vpxFrame},
		{"VP9", protocol.VideoCodecVP9, vp9KeyFrame},
		{"AV1", protocol.VideoCodecAV1, av1Frame},
		{"H264", protocol.VideoCodecH264, h264Frame},
		{"HEVC", protocol.VideoCodecHEVC, hevcFrame},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			p, err := NewPacketizer(tc.codec, 120)
			if err != nil {
				b.Fatal(err)
			}
			p.SetPlayoutDelayExtID(5)
			dst := make([]*PooledPacket, 0, 64)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := p.PacketizeInto(tc.codec, tc.frame, RTPMTU, pool, dst[:0])
				if err != nil {
					b.Fatal(err)
				}
				ReleaseAll(out)
				dst = out[:0]
			}
		})
	}
}

func BenchmarkFECEncode(b *testing.B) {
	pool := NewPacketPool(512)
	enc := NewFECEncoder()
	data := make([]*PooledPacket, 24)
	for i := range data {
		pkt := pool.Acquire()
		pkt.PayloadLen = RTPMTU
		pkt.Buf[0] = byte(i)
		data[i] = pkt
	}
	defer ReleaseAll(data)
	dst := make([]*PooledPacket, 0, MaxFECParityShards)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parity, err := enc.EncodeInto(uint16(i), 1000, data, 0.05, pool, dst[:0])
		if err != nil {
			b.Fatal(err)
		}
		ReleaseAll(parity)
		dst = parity[:0]
	}
	_ = time.Duration(0)
}

func BenchmarkFECRecover(b *testing.B) {
	pool := NewPacketPool(512)
	enc := NewFECEncoder()
	dec := NewFECDecoder()

	const k = 24
	dataShards := make([][]byte, k)
	origShards := make([][]byte, k)
	dstRecover := make([][]byte, k)
	for i := 0; i < k; i++ {
		buf := make([]byte, RTPMTU)
		for j := range buf {
			buf[j] = byte((i + j) & 0xFF)
		}
		origShards[i] = buf
		dataShards[i] = buf
		dstRecover[i] = make([]byte, 0, RTPMTU)
	}
	rawParity := make([][]byte, MaxFECParityShards)
	for i := range rawParity {
		rawParity[i] = make([]byte, 0, maxPooledPacketBytes)
	}
	m, err := enc.EncodeRawInto(1, 1000, dataShards, 0.05, rawParity)
	if err != nil {
		b.Fatal(err)
	}
	parity := rawParity[:m]
	_ = pool

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Drop 2 shards and recover in-place with zero heap allocs.
		dataShards[3] = nil
		dataShards[17] = nil
		dstRecover[3] = dstRecover[3][:0]
		dstRecover[17] = dstRecover[17][:0]
		rec, err := dec.RecoverRawInto(1000, dataShards, parity, dstRecover)
		if err != nil || rec != 2 {
			b.Fatalf("RecoverRawInto = (%d, %v)", rec, err)
		}
		dataShards[3] = origShards[3]
		dataShards[17] = origShards[17]
	}
}
