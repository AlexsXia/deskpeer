package videostream

import (
	"fmt"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	RTPMTU               = 1160
	rtpClockRate         = 90000
	maxIdleTimestampJump = 90000
)

type Packetizer struct {
	codec             protocol.VideoCodec
	payloader         rtp.Payloader
	sequence          uint16
	timestamp         uint32
	step              uint32
	vp8PictureID      uint16
	vp9PictureID      uint16
	now               func() time.Time
	lastFrameAt       time.Time
	baseTime          time.Time
	baseTimestamp     uint32
	hasWallclock      bool
	playoutDelayExtID uint8
}

func NewPacketizer(codec protocol.VideoCodec, fps int) (*Packetizer, error) {
	if fps <= 0 {
		fps = 30
	}
	norm := protocol.NormalizeVideoCodec(codec)
	p := &Packetizer{
		codec: norm,
		step:  uint32(rtpClockRate / fps),
		now:   time.Now,
	}
	switch norm {
	case protocol.VideoCodecVP9:
		p.payloader = &codecs.VP9Payloader{}
	case protocol.VideoCodecVP8:
		p.payloader = &codecs.VP8Payloader{EnablePictureID: true}
	case protocol.VideoCodecAV1:
		p.payloader = &codecs.AV1Payloader{}
	case protocol.VideoCodecH264, protocol.VideoCodecHEVC:
		// Handled natively by the scratch-backed Annex-B packetizer.
	default:
		return nil, fmt.Errorf("unsupported RTP codec %q", codec)
	}
	return p, nil
}

func (p *Packetizer) SetFPS(fps int) {
	if fps <= 0 {
		fps = 30
	}
	p.step = uint32(rtpClockRate / fps)
}

// SetPlayoutDelayExtID configures the negotiated RFC 5285 1-byte header
// extension ID for http://www.webrtc.org/experiments/rtp-hdrext/playout-delay.
// When non-zero (1..14), outgoing RTP packets carry a 3-byte zero playout
// delay (min=0, max=0) requesting minimum jitter-buffer latency on WebRTC receivers.
func (p *Packetizer) SetPlayoutDelayExtID(id uint8) {
	if id > 14 {
		id = 0
	}
	p.playoutDelayExtID = id
}

func (p *Packetizer) Packetize(frame []byte) []*rtp.Packet {
	out := p.buildPackets(frame)
	p.timestamp += p.step
	return out
}

func durationTo90kHzTicks(d time.Duration) uint32 {
	if d <= 0 {
		return 0
	}
	sec := int64(d / time.Second)
	nsec := int64(d % time.Second)
	return uint32(sec*rtpClockRate + nsec*rtpClockRate/int64(time.Second))
}

func (p *Packetizer) advanceWallclockTimestamp(now time.Time) bool {
	if now.IsZero() {
		return false
	}
	if !p.hasWallclock {
		p.baseTime = now
		p.baseTimestamp = p.timestamp
		p.lastFrameAt = now
		p.hasWallclock = true
		return true
	}
	gap := now.Sub(p.lastFrameAt)
	switch {
	case gap < 0:
		// Clock stepped backwards; keep timestamps strictly monotonic without regressing lastFrameAt.
		p.timestamp++
	case gap > time.Second:
		// Cap idle timestamp jump at 1s (90000 ticks) and re-anchor epoch to prevent future catch-up jumps.
		p.timestamp += maxIdleTimestampJump
		p.baseTime = now
		p.baseTimestamp = p.timestamp
		p.lastFrameAt = now
	default:
		ts := p.baseTimestamp + durationTo90kHzTicks(now.Sub(p.baseTime))
		delta := int32(ts - p.timestamp)
		if delta <= 0 {
			ts = p.timestamp + 1
		} else if delta > maxIdleTimestampJump {
			ts = p.timestamp + maxIdleTimestampJump
			p.baseTime = now
			p.baseTimestamp = ts
		}
		p.timestamp = ts
		p.lastFrameAt = now
	}
	return true
}

