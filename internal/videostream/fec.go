package videostream

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	FECVersion         uint8 = 1
	FECModeXOR         uint8 = 0
	FECModeRS          uint8 = 1
	FECHeaderSize            = 12
	FECPayloadTypeNum  uint8 = 112
	FECFlagLastBlock   uint8 = 0x01
	MaxFECDataShards         = 240
	MaxFECParityShards       = 16
)

var (
	ErrFECInvalidHeader      = errors.New("invalid FEC packet header")
	ErrFECInsufficientParity = errors.New("insufficient FEC parity shards for recovery")
	ErrFECCorruptedShard     = errors.New("corrupted FEC shard length")
	ErrFECFrameIDMismatch    = errors.New("mismatched FEC frame ID")
)

// FECPacketHeader is the 12-byte wire header prepended to PT 112 FEC packets:
// Version(1B)=1 | Mode(1B: 0=XOR, 1=RS) | FrameID(u16) | BaseSeq(u16) |
// DataCount K(u8) | ParityCount M(u8) | ShardIdx(u8) | Reserved(1B) | PayloadLen(u16)
type FECPacketHeader struct {
	Version     uint8
	Mode        uint8
	FrameID     uint16
	BaseSeq     uint16
	DataCount   uint8
	ParityCount uint8
	ShardIdx    uint8
	Reserved    uint8
	PayloadLen  uint16
}

// MarshalTo serializes h into dst[:12] in big-endian byte order.
func (h FECPacketHeader) MarshalTo(dst []byte) error {
	if len(dst) < FECHeaderSize {
		return ErrFECInvalidHeader
	}
	dst[0] = h.Version
	dst[1] = h.Mode
	binary.BigEndian.PutUint16(dst[2:4], h.FrameID)
	binary.BigEndian.PutUint16(dst[4:6], h.BaseSeq)
	dst[6] = h.DataCount
	dst[7] = h.ParityCount
	dst[8] = h.ShardIdx
	dst[9] = h.Reserved
	binary.BigEndian.PutUint16(dst[10:12], h.PayloadLen)
	return nil
}

// ParseFECPacketHeader decodes the 12-byte FECPacketHeader from src.
func ParseFECPacketHeader(src []byte) (FECPacketHeader, error) {
	if len(src) < FECHeaderSize {
		return FECPacketHeader{}, ErrFECInvalidHeader
	}
	h := FECPacketHeader{
		Version:     src[0],
		Mode:        src[1],
		FrameID:     binary.BigEndian.Uint16(src[2:4]),
		BaseSeq:     binary.BigEndian.Uint16(src[4:6]),
		DataCount:   src[6],
		ParityCount: src[7],
		ShardIdx:    src[8],
		Reserved:    src[9],
		PayloadLen:  binary.BigEndian.Uint16(src[10:12]),
	}
	if h.Version != FECVersion || (h.Mode != FECModeXOR && h.Mode != FECModeRS) || h.DataCount == 0 || h.ParityCount == 0 {
		return FECPacketHeader{}, ErrFECInvalidHeader
	}
	if h.ParityCount > MaxFECParityShards || h.ShardIdx >= h.ParityCount {
		return FECPacketHeader{}, ErrFECInvalidHeader
	}
	if int(h.DataCount) > MaxFECDataShards {
		return FECPacketHeader{}, ErrFECInvalidHeader
	}
	return h, nil
}

// AdaptiveFECParams returns the FEC mode (XOR or Cauchy RS) and parity shard
// count M for dataCount data shards at the observed packet lossRate (0.0..1.0).
func AdaptiveFECParams(dataCount int, lossRate float64) (mode uint8, parityCount int) {
	if dataCount <= 0 {
		return FECModeXOR, 0
	}
	if lossRate <= 0.01 || dataCount <= 4 {
		return FECModeXOR, 1
	}
	if lossRate > 1.0 {
		lossRate = 1.0
	}
	m := int(math.Ceil(float64(dataCount) * lossRate * 1.5))
	if m < 2 {
		m = 2
	}
	if m > MaxFECParityShards {
		m = MaxFECParityShards
	}
	return FECModeRS, m
}

