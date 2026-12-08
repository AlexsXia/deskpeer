package videostream

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestGF256AlgebraicLaws(t *testing.T) {
	for a := 0; a < 256; a++ {
		if gfMul(byte(a), 0) != 0 || gfMul(0, byte(a)) != 0 {
			t.Fatalf("gfMul with 0 failed for a=%d", a)
		}
		if gfMul(byte(a), 1) != byte(a) || gfMul(1, byte(a)) != byte(a) {
			t.Fatalf("gfMul identity failed for a=%d", a)
		}
		if a > 0 {
			inv := gfInv(byte(a))
			if gfMul(byte(a), inv) != 1 || gfMul(inv, byte(a)) != 1 {
				t.Fatalf("gfInv(%d)=%d failed inverse law", a, inv)
			}
		} else if gfInv(0) != 0 {
			t.Fatalf("gfInv(0) = %d, want 0", gfInv(0))
		}
	}

	// Exhaustive commutativity, and sampled/exhaustive associativity + distributivity.
	for a := 0; a < 256; a++ {
		for b := 0; b < 256; b++ {
			if gfMul(byte(a), byte(b)) != gfMul(byte(b), byte(a)) {
				t.Fatalf("commutativity failed for (%d, %d)", a, b)
			}
			if b > 0 {
				prod := gfMul(byte(a), byte(b))
				if gfDiv(prod, byte(b)) != byte(a) {
					t.Fatalf("gfDiv(gfMul(%d,%d), %d) != %d", a, b, b, a)
				}
			}
			// Sample c across GF(2^8) for associativity and distributivity.
			for c := 0; c < 256; c += 17 {
				ab := gfMul(byte(a), byte(b))
				bc := gfMul(byte(b), byte(c))
				if gfMul(ab, byte(c)) != gfMul(byte(a), bc) {
					t.Fatalf("associativity failed for (%d, %d, %d)", a, b, c)
				}
				lhs := gfMul(byte(a), byte(b)^byte(c))
				rhs := gfMul(byte(a), byte(b)) ^ gfMul(byte(a), byte(c))
				if lhs != rhs {
					t.Fatalf("distributivity failed for (%d, %d, %d): %d != %d", a, b, c, lhs, rhs)
				}
			}
		}
	}
}