// PacketizeAt timestamps each frame anchored to a fixed wall-clock epoch
// (90 kHz clock) so micro-bursts (< 2 ms) never accumulate synthetic step
// drift while idle gaps (> 1 s) remain capped at 90000 ticks per frame.
func (p *Packetizer) PacketizeAt(frame []byte, now time.Time) []*rtp.Packet {
	if !p.advanceWallclockTimestamp(now) {
		out := p.buildPackets(frame)
		if len(out) > 0 {
			p.timestamp += p.step
		}
		return out
	}
	return p.buildPackets(frame)
}

func (p *Packetizer) buildPackets(frame []byte) []*rtp.Packet {
	if p.payloader == nil {
		// H.264 / HEVC: use native Annex-B packetizer into heap packets.
		pooled, err := p.packetizeFrameInto(p.codec, frame, RTPMTU, nil, nil)
		if err != nil || len(pooled) == 0 {
			return nil
		}
		out := make([]*rtp.Packet, len(pooled))
		for i, pp := range pooled {
			payload := make([]byte, pp.PayloadLen)
			copy(payload, pp.Payload())
			pkt := &rtp.Packet{
				Header:  pp.Header,
				Payload: payload,
			}
			if p.playoutDelayExtID > 0 {
				var zeroPlayoutDelay [3]byte
				pkt.Header.Extensions = nil
				_ = pkt.Header.SetExtension(p.playoutDelayExtID, zeroPlayoutDelay[:])
			}
			out[i] = pkt
		}
		return out
	}
	payloads := p.payloader.Payload(RTPMTU, frame)
	out := make([]*rtp.Packet, 0, len(payloads))
	markerAt := len(payloads) - 1
	for index, payload := range payloads {
		p.sequence++
		pkt := &rtp.Packet{
			Header: rtp.Header{
				Version:        2,
				SequenceNumber: p.sequence,
				Timestamp:      p.timestamp,
				Marker:         index == markerAt,
			},
			Payload: payload,
		}
		if p.playoutDelayExtID > 0 {
			var zeroPlayoutDelay [3]byte
			_ = pkt.Header.SetExtension(p.playoutDelayExtID, zeroPlayoutDelay[:])
		}
		out = append(out, pkt)
	}
	return out
}

// PacketizeInto packetizes frame for codec directly into pre-allocated
// PooledPacket buffers from pool and appends them into dst[:0], performing
// zero heap allocations in steady state across VP8, VP9, AV1, H.264, and HEVC.
func (p *Packetizer) PacketizeInto(codec protocol.VideoCodec, frame []byte, mtu int, pool *PacketPool, dst []*PooledPacket) ([]*PooledPacket, error) {
	out, err := p.packetizeFrameInto(codec, frame, mtu, pool, dst)
	if err != nil {
		return out, err
	}
	p.timestamp += p.step
	return out, nil
}

// PacketizeAtInto is the wall-clock-anchored variant of PacketizeInto.
func (p *Packetizer) PacketizeAtInto(codec protocol.VideoCodec, frame []byte, now time.Time, mtu int, pool *PacketPool, dst []*PooledPacket) ([]*PooledPacket, error) {
	if !p.advanceWallclockTimestamp(now) {
		out, err := p.packetizeFrameInto(codec, frame, mtu, pool, dst)
		if err == nil && len(out) > 0 {
			p.timestamp += p.step
		}
		return out, err
	}
	return p.packetizeFrameInto(codec, frame, mtu, pool, dst)
}

func (p *Packetizer) packetizeFrameInto(codec protocol.VideoCodec, frame []byte, mtu int, pool *PacketPool, dst []*PooledPacket) ([]*PooledPacket, error) {
	out := dst[:0]
	norm := protocol.NormalizeVideoCodec(codec)
	if norm == protocol.VideoCodecAuto {
		norm = p.codec
	}
	if mtu <= 0 {
		mtu = RTPMTU
	}
	if mtu > maxPooledPacketBytes {
		mtu = maxPooledPacketBytes
	}
	if mtu < 16 {
		return out, fmt.Errorf("mtu %d is too small", mtu)
	}
	if len(frame) == 0 {
		return out, nil
	}

	switch norm {
	case protocol.VideoCodecVP8:
		out = p.packetizeVP8Into(frame, mtu, pool, out)
	case protocol.VideoCodecVP9:
		out = p.packetizeVP9Into(frame, mtu, pool, out)
	case protocol.VideoCodecAV1:
		out = p.packetizeAV1Into(frame, mtu, pool, out)
	case protocol.VideoCodecH264:
		out = p.packetizeH264Into(frame, mtu, pool, out)
	case protocol.VideoCodecHEVC:
		out = p.packetizeHEVCInto(frame, mtu, pool, out)
	default:
		return out, fmt.Errorf("unsupported RTP codec %q", codec)
	}

	if len(out) > 0 {
		out[len(out)-1].Header.Marker = true
	}
	return out, nil
}

