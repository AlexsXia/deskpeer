package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/rtp/codecs/av1/obu"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	ivfFileHeaderSize  = 32
	ivfFrameHeaderSize = 12
	ivfTimebaseDenom   = 90000
	ivfTimebaseNumer   = 1
	ivfMaxPooledBufCap = 4 << 20
)

var ivfFrameBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 64<<10)
		return &buf
	},
}

func acquireIVFFrameBuf() *[]byte {
	bp := ivfFrameBufPool.Get().(*[]byte)
	*bp = (*bp)[:0]
	return bp
}

func releaseIVFFrameBuf(bp *[]byte) {
	if bp == nil {
		return
	}
	if cap(*bp) > ivfMaxPooledBufCap {
		return
	}
	*bp = (*bp)[:0]
	ivfFrameBufPool.Put(bp)
}

// ivfStreamWriter writes RTP VP8/VP9/AV1 packets into a streaming IVF pipe using
// pooled single-write frame buffers and 64-bit unwrapped 90kHz PTS values (no
// 13.25-hour uint32 timestamp wraparound).
type ivfStreamWriter struct {
	dst             io.Writer
	codec           protocol.VideoCodec
	width           uint16
	height          uint16
	seenKeyframe    bool
	hasBaseTS       bool
	lastTS          uint32
	unwrappedPTS    uint64
	currentFrame    *[]byte
	av1Depacketizer *codecs.AV1Depacketizer
}

func newVideoIVFWriter(dst io.Writer, codec protocol.VideoCodec, width, height int) (*ivfStreamWriter, error) {
	if dst == nil {
		return nil, errors.New("IVF output writer is nil")
	}
	fourcc, err := ivfFourCCForCodec(codec)
	if err != nil {
		return nil, err
	}
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	w := &ivfStreamWriter{
		dst:    dst,
		codec:  codec,
		width:  uint16(width),
		height: uint16(height),
	}
	var hdr [ivfFileHeaderSize]byte
	copy(hdr[0:4], "DKIF")
	binary.LittleEndian.PutUint16(hdr[4:6], 0)
	binary.LittleEndian.PutUint16(hdr[6:8], ivfFileHeaderSize)
	copy(hdr[8:12], fourcc)
	binary.LittleEndian.PutUint16(hdr[12:14], w.width)
	binary.LittleEndian.PutUint16(hdr[14:16], w.height)
	binary.LittleEndian.PutUint32(hdr[16:20], ivfTimebaseDenom)
	binary.LittleEndian.PutUint32(hdr[20:24], ivfTimebaseNumer)
	binary.LittleEndian.PutUint32(hdr[24:28], 0)
	binary.LittleEndian.PutUint32(hdr[28:32], 0)
	if _, err := dst.Write(hdr[:]); err != nil {
		return nil, err
	}
	return w, nil
}

func ivfFourCCForCodec(codec protocol.VideoCodec) (string, error) {
	switch codec {
	case protocol.VideoCodecVP8:
		return "VP80", nil
	case protocol.VideoCodecVP9:
		return "VP90", nil
	case protocol.VideoCodecAV1:
		return "AV01", nil
	default:
		return "", fmt.Errorf("unsupported IVF video codec %q", codec)
	}
}

func (w *ivfStreamWriter) nextPTS(ts uint32) uint64 {
	if !w.hasBaseTS {
		w.hasBaseTS = true
		w.lastTS = ts
		w.unwrappedPTS = 0
		return 0
	}
	delta := uint32(ts - w.lastTS)
	if delta > 0 && delta < 0x80000000 {
		w.unwrappedPTS += uint64(delta)
		w.lastTS = ts
	}
	return w.unwrappedPTS
}

func (w *ivfStreamWriter) startFrameBuf() *[]byte {
	bp := acquireIVFFrameBuf()
	var zeroHdr [ivfFrameHeaderSize]byte
	buf := append(*bp, zeroHdr[:]...)
	if w.codec == protocol.VideoCodecAV1 {
		// Prepend 2-byte AV1 OBUTemporalDelimiter with size=0 so FFmpeg receives
		// canonical IVF temporal units without a second whole-frame copy.
		buf = append(buf, 0x12, 0x00)
	}
	*bp = buf
	return bp
}

func (w *ivfStreamWriter) appendPacket(packet *rtp.Packet) (finished *[]byte, err error) {
	if packet == nil || len(packet.Payload) == 0 {
		return nil, nil
	}
	switch w.codec {
	case protocol.VideoCodecVP8:
		return w.appendVP8(packet)
	case protocol.VideoCodecVP9:
		return w.appendVP9(packet)
	case protocol.VideoCodecAV1:
		return w.appendAV1(packet)
	default:
		return nil, fmt.Errorf("unsupported IVF video codec %q", w.codec)
	}
}