func TestAnnexBSplitterOver64NALUsAnd3ByteSplitChunks(t *testing.T) {
	for _, codec := range []protocol.VideoCodec{protocol.VideoCodecH264, protocol.VideoCodecHEVC} {
		t.Run(string(codec), func(t *testing.T) {
			var stream []byte
			const numPrefixNALs = 80

			if codec == protocol.VideoCodecH264 {
				// SPS (7) + PPS (8) + 80 SEI (6) with 3-byte 0x000001 start codes + IDR (5) + P-slice (1)
				stream = append(stream, 0x00, 0x00, 0x01, 0x67, 0x64, 0x00, 0x33)
				stream = append(stream, 0x00, 0x00, 0x01, 0x68, 0xeb, 0xe3, 0xcb)
				for i := 0; i < numPrefixNALs; i++ {
					stream = append(stream, 0x00, 0x00, 0x01, 0x06, 0x05, 0x02, byte(i), byte(i^0x55))
				}
				stream = append(stream, 0x00, 0x00, 0x01, 0x65, 0x88, 0x84, 0x21)
				stream = append(stream, 0x00, 0x00, 0x01, 0x41, 0x9a, 0x22, 0x11)
			} else {
				// VPS (32) + SPS (33) + PPS (34) + 80 PREFIX_SEI (39) with 3-byte 0x000001 + IDR (19) + TRAIL_R (1)
				stream = append(stream, 0x00, 0x00, 0x01, 0x40, 0x01, 0x0c)
				stream = append(stream, 0x00, 0x00, 0x01, 0x42, 0x01, 0x01)
				stream = append(stream, 0x00, 0x00, 0x01, 0x44, 0x01, 0xc1)
				for i := 0; i < numPrefixNALs; i++ {
					stream = append(stream, 0x00, 0x00, 0x01, 0x4E, 0x01, 0x05, byte(i), byte(i^0xAA))
				}
				stream = append(stream, 0x00, 0x00, 0x01, 0x26, 0x01, 0xaf, 0x10)
				stream = append(stream, 0x00, 0x00, 0x01, 0x02, 0x01, 0xd0, 0x20)
			}

			whole, err := SplitAnnexBAccessUnits(codec, stream)
			if err != nil {
				t.Fatalf("SplitAnnexBAccessUnits: %v", err)
			}
			if len(whole) != 2 {
				t.Fatalf("SplitAnnexBAccessUnits len = %d, want 2", len(whole))
			}
			if !whole[0].IsKeyframe || whole[1].IsKeyframe {
				t.Fatalf("keyframe flags = (%v, %v), want (true, false)", whole[0].IsKeyframe, whole[1].IsKeyframe)
			}

			// Feed 1 byte at a time (worst-case split across 3-byte start codes) and 2 bytes at a time.
			for _, step := range []int{1, 2, 5} {
				sp, err := NewAnnexBSplitter(codec)
				if err != nil {
					t.Fatal(err)
				}
				var got []AccessUnit
				for off := 0; off < len(stream); off += step {
					end := min(len(stream), off+step)
					got = append(got, sp.Feed(stream[off:end])...)
				}
				got = append(got, sp.Flush()...)
				if len(got) != 2 {
					t.Fatalf("step=%d got %d AUs, want 2", step, len(got))
				}
				if !bytes.Equal(got[0].Data, whole[0].Data) || !bytes.Equal(got[1].Data, whole[1].Data) {
					t.Fatalf("step=%d AU mismatch against whole-slice split", step)
				}
			}
		})
	}
}

func TestFECUnevenShardsZeroLenAndMaxParityBurstBoundary(t *testing.T) {
	pool := NewPacketPool(1024)
	enc := NewFECEncoder()
	dec := NewFECDecoder()

	// Uneven lengths: 0, 1, 3, 7, 17, 63, 255, 1160 bytes across K=25 shards.
	lengths := []int{0, 1, 3, 7, 17, 63, 255, 1160}
	const k = 25
	pkts := make([]*PooledPacket, k)
	orig := make([][]byte, k)
	for i := 0; i < k; i++ {
		n := lengths[i%len(lengths)]
		pkt := pool.Acquire()
		pkt.Header.SequenceNumber = uint16(2000 + i)
		pkt.Header.Timestamp = 90000
		pkt.Header.Marker = (i == k-1)
		pkt.PayloadLen = n
		for j := 0; j < n; j++ {
			pkt.Buf[j] = byte((i*29 + j*13 + 3) & 0xFF)
		}
		pkts[i] = pkt
		orig[i] = append([]byte(nil), pkt.Payload()...)
	}

	// 25% loss rate -> M = min(16, ceil(25 * 0.25 * 1.5)) = 10 parity shards.
	parity, err := enc.EncodeInto(77, 2000, pkts, 0.25, pool, nil)
	if err != nil {
		t.Fatalf("EncodeInto: %v", err)
	}
	m := len(parity)
	if m < 4 || m > MaxFECParityShards {
		t.Fatalf("unexpected parity count M = %d", m)
	}

	// Drop M consecutive shards (burst starting at index 0, which includes a 0-len shard at 0 and 1160-len shard at 7).
	for i := 0; i < m; i++ {
		pkts[i].Release()
		pkts[i] = nil
	}
	rec, err := dec.RecoverInto(2000, pkts, k, parity, pool)
	if err != nil || rec != m {
		t.Fatalf("RecoverInto(burst M=%d) = (%d, %v), want (%d, nil)", m, rec, err, m)
	}
	for i := 0; i < m; i++ {
		if !bytes.Equal(pkts[i].Payload(), orig[i]) {
			t.Fatalf("recovered uneven shard %d mismatch: got len=%d want len=%d", i, pkts[i].PayloadLen, len(orig[i]))
		}
	}

	// Probe present 0-byte shard (index 0 present with PayloadLen=0) while index 1 is missing.
	// This specifically tests whether PayloadLen==0 present packets are distinguished from nil missing packets.
	pkts[1].Release()
	pkts[1] = nil
	rec0, err := dec.RecoverInto(2000, pkts, k, parity, pool)
	if err != nil || rec0 != 1 {
		t.Fatalf("RecoverInto(present 0-len pkt[0] + missing pkt[1]) = (%d, %v), want (1, nil)", rec0, err)
	}
	if pkts[1] == nil || !bytes.Equal(pkts[1].Payload(), orig[1]) {
		t.Fatalf("pkt[1] not recovered properly when pkt[0] has PayloadLen=0")
	}

	// Drop M+1 shards -> must cleanly return ErrFECInsufficientParity without panic.
	for i := 0; i <= m; i++ {
		pkts[i].Release()
		pkts[i] = nil
	}
	if _, err := dec.RecoverInto(2000, pkts, k, parity, pool); !errors.Is(err, ErrFECInsufficientParity) {
		t.Fatalf("RecoverInto(M+1=%d losses) err = %v, want ErrFECInsufficientParity", m+1, err)
	}

	ReleaseAll(pkts)
	ReleaseAll(parity)
	if pool.Available() != 1024 {
		t.Fatalf("pool leak: avail = %d, want 1024", pool.Available())
	}
}