// AdaptiveFECParamsWithMinParity returns the FEC mode and parity shard count M
// for dataCount data shards, ensuring at least minParity shards (promoting to
// Reed-Solomon whenever M >= 2, e.g. for keyframes or post-PLI-storm recovery).
func AdaptiveFECParamsWithMinParity(dataCount int, lossRate float64, minParity int) (mode uint8, parityCount int) {
	if dataCount <= 0 {
		return FECModeXOR, 0
	}
	mode, m := AdaptiveFECParams(dataCount, lossRate)
	if minParity > m {
		m = minParity
		if m > MaxFECParityShards {
			m = MaxFECParityShards
		}
		if m >= 2 {
			mode = FECModeRS
		}
	}
	return mode, m
}

func cauchyCoeff(parityRow, dataCol int) byte {
	// parityRow in [0..15], dataCol in [0..239] -> 255-dataCol in [16..255].
	// Evaluation points are strictly disjoint in GF(2^8).
	return gfInv(byte(parityRow) ^ byte(255-dataCol))
}

// FECEncoder computes adaptive XOR or systematic Cauchy Reed-Solomon parity
// shards with zero steady-state heap allocations.
type FECEncoder struct {
	parityBufs [MaxFECParityShards][maxPooledPacketBytes]byte
	seq        uint16
}

// NewFECEncoder constructs an FECEncoder with pre-allocated parity workspace.
func NewFECEncoder() *FECEncoder {
	return &FECEncoder{}
}

// EncodeInto generates FEC parity packets for dataPackets into dst[:0],
// acquiring parity packet buffers from pool.
func (e *FECEncoder) EncodeInto(frameID, baseSeq uint16, dataPackets []*PooledPacket, lossRate float64, pool *PacketPool, dst []*PooledPacket) ([]*PooledPacket, error) {
	return e.EncodeBlockInto(frameID, baseSeq, dataPackets, true, lossRate, 0, pool, dst)
}