func (p *Packetizer) nextPooledPacket(pool *PacketPool) *PooledPacket {
	p.sequence++
	pkt := pool.Acquire()
	pkt.Header.Version = 2
	pkt.Header.SequenceNumber = p.sequence
	pkt.Header.Timestamp = p.timestamp
	pkt.Header.Marker = false
	if p.playoutDelayExtID > 0 {
		pkt.Header.Extension = false
		pkt.Header.Extensions = pkt.extStorage[:0]
		pkt.extPayload[0] = 0
		pkt.extPayload[1] = 0
		pkt.extPayload[2] = 0
		_ = pkt.Header.SetExtension(p.playoutDelayExtID, pkt.extPayload[:3])
	} else {
		pkt.Header.Extension = false
		pkt.Header.Extensions = nil
	}
	return pkt
}

func (p *Packetizer) packetizeVP8Into(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	const vp8HdrSize = 4
	maxPayload := mtu - vp8HdrSize
	p.vp8PictureID = (p.vp8PictureID + 1) & 0x7FFF
	picHi := byte(0x80 | ((p.vp8PictureID >> 8) & 0x7F))
	picLo := byte(p.vp8PictureID)

	for offset := 0; offset < len(frame); offset += maxPayload {
		end := offset + maxPayload
		if end > len(frame) {
			end = len(frame)
		}
		pkt := p.nextPooledPacket(pool)
		b0 := byte(0x80) // X=1
		if offset == 0 {
			b0 |= 0x10 // S=1 (start of partition)
		}
		pkt.Buf[0] = b0
		pkt.Buf[1] = 0x80 // I=1 (PictureID present)
		pkt.Buf[2] = picHi
		pkt.Buf[3] = picLo
		n := copy(pkt.Buf[vp8HdrSize:], frame[offset:end])
		pkt.PayloadLen = vp8HdrSize + n
		out = append(out, pkt)
	}
	return out
}

type vp9BitReader struct {
	buf    []byte
	bitPos int
}

func (r *vp9BitReader) hasBits(n int) bool {
	return r.bitPos+n <= len(r.buf)*8
}

func (r *vp9BitReader) readBit() (bool, bool) {
	if !r.hasBits(1) {
		return false, false
	}
	b := r.buf[r.bitPos>>3]
	shift := uint(7 - (r.bitPos & 7))
	r.bitPos++
	return ((b >> shift) & 1) != 0, true
}

func (r *vp9BitReader) readBits(n int) (uint32, bool) {
	if !r.hasBits(n) {
		return 0, false
	}
	var v uint32
	for i := 0; i < n; i++ {
		b := r.buf[r.bitPos>>3]
		shift := uint(7 - (r.bitPos & 7))
		v = (v << 1) | uint32((b>>shift)&1)
		r.bitPos++
	}
	return v, true
}

type vp9FrameHeader struct {
	valid       bool
	nonKeyFrame bool
	hasDims     bool
	width       uint16
	height      uint16
}