func TestPacketPoolConcurrentAcquireReleaseAndRecovery(t *testing.T) {
	const capacity = 64
	pool := NewPacketPool(capacity)

	// Phase 1: exhaust pool and verify OverflowAllocs, then full recovery and 0 extra allocs in steady state.
	held := make([]*PooledPacket, capacity)
	for i := range held {
		held[i] = pool.Acquire()
	}
	if pool.Available() != 0 {
		t.Fatalf("Available = %d, want 0", pool.Available())
	}
	ov1 := pool.Acquire()
	ov2 := pool.Acquire()
	if pool.OverflowAllocs() != 2 {
		t.Fatalf("OverflowAllocs = %d, want 2", pool.OverflowAllocs())
	}
	ov1.Release()
	ov2.Release()
	firstHeld := held[0]
	ReleaseAll(held)
	firstHeld.Release() // safe double-release no-op while single-owner
	if pool.Available() != capacity {
		t.Fatalf("Available after recovery = %d, want %d", pool.Available(), capacity)
	}

	// Steady state 0 allocs/op after recovery.
	p, err := NewPacketizer(protocol.VideoCodecH264, 120)
	if err != nil {
		t.Fatal(err)
	}
	frame := append([]byte{0x00, 0x00, 0x00, 0x01, 0x65, 0x88}, make([]byte, 4096)...)
	dst := make([]*PooledPacket, 0, 16)
	allocs := testing.AllocsPerRun(50, func() {
		out, err := p.PacketizeInto(protocol.VideoCodecH264, frame, RTPMTU, pool, dst[:0])
		if err != nil {
			t.Fatal(err)
		}
		ReleaseAll(out)
		dst = out[:0]
	})
	if allocs != 0 {
		t.Fatalf("steady-state allocs after overflow recovery = %v, want 0", allocs)
	}
	if pool.OverflowAllocs() != 2 {
		t.Fatalf("unexpected additional OverflowAllocs during steady state: %d", pool.OverflowAllocs())
	}

	// Phase 2: concurrent Acquire/Release under -race.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				batch := make([]*PooledPacket, 12)
				for j := range batch {
					pkt := pool.Acquire()
					pkt.PayloadLen = 100
					pkt.Buf[0] = byte(j)
					batch[j] = pkt
				}
				ReleaseAll(batch)
				ReleaseAll(batch) // idempotent on cleared slice
			}
		}()
	}
	wg.Wait()
	if pool.Available() != capacity {
		t.Fatalf("pool leak after concurrent stress: avail = %d, want %d", pool.Available(), capacity)
	}
}