// EncodeBlockInto generates FEC parity packets for one FEC block (or full
// frame slice) into dst[:0], enforcing at least minParity parity shards per
// block (promoting to Cauchy RS when parityCount >= 2). When interleaving
// multi-block keyframes, pass isLastBlock=true only for the final block so
// Marker recovery remains exact. Zero steady-state heap allocations.
func (e *FECEncoder) EncodeBlockInto(frameID, baseSeq uint16, dataPackets []*PooledPacket, isLastBlock bool, lossRate float64, minParity int, pool *PacketPool, dst []*PooledPacket) ([]*PooledPacket, error) {
	out := dst[:0]
	totalK := len(dataPackets)
	if totalK == 0 {
		return out, nil
	}

	var ts uint32
	if dataPackets[0] != nil {
		ts = dataPackets[0].Header.Timestamp
	}

	for blockStart := 0; blockStart < totalK; blockStart += MaxFECDataShards {
		blockEnd := blockStart + MaxFECDataShards
		if blockEnd > totalK {
			blockEnd = totalK
		}
		k := blockEnd - blockStart
		mode, m := AdaptiveFECParamsWithMinParity(k, lossRate, minParity)
		if m <= 0 {
			continue
		}

		maxDataLen := 0
		for i := blockStart; i < blockEnd; i++ {
			if dataPackets[i] != nil && dataPackets[i].PayloadLen > maxDataLen {
				maxDataLen = dataPackets[i].PayloadLen
			}
		}
		shardLen := 2 + maxDataLen
		if FECHeaderSize+shardLen > maxPooledPacketBytes {
			return out, fmt.Errorf("FEC shard size %d exceeds max packet size %d", FECHeaderSize+shardLen, maxPooledPacketBytes)
		}

		for r := 0; r < m; r++ {
			clear(e.parityBufs[r][:shardLen])
		}

		if mode == FECModeXOR {
			pbuf := e.parityBufs[0][:shardLen]
			for c := 0; c < k; c++ {
				var payload []byte
				if pkt := dataPackets[blockStart+c]; pkt != nil {
					payload = pkt.Payload()
				}
				pbuf[0] ^= byte(len(payload) >> 8)
				pbuf[1] ^= byte(len(payload))
				if len(payload) > 0 {
					xorBytes(pbuf[2:2+len(payload)], payload)
				}
			}
		} else {
			for c := 0; c < k; c++ {
				var payload []byte
				if pkt := dataPackets[blockStart+c]; pkt != nil {
					payload = pkt.Payload()
				}
				lenHi := byte(len(payload) >> 8)
				lenLo := byte(len(payload))
				for r := 0; r < m; r++ {
					coeff := cauchyCoeff(r, c)
					pbuf := e.parityBufs[r][:shardLen]
					pbuf[0] ^= gfMul(coeff, lenHi)
					pbuf[1] ^= gfMul(coeff, lenLo)
					if len(payload) > 0 {
						gfMulSliceAdd(pbuf[2:2+len(payload)], payload, coeff)
					}
				}
			}
		}

		blockBaseSeq := baseSeq + uint16(blockStart)
		var blockFlags uint8
		finalBlock := isLastBlock && blockEnd == totalK
		if finalBlock {
			blockFlags |= FECFlagLastBlock
		}
		for r := 0; r < m; r++ {
			e.seq++
			pkt := pool.Acquire()
			pkt.Header.Version = 2
			pkt.Header.PayloadType = FECPayloadTypeNum
			pkt.Header.SequenceNumber = e.seq
			pkt.Header.Timestamp = ts
			pkt.Header.Marker = (finalBlock && r == m-1)
			pkt.Header.Extension = false
			pkt.Header.Extensions = nil

			hdr := FECPacketHeader{
				Version:     FECVersion,
				Mode:        mode,
				FrameID:     frameID,
				BaseSeq:     blockBaseSeq,
				DataCount:   uint8(k),
				ParityCount: uint8(m),
				ShardIdx:    uint8(r),
				Reserved:    blockFlags,
				PayloadLen:  uint16(shardLen),
			}
			_ = hdr.MarshalTo(pkt.Buf[:FECHeaderSize])
			copy(pkt.Buf[FECHeaderSize:FECHeaderSize+shardLen], e.parityBufs[r][:shardLen])
			pkt.PayloadLen = FECHeaderSize + shardLen
			out = append(out, pkt)
		}
	}
	return out, nil
}

