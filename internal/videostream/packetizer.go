package videostream

import (
	"fmt"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	RTPMTU               = 1200
	rtpClockRate         = 90000
	maxIdleTimestampJump = 90000
)

type Packetizer struct {
	codec             protocol.VideoCodec
	payloader         rtp.Payloader
	sequence          uint16
	timestamp         uint32
	step              uint32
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

// PacketizeAt timestamps each frame anchored to a fixed wall-clock epoch
// (90 kHz clock) so micro-bursts (< 2 ms) never accumulate synthetic step
// drift while idle gaps (> 1 s) remain capped at 90000 ticks per frame.
func (p *Packetizer) PacketizeAt(frame []byte, now time.Time) []*rtp.Packet {
	if now.IsZero() {
		out := p.buildPackets(frame)
		if len(out) == 0 && !p.hasWallclock {
			p.timestamp += p.step
		}
		return out
	}
	if !p.hasWallclock {
		p.baseTime = now
		p.baseTimestamp = p.timestamp
		p.lastFrameAt = now
		p.hasWallclock = true
	} else {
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
	}
	return p.buildPackets(frame)
}

func (p *Packetizer) buildPackets(frame []byte) []*rtp.Packet {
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