// parseVP9FrameHeader performs a zero-allocation bit parse of the VP9
// uncompressed header (frame_marker, profile, show_existing_frame, frame_type,
// show_frame, error_resilient, keyframe sync code 0x49 0x83 0x42, color config,
// and frame width/height).
func parseVP9FrameHeader(frame []byte) vp9FrameHeader {
	r := vp9BitReader{buf: frame}
	marker, ok := r.readBits(2)
	if !ok || marker != 2 {
		return vp9FrameHeader{}
	}
	profLow, ok := r.readBits(1)
	if !ok {
		return vp9FrameHeader{}
	}
	profHigh, ok := r.readBits(1)
	if !ok {
		return vp9FrameHeader{}
	}
	profile := uint8((profHigh << 1) | profLow)
	if profile == 3 {
		if _, ok := r.readBit(); !ok {
			return vp9FrameHeader{}
		}
	}
	showExisting, ok := r.readBit()
	if !ok {
		return vp9FrameHeader{}
	}
	if showExisting {
		if _, ok := r.readBits(3); !ok {
			return vp9FrameHeader{}
		}
		return vp9FrameHeader{valid: true, nonKeyFrame: true}
	}
	nonKeyFrame, ok := r.readBit()
	if !ok {
		return vp9FrameHeader{}
	}
	// show_frame + error_resilient_mode
	if _, ok := r.readBits(2); !ok {
		return vp9FrameHeader{}
	}
	if nonKeyFrame {
		return vp9FrameHeader{valid: true, nonKeyFrame: true}
	}

	// Keyframe: verify 24-bit sync code 0x49 0x83 0x42.
	sync0, ok := r.readBits(8)
	if !ok || sync0 != 0x49 {
		return vp9FrameHeader{}
	}
	sync1, ok := r.readBits(8)
	if !ok || sync1 != 0x83 {
		return vp9FrameHeader{}
	}
	sync2, ok := r.readBits(8)
	if !ok || sync2 != 0x42 {
		return vp9FrameHeader{}
	}

	// color_config(profile)
	if profile >= 2 {
		if _, ok := r.readBit(); !ok {
			return vp9FrameHeader{}
		}
	}
	colorSpace, ok := r.readBits(3)
	if !ok {
		return vp9FrameHeader{}
	}
	if colorSpace != 7 {
		// color_range
		if _, ok := r.readBit(); !ok {
			return vp9FrameHeader{}
		}
		if profile == 1 || profile == 3 {
			// subsampling_x, subsampling_y, reserved_zero
			if _, ok := r.readBits(3); !ok {
				return vp9FrameHeader{}
			}
		}
	} else if profile == 1 || profile == 3 {
		// reserved_zero
		if _, ok := r.readBit(); !ok {
			return vp9FrameHeader{}
		}
	}

	// frame_size()
	wMinus1, ok := r.readBits(16)
	if !ok {
		return vp9FrameHeader{}
	}
	hMinus1, ok := r.readBits(16)
	if !ok {
		return vp9FrameHeader{}
	}
	return vp9FrameHeader{
		valid:       true,
		nonKeyFrame: false,
		hasDims:     true,
		width:       uint16(wMinus1) + 1,
		height:      uint16(hMinus1) + 1,
	}
}

func (p *Packetizer) packetizeVP9Into(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	hdr := parseVP9FrameHeader(frame)
	p.vp9PictureID = (p.vp9PictureID + 1) & 0x7FFF
	picHi := byte(0x80 | ((p.vp9PictureID >> 8) & 0x7F))
	picLo := byte(p.vp9PictureID)

	for offset := 0; offset < len(frame); {
		isFirst := offset == 0
		emitSS := isFirst && hdr.valid && !hdr.nonKeyFrame && hdr.hasDims
		hdrSize := 3 // required(1) + 15-bit PictureID(2)
		if emitSS {
			hdrSize = 3 + 7 // SS: N_S/Y/G(1) + W(2) + H(2) + N_G(1) + PG[0](1, R=0)
		}
		maxPayload := mtu - hdrSize
		end := offset + maxPayload
		if end > len(frame) {
			end = len(frame)
		}
		pkt := p.nextPooledPacket(pool)
		b0 := byte(0x80 | 0x01) // I=1, Z=1
		if hdr.valid && hdr.nonKeyFrame {
			b0 |= 0x40 // P=1 (inter-picture predicted)
		}
		if isFirst {
			b0 |= 0x08 // B=1 (beginning of frame)
		}
		if end == len(frame) {
			b0 |= 0x04 // E=1 (end of frame)
		}
		pkt.Buf[1] = picHi
		pkt.Buf[2] = picLo
		if emitSS {
			b0 |= 0x02               // V=1 (Scalability Structure present)
			pkt.Buf[3] = 0x10 | 0x08 // N_S=0, Y=1, G=1
			pkt.Buf[4] = byte(hdr.width >> 8)
			pkt.Buf[5] = byte(hdr.width)
			pkt.Buf[6] = byte(hdr.height >> 8)
			pkt.Buf[7] = byte(hdr.height)
			pkt.Buf[8] = 0x01 // N_G=1
			pkt.Buf[9] = 0x10 // TID=0, U=1, R=0
		}
		pkt.Buf[0] = b0
		n := copy(pkt.Buf[hdrSize:], frame[offset:end])
		pkt.PayloadLen = hdrSize + n
		out = append(out, pkt)
		offset = end
	}
	return out
}