// EncodeRawInto encodes raw dataShards into caller-provided dst parity buffers
// (each with capacity >= FECHeaderSize+2+maxDataLen) and returns the number of
// parity packets written. Zero heap allocations in steady state.
func (e *FECEncoder) EncodeRawInto(frameID, baseSeq uint16, dataShards [][]byte, lossRate float64, dst [][]byte) (int, error) {
	totalK := len(dataShards)
	if totalK == 0 {
		return 0, nil
	}
	written := 0
	for blockStart := 0; blockStart < totalK; blockStart += MaxFECDataShards {
		blockEnd := blockStart + MaxFECDataShards
		if blockEnd > totalK {
			blockEnd = totalK
		}
		k := blockEnd - blockStart
		mode, m := AdaptiveFECParams(k, lossRate)
		if m <= 0 {
			continue
		}
		if written+m > len(dst) {
			return written, fmt.Errorf("FEC dst slice length %d too small for %d parity packets", len(dst), written+m)
		}

		maxDataLen := 0
		for i := blockStart; i < blockEnd; i++ {
			if len(dataShards[i]) > maxDataLen {
				maxDataLen = len(dataShards[i])
			}
		}
		shardLen := 2 + maxDataLen
		if FECHeaderSize+shardLen > maxPooledPacketBytes {
			return written, fmt.Errorf("FEC shard size %d exceeds max packet size %d", FECHeaderSize+shardLen, maxPooledPacketBytes)
		}

		for r := 0; r < m; r++ {
			clear(e.parityBufs[r][:shardLen])
		}

		if mode == FECModeXOR {
			pbuf := e.parityBufs[0][:shardLen]
			for c := 0; c < k; c++ {
				payload := dataShards[blockStart+c]
				pbuf[0] ^= byte(len(payload) >> 8)
				pbuf[1] ^= byte(len(payload))
				if len(payload) > 0 {
					xorBytes(pbuf[2:2+len(payload)], payload)
				}
			}
		} else {
			for c := 0; c < k; c++ {
				payload := dataShards[blockStart+c]
				lenHi := byte(len(payload) >> 8)
				lenLo := byte(len(payload))
				for r := 0; r < m; r++ {
					coeff := cauchyCoeff(r, c)
					pbuf := e.parityBufs[r][:shardLen]
					pbuf[0] ^= gfMul(coeff, lenHi)
					pbuf[1] ^= gfMul(coeff, lenLo)
					if len(payload) > 0 {
						gfMulSliceAdd(pbuf[2:2+len(payload)], payload, coeff)
					}
				}
			}
		}

		blockBaseSeq := baseSeq + uint16(blockStart)
		var blockFlags uint8
		if blockEnd == totalK {
			blockFlags |= FECFlagLastBlock
		}
		for r := 0; r < m; r++ {
			outBuf := dst[written]
			if cap(outBuf) < FECHeaderSize+shardLen {
				return written, fmt.Errorf("FEC dst[%d] capacity %d < needed %d", written, cap(outBuf), FECHeaderSize+shardLen)
			}
			outBuf = outBuf[:FECHeaderSize+shardLen]
			hdr := FECPacketHeader{
				Version:     FECVersion,
				Mode:        mode,
				FrameID:     frameID,
				BaseSeq:     blockBaseSeq,
				DataCount:   uint8(k),
				ParityCount: uint8(m),
				ShardIdx:    uint8(r),
				Reserved:    blockFlags,
				PayloadLen:  uint16(shardLen),
			}
			_ = hdr.MarshalTo(outBuf[:FECHeaderSize])
			copy(outBuf[FECHeaderSize:], e.parityBufs[r][:shardLen])
			dst[written] = outBuf
			written++
		}
	}
	return written, nil
}

// FECDecoder recovers missing data shards from XOR or Cauchy Reed-Solomon
// parity packets using pre-allocated Gaussian elimination workspace (0 allocs/op).
type FECDecoder struct {
	rhs              [MaxFECParityShards][maxPooledPacketBytes]byte
	recovered        [MaxFECParityShards][maxPooledPacketBytes]byte
	aug              [MaxFECParityShards][2 * MaxFECParityShards]byte
	missingIdx       [MaxFECDataShards]int
	presentParityIdx [MaxFECParityShards]int
	parityShards     [MaxFECParityShards][]byte
	paritySeen       [MaxFECParityShards]bool
	blockData        [MaxFECDataShards][]byte
}

// NewFECDecoder constructs an FECDecoder with pre-allocated recovery buffers.
func NewFECDecoder() *FECDecoder {
	return &FECDecoder{}
}

