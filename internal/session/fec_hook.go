package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

// ShouldEnableVideoFEC returns true only when both peers explicitly advertise
// VideoCodecCapabilities.FEC == true.
func ShouldEnableVideoFEC(local, remote *protocol.VideoCodecCapabilities) bool {
	return local != nil && remote != nil && local.FEC && remote.FEC
}

// AddVideoFECTrack registers the auxiliary PT 112 (MimeTypeFEC) RTP track for
// sending adaptive XOR/Reed-Solomon parity packets alongside the primary video track.
func (p *Peer) AddVideoFECTrack() (*webrtc.TrackLocalStaticRTP, *webrtc.RTPSender, error) {
	if p == nil || p.pc == nil {
		return nil, nil, errors.New("peer is not initialized")
	}
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{
		MimeType:  MimeTypeFEC,
		ClockRate: 90000,
	}, "screen-fec", "deskpeer")
	if err != nil {
		return nil, nil, fmt.Errorf("create video fec track: %w", err)
	}
	sender, err := p.pc.AddTrack(track)
	if err != nil {
		return nil, nil, fmt.Errorf("add video fec track: %w", err)
	}
	return track, sender, nil
}

// AddVideoFECReceiver adds a recvonly transceiver restricted to MimeTypeFEC
// (PT 112) so offers negotiated with FEC capability accept the auxiliary stream.
func (p *Peer) AddVideoFECReceiver() error {
	if p == nil || p.pc == nil {
		return errors.New("peer is not initialized")
	}
	transceiver, err := p.pc.AddTransceiverFromKind(
		webrtc.RTPCodecTypeVideo,
		webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly},
	)
	if err != nil {
		return fmt.Errorf("add video fec receiver: %w", err)
	}
	params := []webrtc.RTPCodecParameters{{
		RTPCodecCapability: webrtc.RTPCodecCapability{
			MimeType:  MimeTypeFEC,
			ClockRate: 90000,
		},
		PayloadType: FECPayloadType,
	}}
	if err := transceiver.SetCodecPreferences(params); err != nil {
		_ = transceiver.Stop()
		return fmt.Errorf("set fec codec preference: %w", err)
	}
	return nil
}

// IsFECTrack reports whether an incoming remote WebRTC track carries PT 112
// DeskPeer adaptive video FEC parity packets.
func IsFECTrack(track *webrtc.TrackRemote) bool {
	if track == nil {
		return false
	}
	return track.PayloadType() == FECPayloadType || strings.EqualFold(track.Codec().MimeType, MimeTypeFEC)
}

// VideoFECSender emits PT 112 adaptive parity packets onto the auxiliary FEC
// track while respecting the peer's TURN wire rate ceiling (<= 6 Mbps disables FEC).
type VideoFECSender struct {
	peer    *Peer
	track   *webrtc.TrackLocalStaticRTP
	encoder *videostream.FECEncoder
	scratch []*videostream.PooledPacket
}

// NewVideoFECSender creates a reusable VideoFECSender bound to peer and track.
func NewVideoFECSender(peer *Peer, track *webrtc.TrackLocalStaticRTP) *VideoFECSender {
	return &VideoFECSender{
		peer:    peer,
		track:   track,
		encoder: videostream.NewFECEncoder(),
		scratch: make([]*videostream.PooledPacket, 0, videostream.MaxFECParityShards),
	}
}

// EmitFrameParity generates and writes adaptive XOR/RS parity packets for
// dataPackets onto the auxiliary FEC track. When TURN wire rate cap <= 6 Mbps,
// emission is skipped cleanly so FEC never starves primary video RTP packets.
func (s *VideoFECSender) EmitFrameParity(frameID, baseSeq uint16, dataPackets []*videostream.PooledPacket, lossRate float64, pool *videostream.PacketPool) (int, error) {
	return s.EmitFrameParityPaced(frameID, baseSeq, dataPackets, lossRate, pool, nil)
}

// EmitFrameParityPaced generates and writes adaptive XOR/RS parity packets for
// dataPackets onto the auxiliary FEC track, invoking pace(wireBytes) before
// each packet when non-nil so parity bursts share the video stream's pacer.
func (s *VideoFECSender) EmitFrameParityPaced(frameID, baseSeq uint16, dataPackets []*videostream.PooledPacket, lossRate float64, pool *videostream.PacketPool, pace func(wireBytes int) error) (int, error) {
	return s.EmitBlockParityPaced(frameID, baseSeq, dataPackets, true, lossRate, 0, pool, pace)
}

// EmitBlockParityPaced generates and writes adaptive XOR/RS parity packets for
// one FEC block (up to MaxFECDataShards primary packets), enforcing at least
// minParity shards per block so keyframes and post-PLI-storm streams receive
// multi-packet Reed-Solomon protection and interleaved emission per block.
func (s *VideoFECSender) EmitBlockParityPaced(frameID, blockBaseSeq uint16, blockPackets []*videostream.PooledPacket, isLastBlock bool, lossRate float64, minParity int, pool *videostream.PacketPool, pace func(wireBytes int) error) (int, error) {
	if s == nil || s.track == nil || len(blockPackets) == 0 {
		return 0, nil
	}
	if s.peer != nil && !s.peer.ShouldEmitVideoFEC() {
		return 0, nil
	}
	parityPkts, err := s.encoder.EncodeBlockInto(frameID, blockBaseSeq, blockPackets, isLastBlock, lossRate, minParity, pool, s.scratch[:0])
	s.scratch = parityPkts[:0]
	if err != nil {
		videostream.ReleaseAll(parityPkts)
		return 0, err
	}
	sent := 0
	var writeErr error
	for _, pkt := range parityPkts {
		if pkt == nil {
			continue
		}
		gen := pkt.Generation
		if writeErr == nil {
			rtpPkt := rtp.Packet{
				Header:  pkt.Header,
				Payload: pkt.Payload(),
			}
			rtpPkt.Header.PayloadType = uint8(FECPayloadType)
			if pace != nil {
				wireBytes := rtpPkt.Header.MarshalSize() + len(rtpPkt.Payload) + videoWirePacerOverheadBytes
				if perr := pace(wireBytes); perr != nil {
					writeErr = perr
				}
			}
			if writeErr == nil {
				if err := s.track.WriteRTP(&rtpPkt); err != nil {
					writeErr = err
				} else {
					sent++
				}
			}
		}
		pkt.ReleaseGen(gen)
	}
	return sent, writeErr
}

// ReadVideoFECTrack receives PT 112 FEC parity packets from track and invokes
// handler with the decoded 12-byte FECPacketHeader and parity shard payload.
func ReadVideoFECTrack(ctx context.Context, track *webrtc.TrackRemote, handler func(hdr videostream.FECPacketHeader, payload []byte)) error {
	if track == nil {
		return errors.New("remote fec track is nil")
	}
	if handler == nil {
		return errors.New("fec handler is nil")
	}
	var rawBuf [1500]byte
	var pkt rtp.Packet
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		n, _, err := track.Read(rawBuf[:])
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
		if n == 0 {
			continue
		}
		if err := pkt.Unmarshal(rawBuf[:n]); err != nil {
			continue
		}
		if len(pkt.Payload) < videostream.FECHeaderSize {
			continue
		}
		hdr, err := videostream.ParseFECPacketHeader(pkt.Payload)
		if err != nil {
			continue
		}
		handler(hdr, pkt.Payload[videostream.FECHeaderSize:])
	}
}