func flushAV1Packet(out []*PooledPacket, curPkt *PooledPacket, curCount int, curZ, curN, yBit bool) []*PooledPacket {
	if curPkt == nil {
		return out
	}
	var agg byte
	if curZ {
		agg |= 0x80
	}
	if yBit {
		agg |= 0x40
	}
	w := curCount
	if w > 3 {
		w = 0
	}
	agg |= byte(w&0x03) << 4
	if curN {
		agg |= 0x08
	}
	curPkt.Buf[0] = agg
	return append(out, curPkt)
}

func (p *Packetizer) packetizeAV1Into(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	if !isValidAV1OBUStream(frame) {
		return p.packetizeAV1RawFragmentInto(frame, mtu, pool, out)
	}

	var (
		curPkt    *PooledPacket
		curCount  int
		lastStart int
		lastLen   int
		curZ      bool
		curN      bool
	)

	pos := 0
	for pos < len(frame) {
		hdr := frame[pos]
		pos++
		obuType := (hdr >> 3) & 0x0F
		extFlag := (hdr & 0x04) != 0
		hasSize := (hdr & 0x02) != 0

		var extByte byte
		if extFlag {
			extByte = frame[pos]
			pos++
		}
		var payloadLen int
		if hasSize {
			sz, lebLen, _ := readLEB128(frame[pos:])
			pos += lebLen
			payloadLen = sz
		} else {
			payloadLen = len(frame) - pos
		}
		payload := frame[pos : pos+payloadLen]
		pos += payloadLen

		// Skip Temporal Delimiter (2) and Padding (15) OBUs per AV1 RTP spec.
		if obuType == 2 || obuType == 15 {
			continue
		}

		rtpHdr := hdr &^ 0x02 // Clear obu_has_size_field inside RTP payload.
		hdrBytes := 1
		if extFlag {
			hdrBytes = 2
		}
		elemLen := hdrBytes + len(payload)
		isSeqHdr := obuType == 1

		// Try packing into current packet if <= 3 OBUs fit without fragmentation.
		if curPkt != nil && curCount < 3 {
			lb := leb128Len(lastLen)
			if curPkt.PayloadLen+lb+elemLen <= mtu {
				// Make room for the LEB128 length of the previous last OBU.
				copy(curPkt.Buf[lastStart+lb:curPkt.PayloadLen+lb], curPkt.Buf[lastStart:curPkt.PayloadLen])
				writeLEB128(curPkt.Buf[lastStart:], lastLen)
				curPkt.PayloadLen += lb

				newStart := curPkt.PayloadLen
				curPkt.Buf[newStart] = rtpHdr
				if extFlag {
					curPkt.Buf[newStart+1] = extByte
				}
				copy(curPkt.Buf[newStart+hdrBytes:], payload)
				curPkt.PayloadLen = newStart + elemLen
				lastStart = newStart
				lastLen = elemLen
				curCount++
				if isSeqHdr {
					curN = true
				}
				continue
			}
			out = flushAV1Packet(out, curPkt, curCount, curZ, curN, false)
			curPkt, curCount, lastStart, lastLen, curZ, curN = nil, 0, 0, 0, false, false
		} else if curPkt != nil {
			out = flushAV1Packet(out, curPkt, curCount, curZ, curN, false)
			curPkt, curCount, lastStart, lastLen, curZ, curN = nil, 0, 0, 0, false, false
		}

		if 1+elemLen <= mtu {
			curPkt = p.nextPooledPacket(pool)
			curPkt.Buf[1] = rtpHdr
			if extFlag {
				curPkt.Buf[2] = extByte
			}
			copy(curPkt.Buf[1+hdrBytes:], payload)
			lastStart = 1
			lastLen = elemLen
			curPkt.PayloadLen = 1 + elemLen
			curCount = 1
			curZ = false
			curN = isSeqHdr
			continue
		}

		// Large OBU: fragment across multiple packets with W=1, Z/Y flags.
		maxFrag := mtu - 1
		offset := 0
		firstFrag := true
		for firstFrag || offset < len(payload) {
			pkt := p.nextPooledPacket(pool)
			writePos := 1
			if firstFrag {
				pkt.Buf[writePos] = rtpHdr
				writePos++
				if extFlag {
					pkt.Buf[writePos] = extByte
					writePos++
				}
			}
			avail := mtu - writePos
			remain := len(payload) - offset
			chunk := avail
			if chunk > remain {
				chunk = remain
			}
			if chunk > 0 {
				copy(pkt.Buf[writePos:], payload[offset:offset+chunk])
				offset += chunk
				writePos += chunk
			}
			pkt.PayloadLen = writePos

			var agg byte = 1 << 4 // W = 1
			if !firstFrag {
				agg |= 0x80 // Z = 1
			}
			if offset < len(payload) {
				agg |= 0x40 // Y = 1
			}
			if firstFrag && isSeqHdr {
				agg |= 0x08 // N = 1
			}
			pkt.Buf[0] = agg
			out = append(out, pkt)
			firstFrag = false
			if maxFrag <= 0 {
				break
			}
		}
	}

	if curPkt != nil {
		out = flushAV1Packet(out, curPkt, curCount, curZ, curN, false)
	}
	return out
}