// RecoverInto recovers any nil slots in dataPackets[:dataCount] using
// parityPackets, acquiring replacement PooledPacket buffers from pool.
// Returns the number of recovered data packets.
func (d *FECDecoder) RecoverInto(baseSeq uint16, dataPackets []*PooledPacket, dataCount int, parityPackets []*PooledPacket, pool *PacketPool) (int, error) {
	if dataCount <= 0 || len(dataPackets) < dataCount {
		return 0, nil
	}

	hasMissing := false
	var sampleTS uint32
	for i := 0; i < dataCount; i++ {
		if dataPackets[i] == nil {
			hasMissing = true
		} else if sampleTS == 0 {
			sampleTS = dataPackets[i].Header.Timestamp
		}
	}
	if !hasMissing {
		return 0, nil
	}

	totalRecovered := 0
	var (
		hasExpectedFrameID bool
		expectedFrameID    uint16
	)
	for blockStart := 0; blockStart < dataCount; blockStart += MaxFECDataShards {
		blockEnd := blockStart + MaxFECDataShards
		if blockEnd > dataCount {
			blockEnd = dataCount
		}
		k := blockEnd - blockStart
		blockBaseSeq := baseSeq + uint16(blockStart)

		blockMissing := 0
		for c := 0; c < k; c++ {
			pkt := dataPackets[blockStart+c]
			if pkt == nil {
				d.blockData[c] = nil
				blockMissing++
			} else if pkt.PayloadLen <= 0 {
				d.blockData[c] = pkt.Buf[:0]
			} else {
				d.blockData[c] = pkt.Payload()
			}
		}
		if blockMissing == 0 {
			continue
		}

		// Collect parity packets matching this block and require consistent FrameID.
		clear(d.paritySeen[:])
		var (
			blockFrameID  uint16
			blockMode     uint8
			blockM        uint8
			blockShardLen int
			parityCount   int
		)
		for _, pp := range parityPackets {
			if pp == nil || pp.PayloadLen < FECHeaderSize {
				continue
			}
			hdr, err := ParseFECPacketHeader(pp.Payload())
			if err != nil {
				continue
			}
			if hdr.BaseSeq != blockBaseSeq || int(hdr.DataCount) != k {
				continue
			}
			sLen := int(hdr.PayloadLen)
			if sLen < 2 || FECHeaderSize+sLen > pp.PayloadLen || sLen > maxPooledPacketBytes {
				continue
			}
			if hasExpectedFrameID && hdr.FrameID != expectedFrameID {
				return totalRecovered, ErrFECFrameIDMismatch
			}
			if parityCount == 0 {
				blockFrameID = hdr.FrameID
				blockMode = hdr.Mode
				blockM = hdr.ParityCount
				blockShardLen = sLen
			} else if hdr.FrameID != blockFrameID {
				return totalRecovered, ErrFECFrameIDMismatch
			} else if hdr.Mode != blockMode || hdr.ParityCount != blockM || sLen != blockShardLen {
				continue
			}
			if !d.paritySeen[hdr.ShardIdx] {
				d.paritySeen[hdr.ShardIdx] = true
				d.parityShards[hdr.ShardIdx] = pp.Buf[FECHeaderSize : FECHeaderSize+sLen]
				parityCount++
			}
		}

		if parityCount == 0 || blockMissing > parityCount {
			return totalRecovered, ErrFECInsufficientParity
		}
		if !hasExpectedFrameID {
			hasExpectedFrameID = true
			expectedFrameID = blockFrameID
		}

		if err := d.recoverBlock(blockMode, k, int(blockM), blockShardLen); err != nil {
			return totalRecovered, err
		}

		for j := 0; j < blockMissing; j++ {
			c := d.missingIdx[j]
			recBuf := d.recovered[j][:blockShardLen]
			origLen := int(binary.BigEndian.Uint16(recBuf[:2]))
			if origLen > blockShardLen-2 {
				return totalRecovered, ErrFECCorruptedShard
			}
			pkt := pool.Acquire()
			pkt.Header.Version = 2
			pkt.Header.SequenceNumber = blockBaseSeq + uint16(c)
			pkt.Header.Timestamp = sampleTS
			pkt.Header.Marker = (blockStart+c == dataCount-1)
			pkt.Header.Extension = false
			pkt.Header.Extensions = nil
			if origLen > 0 {
				copy(pkt.Buf[:origLen], recBuf[2:2+origLen])
			}
			pkt.PayloadLen = origLen
			dataPackets[blockStart+c] = pkt
			totalRecovered++
		}
	}

	return totalRecovered, nil
}

