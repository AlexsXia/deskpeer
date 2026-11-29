package h264stream

import (
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

const RTPMTU = 1200

type Packetizer struct {
	payloader codecs.H264Payloader
	sequence  uint16
	timestamp uint32
	step      uint32
}

func NewPacketizer(fps int) *Packetizer {
	if fps <= 0 {
		fps = 30
	}
	return &Packetizer{step: uint32(90000 / fps)}
}

func (p *Packetizer) SetFPS(fps int) {
	if fps <= 0 {
		fps = 30
	}
	p.step = uint32(90000 / fps)
}
func (p *Packetizer) Packetize(accessUnit []byte) []*rtp.Packet {
	payloads := p.payloader.Payload(RTPMTU, accessUnit)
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
