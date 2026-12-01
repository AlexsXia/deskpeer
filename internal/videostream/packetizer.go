package videostream

import (
	"fmt"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"

	"syngnat.top/deskpeer/internal/protocol"
)

const RTPMTU = 1200

type Packetizer struct {
	codec       protocol.VideoCodec
	payloader   rtp.Payloader
	sequence    uint16
	timestamp   uint32
	step        uint32
	now         func() time.Time
	lastFrameAt time.Time
}

func NewPacketizer(codec protocol.VideoCodec, fps int) (*Packetizer, error) {
	if fps <= 0 {
		fps = 30
	}
	p := &Packetizer{
		codec:     codec,
		step:      uint32(90000 / fps),
		now:       time.Now,
	}
	switch codec {
	case protocol.VideoCodecVP9:
		p.payloader = &codecs.VP9Payloader{}
	case protocol.VideoCodecVP8:
		p.payloader = &codecs.VP8Payloader{EnablePictureID: true}
	case protocol.VideoCodecAV1:
		p.payloader = &codecs.AV1Payloader{}
	default:
		return nil, fmt.Errorf("unsupported RTP codec %q", codec)
	}
	return p, nil
}

func (p *Packetizer) SetFPS(fps int) {
	if fps <= 0 {
		fps = 30
	}
	p.step = uint32(90000 / fps)
}

func (p *Packetizer) Packetize(frame []byte) []*rtp.Packet {
	out := p.buildPackets(frame)
	p.timestamp += p.step
	return out
}

// PacketizeAt timestamps each frame using actual wall-clock frame intervals
// (90 kHz clock) so VFR capture gaps match real playback timing on WebRTC receivers.
func (p *Packetizer) PacketizeAt(frame []byte, now time.Time) []*rtp.Packet {
	if !p.lastFrameAt.IsZero() && !now.IsZero() {
		elapsed := now.Sub(p.lastFrameAt)
		ticks := uint32(elapsed * 90000 / time.Second)
		if elapsed < 2*time.Millisecond || ticks < 1 {
			ticks = p.step
		} else if ticks > 90000 {
			ticks = 90000
		}
		p.timestamp += ticks
	}
	if !now.IsZero() {
		p.lastFrameAt = now
	}
	out := p.buildPackets(frame)
	if len(out) == 0 && p.lastFrameAt.IsZero() {
		p.timestamp += p.step
	}
	return out
}

func (p *Packetizer) buildPackets(frame []byte) []*rtp.Packet {
	payloads := p.payloader.Payload(RTPMTU, frame)
	out := make([]*rtp.Packet, 0, len(payloads))
	markerAt := len(payloads) - 1
	for index, payload := range payloads {
		p.sequence++
		out = append(out, &rtp.Packet{
			Header: rtp.Header{
				Version:        2,
				SequenceNumber: p.sequence,
				Timestamp:      p.timestamp,
				Marker:         index == markerAt,
			},
			Payload: payload,
		})
	}
	return out
}