func (p *Packetizer) packetizeAV1RawFragmentInto(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	maxFrag := mtu - 1
	for offset := 0; offset < len(frame); offset += maxFrag {
		end := offset + maxFrag
		if end > len(frame) {
			end = len(frame)
		}
		pkt := p.nextPooledPacket(pool)
		var agg byte = 1 << 4 // W = 1
		if offset > 0 {
			agg |= 0x80 // Z = 1
		}
		if end < len(frame) {
			agg |= 0x40 // Y = 1
		}
		pkt.Buf[0] = agg
		n := copy(pkt.Buf[1:], frame[offset:end])
		pkt.PayloadLen = 1 + n
		out = append(out, pkt)
	}
	return out
}

func isValidAV1OBUStream(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	pos := 0
	count := 0
	for pos < len(data) {
		hdr := data[pos]
		pos++
		if (hdr & 0x80) != 0 { // obu_forbidden_bit must be 0
			return false
		}
		extFlag := (hdr & 0x04) != 0
		hasSize := (hdr & 0x02) != 0
		if extFlag {
			if pos >= len(data) {
				return false
			}
			pos++
		}
		if hasSize {
			sz, lebLen, ok := readLEB128(data[pos:])
			if !ok || sz < 0 || pos+lebLen+sz > len(data) {
				return false
			}
			pos += lebLen + sz
		} else {
			pos = len(data)
		}
		count++
	}
	return count > 0
}

func readLEB128(data []byte) (val int, n int, ok bool) {
	var shift uint
	for i := 0; i < len(data) && i < 4; i++ {
		b := data[i]
		val |= int(b&0x7F) << shift
		n++
		if (b & 0x80) == 0 {
			return val, n, true
		}
		shift += 7
	}
	return 0, 0, false
}

func leb128Len(v int) int {
	if v < 0x80 {
		return 1
	}
	if v < 0x4000 {
		return 2
	}
	if v < 0x200000 {
		return 3
	}
	return 4
}

func writeLEB128(dst []byte, v int) int {
	i := 0
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		dst[i] = b
		i++
		if v == 0 {
			return i
		}
	}
}

