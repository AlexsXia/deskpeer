package videostream

import (
	"fmt"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"

	"syngnat.top/deskpeer/internal/protocol"
)

const RTPMTU = 1200

type Packetizer struct {
	codec     protocol.VideoCodec
	payloader rtp.Payloader
	sequence  uint16
	timestamp uint32
	step      uint32
}

func NewPacketizer(codec protocol.VideoCodec, fps int) (*Packetizer, error) {
	if fps <= 0 {
		fps = 30
	}
	p := &Packetizer{codec: codec, step: uint32(90000 / fps)}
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
	p.timestamp += p.step
	return out
}