// RecoverRawInto recovers any nil entries in dataShards using parityPackets
// (each 12-byte FECPacketHeader + parity bytes), writing recovered payloads into
// dst[i] (sliced from dst[i][:origLen] when capacity allows). Zero allocs/op.
func (d *FECDecoder) RecoverRawInto(baseSeq uint16, dataShards [][]byte, parityPackets [][]byte, dst [][]byte) (int, error) {
	dataCount := len(dataShards)
	if dataCount == 0 {
		return 0, nil
	}
	if len(dst) < dataCount {
		return 0, fmt.Errorf("FEC dst length %d < dataCount %d", len(dst), dataCount)
	}

	totalRecovered := 0
	var (
		hasExpectedFrameID bool
		expectedFrameID    uint16
	)
	for blockStart := 0; blockStart < dataCount; blockStart += MaxFECDataShards {
		blockEnd := blockStart + MaxFECDataShards
		if blockEnd > dataCount {
			blockEnd = dataCount
		}
		k := blockEnd - blockStart
		blockBaseSeq := baseSeq + uint16(blockStart)

		blockMissing := 0
		for c := 0; c < k; c++ {
			d.blockData[c] = dataShards[blockStart+c]
			if d.blockData[c] == nil {
				blockMissing++
			}
		}
		if blockMissing == 0 {
			continue
		}

		clear(d.paritySeen[:])
		var (
			blockFrameID  uint16
			blockMode     uint8
			blockM        uint8
			blockShardLen int
			parityCount   int
		)
		for _, raw := range parityPackets {
			if len(raw) < FECHeaderSize {
				continue
			}
			hdr, err := ParseFECPacketHeader(raw)
			if err != nil {
				continue
			}
			if hdr.BaseSeq != blockBaseSeq || int(hdr.DataCount) != k {
				continue
			}
			sLen := int(hdr.PayloadLen)
			if sLen < 2 || FECHeaderSize+sLen > len(raw) || sLen > maxPooledPacketBytes {
				continue
			}
			if hasExpectedFrameID && hdr.FrameID != expectedFrameID {
				return totalRecovered, ErrFECFrameIDMismatch
			}
			if parityCount == 0 {
				blockFrameID = hdr.FrameID
				blockMode = hdr.Mode
				blockM = hdr.ParityCount
				blockShardLen = sLen
			} else if hdr.FrameID != blockFrameID {
				return totalRecovered, ErrFECFrameIDMismatch
			} else if hdr.Mode != blockMode || hdr.ParityCount != blockM || sLen != blockShardLen {
				continue
			}
			if !d.paritySeen[hdr.ShardIdx] {
				d.paritySeen[hdr.ShardIdx] = true
				d.parityShards[hdr.ShardIdx] = raw[FECHeaderSize : FECHeaderSize+sLen]
				parityCount++
			}
		}

		if parityCount == 0 || blockMissing > parityCount {
			return totalRecovered, ErrFECInsufficientParity
		}
		if !hasExpectedFrameID {
			hasExpectedFrameID = true
			expectedFrameID = blockFrameID
		}

		if err := d.recoverBlock(blockMode, k, int(blockM), blockShardLen); err != nil {
			return totalRecovered, err
		}

		for j := 0; j < blockMissing; j++ {
			c := d.missingIdx[j]
			recBuf := d.recovered[j][:blockShardLen]
			origLen := int(binary.BigEndian.Uint16(recBuf[:2]))
			if origLen > blockShardLen-2 {
				return totalRecovered, ErrFECCorruptedShard
			}
			idx := blockStart + c
			outBuf := dst[idx]
			if cap(outBuf) >= origLen {
				outBuf = outBuf[:origLen]
			} else {
				outBuf = make([]byte, origLen)
			}
			if origLen > 0 {
				copy(outBuf, recBuf[2:2+origLen])
			}
			dst[idx] = outBuf
			dataShards[idx] = outBuf
			totalRecovered++
		}
	}

	return totalRecovered, nil
}