func (p *Packetizer) packetizeH264Into(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	pos, scLen, ok := findAnnexBStartCode(frame, 0)
	if !ok {
		return p.emitH264NAL(frame, mtu, pool, out)
	}
	nalStart := pos + scLen
	for {
		nextPos, nextSCLen, foundNext := findAnnexBStartCode(frame, nalStart)
		if !foundNext {
			if nalStart < len(frame) {
				out = p.emitH264NAL(frame[nalStart:], mtu, pool, out)
			}
			return out
		}
		if nalStart < nextPos {
			out = p.emitH264NAL(frame[nalStart:nextPos], mtu, pool, out)
		}
		nalStart = nextPos + nextSCLen
	}
}

func (p *Packetizer) emitH264NAL(nal []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	if len(nal) == 0 {
		return out
	}
	if len(nal) <= mtu {
		pkt := p.nextPooledPacket(pool)
		n := copy(pkt.Buf[:], nal)
		pkt.PayloadLen = n
		return append(out, pkt)
	}
	// RFC 6184 Section 5.8 FU-A fragmentation.
	nalHdr := nal[0]
	fuIndicator := (nalHdr & 0xE0) | 28 // F | NRI | Type=28
	nalType := nalHdr & 0x1F
	body := nal[1:]
	maxFrag := mtu - 2
	for off := 0; off < len(body); off += maxFrag {
		end := off + maxFrag
		if end > len(body) {
			end = len(body)
		}
		fuHdr := nalType
		if off == 0 {
			fuHdr |= 0x80 // S=1
		}
		if end == len(body) {
			fuHdr |= 0x40 // E=1
		}
		pkt := p.nextPooledPacket(pool)
		pkt.Buf[0] = fuIndicator
		pkt.Buf[1] = fuHdr
		n := copy(pkt.Buf[2:], body[off:end])
		pkt.PayloadLen = 2 + n
		out = append(out, pkt)
	}
	return out
}

func (p *Packetizer) packetizeHEVCInto(frame []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	pos, scLen, ok := findAnnexBStartCode(frame, 0)
	if !ok {
		return p.emitHEVCNAL(frame, mtu, pool, out)
	}
	nalStart := pos + scLen
	for {
		nextPos, nextSCLen, foundNext := findAnnexBStartCode(frame, nalStart)
		if !foundNext {
			if nalStart < len(frame) {
				out = p.emitHEVCNAL(frame[nalStart:], mtu, pool, out)
			}
			return out
		}
		if nalStart < nextPos {
			out = p.emitHEVCNAL(frame[nalStart:nextPos], mtu, pool, out)
		}
		nalStart = nextPos + nextSCLen
	}
}

func (p *Packetizer) emitHEVCNAL(nal []byte, mtu int, pool *PacketPool, out []*PooledPacket) []*PooledPacket {
	if len(nal) == 0 {
		return out
	}
	if len(nal) <= mtu || len(nal) < 2 {
		pkt := p.nextPooledPacket(pool)
		n := copy(pkt.Buf[:], nal)
		pkt.PayloadLen = n
		return append(out, pkt)
	}
	// RFC 7798 Section 4.4.3 FU fragmentation.
	b0, b1 := nal[0], nal[1]
	nalType := (b0 >> 1) & 0x3F
	payloadHdr0 := (b0 & 0x81) | (49 << 1) // F | Type=49 | LayerId[5]
	payloadHdr1 := b1
	body := nal[2:]
	maxFrag := mtu - 3
	for off := 0; off < len(body); off += maxFrag {
		end := off + maxFrag
		if end > len(body) {
			end = len(body)
		}
		fuHdr := nalType
		if off == 0 {
			fuHdr |= 0x80 // S=1
		}
		if end == len(body) {
			fuHdr |= 0x40 // E=1
		}
		pkt := p.nextPooledPacket(pool)
		pkt.Buf[0] = payloadHdr0
		pkt.Buf[1] = payloadHdr1
		pkt.Buf[2] = fuHdr
		n := copy(pkt.Buf[3:], body[off:end])
		pkt.PayloadLen = 3 + n
		out = append(out, pkt)
	}
	return out
}