func (w *ivfStreamWriter) appendVP8(packet *rtp.Packet) (*[]byte, error) {
	var vp8 codecs.VP8Packet
	if _, err := vp8.Unmarshal(packet.Payload); err != nil {
		return nil, err
	}
	if len(vp8.Payload) == 0 {
		return nil, nil
	}
	isKey := (vp8.Payload[0] & 0x01) == 0
	if !w.seenKeyframe && !isKey {
		return nil, nil
	}
	if w.currentFrame == nil {
		if vp8.S != 1 {
			return nil, nil
		}
		w.currentFrame = w.startFrameBuf()
	}
	w.seenKeyframe = true
	*w.currentFrame = append(*w.currentFrame, vp8.Payload...)
	if !packet.Marker {
		return nil, nil
	}
	return w.finalizeCurrentFrame(packet.Timestamp), nil
}

func (w *ivfStreamWriter) appendVP9(packet *rtp.Packet) (*[]byte, error) {
	var vp9 codecs.VP9Packet
	if _, err := vp9.Unmarshal(packet.Payload); err != nil {
		return nil, err
	}
	if !w.seenKeyframe && vp9.P {
		return nil, nil
	}
	if w.currentFrame == nil {
		if !vp9.B {
			return nil, nil
		}
		w.currentFrame = w.startFrameBuf()
	}
	w.seenKeyframe = true
	*w.currentFrame = append(*w.currentFrame, vp9.Payload...)
	if !packet.Marker {
		return nil, nil
	}
	return w.finalizeCurrentFrame(packet.Timestamp), nil
}

func (w *ivfStreamWriter) appendAV1(packet *rtp.Packet) (*[]byte, error) {
	if w.av1Depacketizer == nil {
		w.av1Depacketizer = &codecs.AV1Depacketizer{}
	}
	payload, err := w.av1Depacketizer.Unmarshal(packet.Payload)
	if err != nil {
		return nil, err
	}
	if !w.seenKeyframe {
		isKey := w.av1Depacketizer.N || (len(payload) > 0 && obu.Type((payload[0]&0x78)>>3) == obu.OBUSequenceHeader)
		if !isKey {
			return nil, nil
		}
		w.seenKeyframe = true
	}
	if w.currentFrame == nil {
		w.currentFrame = w.startFrameBuf()
	}
	*w.currentFrame = append(*w.currentFrame, payload...)
	if !packet.Marker {
		return nil, nil
	}
	return w.finalizeCurrentFrame(packet.Timestamp), nil
}

func (w *ivfStreamWriter) finalizeCurrentFrame(ts uint32) *[]byte {
	bp := w.currentFrame
	w.currentFrame = nil
	if bp == nil {
		return nil
	}
	buf := *bp
	payloadLen := len(buf) - ivfFrameHeaderSize
	if payloadLen <= 0 || (w.codec == protocol.VideoCodecAV1 && payloadLen <= 2) {
		releaseIVFFrameBuf(bp)
		return nil
	}
	pts := w.nextPTS(ts)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(payloadLen))
	binary.LittleEndian.PutUint64(buf[4:12], pts)
	return bp
}

// EncodeRTPFrame depacketizes an assembled RTP frame into a single pooled IVF
// frame buffer ([12-byte header + payload]) without writing to dst.
func (w *ivfStreamWriter) EncodeRTPFrame(packets []*rtp.Packet) (*[]byte, error) {
	var encoded *[]byte
	for _, pkt := range packets {
		out, err := w.appendPacket(pkt)
		if err != nil {
			if encoded != nil {
				releaseIVFFrameBuf(encoded)
			}
			w.discardPartial()
			return nil, err
		}
		if out != nil {
			if encoded != nil {
				releaseIVFFrameBuf(encoded)
			}
			encoded = out
		}
	}
	if w.currentFrame != nil {
		w.discardPartial()
	}
	return encoded, nil
}

// WriteEncodedFrame writes a pre-encoded pooled IVF frame buffer in a single
// io.Writer.Write call and recycles the buffer.
func (w *ivfStreamWriter) WriteEncodedFrame(bp *[]byte) error {
	if bp == nil {
		return nil
	}
	defer releaseIVFFrameBuf(bp)
	if w.dst == nil {
		return errors.New("IVF writer is closed")
	}
	_, err := w.dst.Write(*bp)
	return err
}

// WriteRTP depacketizes packet and writes any completed IVF frame in a single
// dst.Write call.
func (w *ivfStreamWriter) WriteRTP(packet *rtp.Packet) error {
	if w.dst == nil {
		return errors.New("IVF writer is closed")
	}
	encoded, err := w.appendPacket(packet)
	if err != nil {
		return err
	}
	if encoded == nil {
		return nil
	}
	return w.WriteEncodedFrame(encoded)
}

func (w *ivfStreamWriter) discardPartial() {
	if w.currentFrame != nil {
		releaseIVFFrameBuf(w.currentFrame)
		w.currentFrame = nil
	}
	w.av1Depacketizer = nil
}

func (w *ivfStreamWriter) Close() error {
	w.discardPartial()
	w.dst = nil
	return nil
}