func (d *FECDecoder) recoverBlock(mode uint8, k, m, shardLen int) error {
	missingCount := 0
	for c := 0; c < k; c++ {
		if d.blockData[c] == nil {
			d.missingIdx[missingCount] = c
			missingCount++
		}
	}
	if missingCount == 0 {
		return nil
	}

	if mode == FECModeXOR {
		if missingCount > 1 || !d.paritySeen[0] {
			return ErrFECInsufficientParity
		}
		dst := d.recovered[0][:shardLen]
		copy(dst, d.parityShards[0][:shardLen])
		for c := 0; c < k; c++ {
			payload := d.blockData[c]
			if payload == nil {
				continue
			}
			if len(payload) > shardLen-2 {
				return ErrFECCorruptedShard
			}
			dst[0] ^= byte(len(payload) >> 8)
			dst[1] ^= byte(len(payload))
			if len(payload) > 0 {
				xorBytes(dst[2:2+len(payload)], payload)
			}
		}
		return nil
	}

	// Cauchy Reed-Solomon: select the first missingCount received parity shards.
	collected := 0
	for p := 0; p < m && collected < missingCount; p++ {
		if d.paritySeen[p] {
			d.presentParityIdx[collected] = p
			collected++
		}
	}
	if collected < missingCount {
		return ErrFECInsufficientParity
	}

	// Build RHS = parity[p_r] ^ sum_{present c} G[p_r][c] * data[c]
	// and L x L Cauchy submatrix A[r][j] = G[p_r][missing[j]].
	L := missingCount
	for r := 0; r < L; r++ {
		pRow := d.presentParityIdx[r]
		rhs := d.rhs[r][:shardLen]
		copy(rhs, d.parityShards[pRow][:shardLen])
		for c := 0; c < k; c++ {
			payload := d.blockData[c]
			if payload == nil {
				continue
			}
			if len(payload) > shardLen-2 {
				return ErrFECCorruptedShard
			}
			coeff := cauchyCoeff(pRow, c)
			rhs[0] ^= gfMul(coeff, byte(len(payload)>>8))
			rhs[1] ^= gfMul(coeff, byte(len(payload)))
			if len(payload) > 0 {
				gfMulSliceAdd(rhs[2:2+len(payload)], payload, coeff)
			}
		}

		for j := 0; j < L; j++ {
			d.aug[r][j] = cauchyCoeff(pRow, d.missingIdx[j])
			if r == j {
				d.aug[r][L+j] = 1
			} else {
				d.aug[r][L+j] = 0
			}
		}
	}

	// Gaussian elimination on L x 2L augmented matrix over GF(2^8).
	cols := 2 * L
	for col := 0; col < L; col++ {
		pivot := -1
		for r := col; r < L; r++ {
			if d.aug[r][col] != 0 {
				pivot = r
				break
			}
		}
		if pivot < 0 {
			return ErrFECInsufficientParity
		}
		if pivot != col {
			for k := col; k < cols; k++ {
				d.aug[col][k], d.aug[pivot][k] = d.aug[pivot][k], d.aug[col][k]
			}
		}
		invP := gfInv(d.aug[col][col])
		if invP != 1 {
			for k := col; k < cols; k++ {
				d.aug[col][k] = gfMul(d.aug[col][k], invP)
			}
		}
		for r := 0; r < L; r++ {
			if r == col {
				continue
			}
			factor := d.aug[r][col]
			if factor == 0 {
				continue
			}
			for k := col; k < cols; k++ {
				d.aug[r][k] ^= gfMul(factor, d.aug[col][k])
			}
		}
	}

	// Recover each missing data shard j: recovered[j] = sum_r invA[j][r] * rhs[r].
	for j := 0; j < L; j++ {
		rec := d.recovered[j][:shardLen]
		clear(rec)
		for r := 0; r < L; r++ {
			gfMulSliceAdd(rec, d.rhs[r][:shardLen], d.aug[j][L+r])
		}
	}
	return nil
}
