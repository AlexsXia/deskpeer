package session

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

type deterministicLossNet struct {
	transport.Net
	dropEvery     *atomic.Int64
	rtpSent       *atomic.Int64
	rtpDrop       *atomic.Int64
	measureFilter bool
	measureStart  uint16
	measureCount  uint16
}

func (n *deterministicLossNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, locAddr)
	if err != nil {
		return nil, err
	}
	return &deterministicLossUDPConn{
		UDPConn:       c,
		dropEvery:     n.dropEvery,
		rtpSent:       n.rtpSent,
		rtpDrop:       n.rtpDrop,
		measureFilter: n.measureFilter,
		measureStart:  n.measureStart,
		measureCount:  n.measureCount,
	}, nil
}

type deterministicLossUDPConn struct {
	transport.UDPConn
	dropEvery     *atomic.Int64
	rtpSent       *atomic.Int64
	rtpDrop       *atomic.Int64
	measureFilter bool
	measureStart  uint16
	measureCount  uint16
}

func (c *deterministicLossUDPConn) interceptOutbound(p []byte) bool {
	if len(p) < 12 || (p[0]&0xc0) != 0x80 {
		return false
	}
	// Exclude RTCP (PT 200-209) so NACK/SR/RR flow cleanly; count and drop only video RTP/RTX.
	if p[1] >= 200 && p[1] <= 209 {
		return false
	}
	pt := p[1] & 0x7f
	if pt != 45 && pt != 46 && pt != 96 && pt != 97 && pt != 98 && pt != 99 {
		return false
	}
	if c.measureFilter {
		// RFC 3711 leaves the 12-byte RTP header unencrypted; exempt warmup and
		// trailing flush packets outside the measured sequence range.
		seq := binary.BigEndian.Uint16(p[2:4])
		if uint16(seq-c.measureStart) >= c.measureCount {
			return false
		}
	}
	n := c.rtpSent.Add(1)
	every := c.dropEvery.Load()
	if every > 0 && n%every == 0 {
		c.rtpDrop.Add(1)
		return true
	}
	return false
}

func (c *deterministicLossUDPConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if c.interceptOutbound(p) {
		return len(p), nil
	}
	return c.UDPConn.WriteTo(p, addr)
}

func (c *deterministicLossUDPConn) WriteToUDP(p []byte, addr *net.UDPAddr) (int, error) {
	if c.interceptOutbound(p) {
		return len(p), nil
	}
	return c.UDPConn.WriteToUDP(p, addr)
}

// TestPeerNACKDoesNotAmplifyUnderLoss verifies that a Go Peer receiver recovers
// lost video RTP packets via NACK without triggering an RTX/NACK retransmission storm.
func TestPeerNACKDoesNotAmplifyUnderLoss(t *testing.T) {
	baseNet, err := stdnet.NewNet()
	if err != nil {
		t.Fatal(err)
	}
	const (
		startSeq     = uint16(1)
		totalPackets = 1500
		flushPackets = 4
	)
	var udpSent, udpDropped, dropEvery atomic.Int64
	agentNet := &deterministicLossNet{
		Net:           baseNet,
		dropEvery:     &dropEvery,
		rtpSent:       &udpSent,
		rtpDrop:       &udpDropped,
		measureFilter: true,
		measureStart:  startSeq,
		measureCount:  totalPackets,
	}

	controller, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()

	agent, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true, Net: agentNet})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	if err := controller.AddVideoReceiver(protocol.VideoCodecAV1); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.CreateDataChannel("control", nil); err != nil {
		t.Fatal(err)
	}

	trackCh := make(chan *webrtc.TrackRemote, 1)
	recvCh := make(chan *webrtc.RTPReceiver, 1)
	controller.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeVideo {
			select {
			case trackCh <- track:
				recvCh <- receiver
			default:
			}
		}
	})

	ctrlCands := make(chan webrtc.ICECandidateInit, 32)
	agentCands := make(chan webrtc.ICECandidateInit, 32)
	controller.OnICECandidate(candidateSink(ctrlCands))
	agent.OnICECandidate(candidateSink(agentCands))

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	localTrack, videoSender, err := agent.AddVideoTrack(protocol.VideoCodecAV1)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.SetAnswer(answer); err != nil {
		t.Fatal(err)
	}

	go pumpCandidates(ctx, ctrlCands, agent.AddICECandidate)
	go pumpCandidates(ctx, agentCands, controller.AddICECandidate)

	// Drain sender RTCP so Pion's NACK responder processes incoming NACKs.
	go func() {
		buf := make([]byte, 8192)
		for {
			if _, _, err := videoSender.Read(buf); err != nil {
				return
			}
		}
	}()

	connDeadline := time.Now().Add(5 * time.Second)
	for controller.ConnectionState() != webrtc.PeerConnectionStateConnected || agent.ConnectionState() != webrtc.PeerConnectionStateConnected {
		if time.Now().After(connDeadline) {
			t.Fatalf("timed out connecting: ctrl=%s agent=%s", controller.ConnectionState(), agent.ConnectionState())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Send and drain a lossless warmup packet (seq 0) so OnTrack fires and
	// binds nack.GeneratorInterceptor before measured packets (seq 1..totalPackets) start.
	payload := make([]byte, 200)
	payload[0] = 0x18 // AV1 aggregation header
	if err := localTrack.WriteRTP(&rtp.Packet{
		Header:  rtp.Header{Version: 2, SequenceNumber: 0, Timestamp: 88500, Marker: true},
		Payload: payload,
	}); err != nil {
		t.Fatal(err)
	}

	var remoteTrack *webrtc.TrackRemote
	var remoteRecv *webrtc.RTPReceiver
	select {
	case remoteTrack = <-trackCh:
		remoteRecv = <-recvCh
	case <-ctx.Done():
		t.Fatal("timed out waiting for remote video track")
	}
	go func() {
		buf := make([]byte, 8192)
		for {
			if _, _, err := remoteRecv.Read(buf); err != nil {
				return
			}
		}
	}()
	_ = remoteTrack.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := remoteTrack.ReadRTP(); err != nil {
		t.Fatalf("warmup ReadRTP failed: %v", err)
	}
	_ = remoteTrack.SetReadDeadline(time.Time{})

	udpSent.Store(0)
	udpDropped.Store(0)
	dropEvery.Store(50) // 2% deterministic RTP loss

	sendDone := make(chan struct{})
	go func() {
		defer close(sendDone)
		for i := 0; i < totalPackets; i++ {
			seq := uint16(int(startSeq) + i)
			pkt := &rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					SequenceNumber: seq,
					Timestamp:      90000 + uint32(seq)*1500,
					Marker:         seq%25 == 0,
				},
				Payload: payload,
			}
			if err := localTrack.WriteRTP(pkt); err != nil {
				return
			}
			// Pace ~1000 pkt/s (~1.5s total) so NACK loop runs over a realistic stream.
			if (i+1)%10 == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
		// Send lossless trailing flush packets outside the measured range so
		// nack.GeneratorSkipLastN(2) advances past the final measured packet.
		for k := 0; k < flushPackets; k++ {
			seq := uint16(int(startSeq) + totalPackets + k)
			if err := localTrack.WriteRTP(&rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					SequenceNumber: seq,
					Timestamp:      90000 + uint32(seq)*1500,
					Marker:         k == flushPackets-1,
				},
				Payload: payload,
			}); err != nil {
				return
			}
		}
	}()

	var mu sync.Mutex
	seen := make(map[uint16]struct{}, totalPackets)
	rxDone := make(chan struct{})
	go func() {
		defer close(rxDone)
		for {
			pkt, _, err := remoteTrack.ReadRTP()
			if err != nil {
				return
			}
			if uint16(pkt.SequenceNumber-startSeq) >= totalPackets {
				continue
			}
			mu.Lock()
			seen[pkt.SequenceNumber] = struct{}{}
			n := len(seen)
			mu.Unlock()
			if n >= totalPackets {
				return
			}
		}
	}()

	<-sendDone
	// Allow NACK retransmissions to settle and verify no lingering NACK storm occurs.
	time.Sleep(500 * time.Millisecond)
	_ = remoteTrack.SetReadDeadline(time.Now())
	<-rxDone

	mu.Lock()
	uniqueReceived := len(seen)
	mu.Unlock()

	sentWire := udpSent.Load()
	droppedWire := udpDropped.Load()
	amplification := float64(sentWire) / float64(totalPackets)
	t.Logf("totalPackets=%d uniqueReceived=%d sentWire=%d droppedWire=%d amplification=%.2fx",
		totalPackets, uniqueReceived, sentWire, droppedWire, amplification)

	if droppedWire == 0 {
		t.Fatal("test setup bug: expected deterministic loss to drop at least one RTP packet")
	}
	if uniqueReceived < totalPackets*995/1000 {
		t.Fatalf("NACK recovery too low: received %d/%d unique packets", uniqueReceived, totalPackets)
	}
	// With 2% loss and healthy NACK, wire packets should be ~1.02x (certainly <= 1.25x).
	// Under Pion's RTX receiveLog bypass storm, this explodes to >2.5x-8x.
	if sentWire > totalPackets*125/100 {
		t.Fatalf("NACK amplification storm detected: sentWire=%d for %d media packets (%.2fx, want <= 1.25x)",
			sentWire, totalPackets, amplification)
	}
}

// TestAgentAnswerStillSupportsRTXForMobileOffers ensures removing RTX from the
// Go controller's AddVideoReceiver offer does not break RTX negotiation when an
// Android/iOS (libwebrtc) controller offers RTX to the Go agent.
func TestAgentAnswerStillSupportsRTXForMobileOffers(t *testing.T) {
	// Build a raw Pion offerer that explicitly includes AV1 + RTX (as Android/iOS libwebrtc does).
	me, err := newVideoMediaEngine()
	if err != nil {
		t.Fatal(err)
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(me))
	mobilePC, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer mobilePC.Close()

	tr, err := mobilePC.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionRecvonly,
	})
	if err != nil {
		t.Fatal(err)
	}
	params, err := VideoCodecParameters(protocol.VideoCodecAV1)
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.SetCodecPreferences(params); err != nil {
		t.Fatal(err)
	}
	offer, err := mobilePC.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(offer.SDP), "rtx/90000") {
		t.Fatalf("simulated mobile offer missing rtx/90000: %s", offer.SDP)
	}

	agent, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddVideoTrack(protocol.VideoCodecAV1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(answer.SDP), "rtx/90000") {
		t.Fatalf("agent answer dropped RTX support for mobile offer: %s", answer.SDP)
	}
}

// TestPeerNACKRecoversKeyframeBurstBeyondDefaultSRTPReplayWindow verifies that
// losing an early packet inside a large 250-packet keyframe burst (far beyond
// RFC 3711's default 64-packet SRTP replay window) still recovers cleanly via
// primary-SSRC NACK without silent SRTP replay rejection.
func TestPeerNACKRecoversKeyframeBurstBeyondDefaultSRTPReplayWindow(t *testing.T) {
	baseNet, err := stdnet.NewNet()
	if err != nil {
		t.Fatal(err)
	}
	const (
		startSeq     = uint16(1)
		totalPackets = 1500
		flushPackets = 4
	)
	var udpSent, udpDropped, dropEvery atomic.Int64
	agentNet := &deterministicLossNet{
		Net:           baseNet,
		dropEvery:     &dropEvery,
		rtpSent:       &udpSent,
		rtpDrop:       &udpDropped,
		measureFilter: true,
		measureStart:  startSeq,
		measureCount:  totalPackets,
	}

	controller, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()

	agent, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true, Net: agentNet})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	if err := controller.AddVideoReceiver(protocol.VideoCodecAV1); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.CreateDataChannel("control", nil); err != nil {
		t.Fatal(err)
	}

	trackCh := make(chan *webrtc.TrackRemote, 1)
	recvCh := make(chan *webrtc.RTPReceiver, 1)
	controller.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeVideo {
			select {
			case trackCh <- track:
				recvCh <- receiver
			default:
			}
		}
	})

	ctrlCands := make(chan webrtc.ICECandidateInit, 32)
	agentCands := make(chan webrtc.ICECandidateInit, 32)
	controller.OnICECandidate(candidateSink(ctrlCands))
	agent.OnICECandidate(candidateSink(agentCands))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	localTrack, videoSender, err := agent.AddVideoTrack(protocol.VideoCodecAV1)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.SetAnswer(answer); err != nil {
		t.Fatal(err)
	}

	go pumpCandidates(ctx, ctrlCands, agent.AddICECandidate)
	go pumpCandidates(ctx, agentCands, controller.AddICECandidate)
	burstSent := make(chan struct{})
	go func() {
		select {
		case <-burstSent:
		case <-ctx.Done():
			return
		}
		buf := make([]byte, 8192)
		for {
			if _, _, err := videoSender.Read(buf); err != nil {
				return
			}
		}
	}()

	connDeadline := time.Now().Add(5 * time.Second)
	for controller.ConnectionState() != webrtc.PeerConnectionStateConnected || agent.ConnectionState() != webrtc.PeerConnectionStateConnected {
		if time.Now().After(connDeadline) {
			t.Fatalf("timed out connecting: ctrl=%s agent=%s", controller.ConnectionState(), agent.ConnectionState())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Send a warmup packet so OnTrack fires and binds nack.GeneratorInterceptor
	// before the keyframe burst starts.
	payload := make([]byte, 200)
	payload[0] = 0x18
	if err := localTrack.WriteRTP(&rtp.Packet{
		Header:  rtp.Header{Version: 2, SequenceNumber: 1, Timestamp: 90000, Marker: true},
		Payload: payload,
	}); err != nil {
		t.Fatal(err)
	}

	var remoteTrack *webrtc.TrackRemote
	var remoteRecv *webrtc.RTPReceiver
	select {
	case remoteTrack = <-trackCh:
		remoteRecv = <-recvCh
	case <-ctx.Done():
		t.Fatal("timed out waiting for remote video track")
	}
	go func() {
		buf := make([]byte, 8192)
		for {
			if _, _, err := remoteRecv.Read(buf); err != nil {
				return
			}
		}
	}()

	// Drain warmup packet #1 (and send #2 to ensure receiveLog is initialized).
	if err := localTrack.WriteRTP(&rtp.Packet{
		Header:  rtp.Header{Version: 2, SequenceNumber: 2, Timestamp: 91500, Marker: true},
		Payload: payload,
	}); err != nil {
		t.Fatal(err)
	}
	_ = remoteTrack.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		pkt, _, err := remoteTrack.ReadRTP()
		if err != nil {
			t.Fatalf("warmup ReadRTP failed: %v", err)
		}
		if pkt.SequenceNumber == 2 {
			break
		}
	}

	// Now send a 250-packet keyframe burst (seq 3..252) dropping exactly packet #10
	// (8th packet of the burst), so highest received seq advances >240 ahead of #10
	// before NACK arrives — well beyond RFC 3711's default 64-packet SRTP replay window.
	const burstStart = 3
	const burstPackets = 250
	const droppedSeq = uint16(10)
	targetWireIndex := udpSent.Load() + int64(droppedSeq-burstStart+1)
	go func() {
		defer close(burstSent)
		for seq := uint16(burstStart); seq < burstStart+burstPackets; seq++ {
			if seq == droppedSeq {
				dropEvery.Store(targetWireIndex)
			} else {
				dropEvery.Store(0)
			}
			_ = localTrack.WriteRTP(&rtp.Packet{
				Header: rtp.Header{
					Version:        2,
					SequenceNumber: seq,
					Timestamp:      93000,
					Marker:         seq == burstStart+burstPackets-1,
				},
				Payload: payload,
			})
		}
		dropEvery.Store(0)
	}()

	recovered := make(chan uint16, 1)
	go func() {
		_ = remoteTrack.SetReadDeadline(time.Now().Add(3 * time.Second))
		var highestSeq uint16
		for {
			pkt, _, err := remoteTrack.ReadRTP()
			if err != nil {
				return
			}
			if pkt.SequenceNumber == droppedSeq {
				recovered <- highestSeq
				return
			}
			if pkt.SequenceNumber > highestSeq {
				highestSeq = pkt.SequenceNumber
			}
		}
	}()

	var highestBeforeRecovery uint16
	select {
	case highestBeforeRecovery = <-recovered:
	case <-time.After(3 * time.Second):
		t.Fatalf("packet #%d inside 250-packet keyframe burst was never recovered (droppedWire=%d, sentWire=%d)",
			droppedSeq, udpDropped.Load(), udpSent.Load())
	}
	if udpDropped.Load() == 0 {
		t.Fatal("test setup bug: expected packet #10 to be dropped at least once")
	}
	if highestBeforeRecovery < droppedSeq+100 {
		t.Fatalf("test setup bug: packet #%d recovered at highestSeq=%d (replay delta=%d <= 64 default window)",
			droppedSeq, highestBeforeRecovery, int(highestBeforeRecovery)-int(droppedSeq))
	}
}

type delayedLossNet struct {
	transport.Net
	oneWayDelay   time.Duration
	dropEvery     *atomic.Int64
	rtpSent       *atomic.Int64
	rtpDrop       *atomic.Int64
	measureFilter bool
	measureStart  uint16
	measureCount  uint16
}

func (n *delayedLossNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, locAddr)
	if err != nil {
		return nil, err
	}
	return &delayedLossUDPConn{
		UDPConn:       c,
		oneWayDelay:   n.oneWayDelay,
		dropEvery:     n.dropEvery,
		rtpSent:       n.rtpSent,
		rtpDrop:       n.rtpDrop,
		measureFilter: n.measureFilter,
		measureStart:  n.measureStart,
		measureCount:  n.measureCount,
	}, nil
}

type delayedLossUDPConn struct {
	transport.UDPConn
	oneWayDelay   time.Duration
	dropEvery     *atomic.Int64
	rtpSent       *atomic.Int64
	rtpDrop       *atomic.Int64
	measureFilter bool
	measureStart  uint16
	measureCount  uint16
}

func (c *delayedLossUDPConn) interceptOutbound(p []byte) bool {
	if len(p) < 12 || (p[0]&0xc0) != 0x80 {
		return false
	}
	if p[1] >= 200 && p[1] <= 209 {
		return false
	}
	pt := p[1] & 0x7f
	if pt != 45 && pt != 46 && pt != 96 && pt != 97 && pt != 98 && pt != 99 {
		return false
	}
	if c.measureFilter {
		seq := binary.BigEndian.Uint16(p[2:4])
		if uint16(seq-c.measureStart) >= c.measureCount {
			return false
		}
	}
	n := c.rtpSent.Add(1)
	every := c.dropEvery.Load()
	if every > 0 && n%every == 0 {
		c.rtpDrop.Add(1)
		return true
	}
	return false
}

func (c *delayedLossUDPConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if c.interceptOutbound(p) {
		return len(p), nil
	}
	if c.oneWayDelay > 0 {
		cp := append([]byte(nil), p...)
		time.AfterFunc(c.oneWayDelay, func() {
			_, _ = c.UDPConn.WriteTo(cp, addr)
		})
		return len(p), nil
	}
	return c.UDPConn.WriteTo(p, addr)
}

func (c *delayedLossUDPConn) WriteToUDP(p []byte, addr *net.UDPAddr) (int, error) {
	if c.interceptOutbound(p) {
		return len(p), nil
	}
	if c.oneWayDelay > 0 {
		cp := append([]byte(nil), p...)
		time.AfterFunc(c.oneWayDelay, func() {
			_, _ = c.UDPConn.WriteToUDP(cp, addr)
		})
		return len(p), nil
	}
	return c.UDPConn.WriteToUDP(p, addr)
}

// TestPeerNACKRecoversUnderWANLatencyAndSeqWraparound verifies that NACK
// recovery works reliably across realistic WAN RTT (including 110ms relay with
// dropped retransmits) and across uint16 RTP sequence number wraparound without
// NACK exhaustion or amplification storms.
func TestPeerNACKRecoversUnderWANLatencyAndSeqWraparound(t *testing.T) {
	cases := []struct {
		name      string
		rtt       time.Duration
		dropEvery int64
		startSeq  uint16
		maxAmp    float64
	}{
		{name: "wan_60ms_2pct_wraparound", rtt: 60 * time.Millisecond, dropEvery: 50, startSeq: 65000, maxAmp: 1.30},
		{name: "relay_110ms_10pct_double_loss", rtt: 110 * time.Millisecond, dropEvery: 10, startSeq: 10, maxAmp: 2.00},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseNet, err := stdnet.NewNet()
			if err != nil {
				t.Fatal(err)
			}
			const (
				totalPackets = 1000
				flushPackets = 4
			)
			var udpSent, udpDropped, dropEvery, zeroDrop atomic.Int64
			agentNet := &delayedLossNet{
				Net:           baseNet,
				oneWayDelay:   tc.rtt / 2,
				dropEvery:     &dropEvery,
				rtpSent:       &udpSent,
				rtpDrop:       &udpDropped,
				measureFilter: true,
				measureStart:  tc.startSeq,
				measureCount:  totalPackets,
			}
			ctrlNet := &delayedLossNet{
				Net:         baseNet,
				oneWayDelay: tc.rtt / 2,
				dropEvery:   &zeroDrop,
				rtpSent:     new(atomic.Int64),
				rtpDrop:     new(atomic.Int64),
			}

			controller, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true, Net: ctrlNet})
			if err != nil {
				t.Fatal(err)
			}
			defer controller.Close()

			agent, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true, Net: agentNet})
			if err != nil {
				t.Fatal(err)
			}
			defer agent.Close()

			if err := controller.AddVideoReceiver(protocol.VideoCodecAV1); err != nil {
				t.Fatal(err)
			}
			if _, err := controller.CreateDataChannel("control", nil); err != nil {
				t.Fatal(err)
			}

			trackCh := make(chan *webrtc.TrackRemote, 1)
			recvCh := make(chan *webrtc.RTPReceiver, 1)
			controller.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
				if track.Kind() == webrtc.RTPCodecTypeVideo {
					select {
					case trackCh <- track:
						recvCh <- receiver
					default:
					}
				}
			})

			ctrlCands := make(chan webrtc.ICECandidateInit, 32)
			agentCands := make(chan webrtc.ICECandidateInit, 32)
			controller.OnICECandidate(candidateSink(ctrlCands))
			agent.OnICECandidate(candidateSink(agentCands))

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			offer, err := controller.CreateOffer(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(offer.SDP), "rtx/90000") {
				t.Fatalf("desktop receiver offer unexpectedly negotiated RTX: %s", offer.SDP)
			}
			if err := agent.SetRemoteOffer(offer); err != nil {
				t.Fatal(err)
			}
			localTrack, videoSender, err := agent.AddVideoTrack(protocol.VideoCodecAV1)
			if err != nil {
				t.Fatal(err)
			}
			answer, err := agent.CreateAnswer(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(answer.SDP), "rtx/90000") {
				t.Fatalf("agent answer unexpectedly included RTX for desktop offer: %s", answer.SDP)
			}
			if err := controller.SetAnswer(answer); err != nil {
				t.Fatal(err)
			}

			go pumpCandidates(ctx, ctrlCands, agent.AddICECandidate)
			go pumpCandidates(ctx, agentCands, controller.AddICECandidate)
			go func() {
				buf := make([]byte, 8192)
				for {
					if _, _, err := videoSender.Read(buf); err != nil {
						return
					}
				}
			}()

			connDeadline := time.Now().Add(5 * time.Second)
			for controller.ConnectionState() != webrtc.PeerConnectionStateConnected || agent.ConnectionState() != webrtc.PeerConnectionStateConnected {
				if time.Now().After(connDeadline) {
					t.Fatalf("timed out connecting: ctrl=%s agent=%s", controller.ConnectionState(), agent.ConnectionState())
				}
				time.Sleep(10 * time.Millisecond)
			}

			payload := make([]byte, 200)
			payload[0] = 0x18
			if err := localTrack.WriteRTP(&rtp.Packet{
				Header:  rtp.Header{Version: 2, SequenceNumber: uint16(tc.startSeq - 1), Timestamp: 88000, Marker: true},
				Payload: payload,
			}); err != nil {
				t.Fatal(err)
			}
			var remoteTrack *webrtc.TrackRemote
			var remoteRecv *webrtc.RTPReceiver
			select {
			case remoteTrack = <-trackCh:
				remoteRecv = <-recvCh
			case <-ctx.Done():
				t.Fatal("timed out waiting for remote video track")
			}
			go func() {
				buf := make([]byte, 8192)
				for {
					if _, _, err := remoteRecv.Read(buf); err != nil {
						return
					}
				}
			}()
			_ = remoteTrack.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, _, err := remoteTrack.ReadRTP(); err != nil {
				t.Fatalf("warmup ReadRTP failed: %v", err)
			}
			_ = remoteTrack.SetReadDeadline(time.Time{})

			udpSent.Store(0)
			udpDropped.Store(0)
			dropEvery.Store(tc.dropEvery)

			sendDone := make(chan struct{})
			go func() {
				defer close(sendDone)
				for i := 0; i < totalPackets; i++ {
					seq := uint16(int(tc.startSeq) + i)
					if err := localTrack.WriteRTP(&rtp.Packet{
						Header: rtp.Header{
							Version:        2,
							SequenceNumber: seq,
							Timestamp:      90000 + uint32(i/25)*1500,
							Marker:         (i+1)%25 == 0,
						},
						Payload: payload,
					}); err != nil {
						return
					}
					if (i+1)%10 == 0 {
						time.Sleep(10 * time.Millisecond)
					}
				}
				// Send lossless trailing flush packets outside the measured range so
				// nack.GeneratorSkipLastN(2) advances past the final measured packet.
				for k := 0; k < flushPackets; k++ {
					seq := uint16(int(tc.startSeq) + totalPackets + k)
					if err := localTrack.WriteRTP(&rtp.Packet{
						Header: rtp.Header{
							Version:        2,
							SequenceNumber: seq,
							Timestamp:      90000 + uint32((totalPackets+k)/25)*1500,
							Marker:         k == flushPackets-1,
						},
						Payload: payload,
					}); err != nil {
						return
					}
				}
			}()

			var mu sync.Mutex
			seen := make(map[uint16]struct{}, totalPackets)
			rxDone := make(chan struct{})
			go func() {
				defer close(rxDone)
				for {
					pkt, _, err := remoteTrack.ReadRTP()
					if err != nil {
						return
					}
					if uint16(pkt.SequenceNumber-tc.startSeq) >= totalPackets {
						continue
					}
					mu.Lock()
					seen[pkt.SequenceNumber] = struct{}{}
					n := len(seen)
					mu.Unlock()
					if n >= totalPackets {
						return
					}
				}
			}()

			<-sendDone
			time.Sleep(600 * time.Millisecond)
			_ = remoteTrack.SetReadDeadline(time.Now())
			<-rxDone

			mu.Lock()
			unique := len(seen)
			mu.Unlock()
			sentWire := udpSent.Load()
			droppedWire := udpDropped.Load()
			amp := float64(sentWire) / float64(totalPackets)
			t.Logf("rtt=%s drop=1/%d unique=%d/%d sentWire=%d dropped=%d amp=%.2fx",
				tc.rtt, tc.dropEvery, unique, totalPackets, sentWire, droppedWire, amp)

			if droppedWire == 0 {
				t.Fatal("test setup bug: expected deterministic loss to drop at least one RTP packet")
			}
			if unique < totalPackets*995/1000 {
				t.Fatalf("NACK recovery under %s RTT too low: received %d/%d unique packets", tc.rtt, unique, totalPackets)
			}
			if amp > tc.maxAmp {
				t.Fatalf("NACK amplification under %s RTT too high: %.2fx (want <= %.2fx)", tc.rtt, amp, tc.maxAmp)
			}
		})
	}
}

func TestVideoNACKGeneratorIntervalIsLowLatency(t *testing.T) {
	if videoNACKGeneratorInterval != 6*time.Millisecond {
		t.Fatalf("videoNACKGeneratorInterval = %s, want 6ms", videoNACKGeneratorInterval)
	}
	p := &nackPacerInterceptor{
		cooldown: videoNACKRetryCooldown,
		maxSent:  videoNACKMaxSentPerPacket,
		sent:     make(map[uint32]map[uint16]nackSentRecord),
	}
	t0 := time.Unix(1_700_000_000, 0)
	pkt := &rtcp.TransportLayerNack{
		SenderSSRC: 1,
		MediaSSRC:  42,
		Nacks:      rtcp.NackPairsFromSequenceNumbers([]uint16{100, 101}),
	}
	// First NACK fires immediately (0ms delay on 6ms generator tick).
	if got := p.filterPackets([]rtcp.Packet{pkt}, t0); len(got) != 1 {
		t.Fatalf("first NACK = %d packets, want 1", len(got))
	}
	// Duplicate NACK 6ms later is suppressed until cooldown elapses.
	if got := p.filterPackets([]rtcp.Packet{pkt}, t0.Add(6*time.Millisecond)); len(got) != 0 {
		t.Fatalf("duplicate NACK at +6ms = %d packets, want 0", len(got))
	}
	// Retry after cooldown passes cleanly.
	if got := p.filterPackets([]rtcp.Packet{pkt}, t0.Add(videoNACKRetryCooldown)); len(got) != 1 {
		t.Fatalf("retry NACK at +cooldown = %d packets, want 1", len(got))
	}
}

func TestNACKPacerRTTAdaptiveCooldownAndPersistence(t *testing.T) {
	// Cooldown clamping: clamp(rtt+10ms, 25ms, 150ms).
	if got := nackCooldownForRTT(0); got != videoNACKRetryCooldown {
		t.Fatalf("cooldown(0) = %s, want %s", got, videoNACKRetryCooldown)
	}
	if got := nackCooldownForRTT(2 * time.Millisecond); got != 25*time.Millisecond {
		t.Fatalf("cooldown(2ms LAN) = %s, want 25ms floor", got)
	}
	if got := nackCooldownForRTT(60 * time.Millisecond); got != 70*time.Millisecond {
		t.Fatalf("cooldown(60ms WAN) = %s, want 70ms", got)
	}
	if got := nackCooldownForRTT(120 * time.Millisecond); got != 130*time.Millisecond {
		t.Fatalf("cooldown(120ms WAN) = %s, want 130ms", got)
	}
	if got := nackCooldownForRTT(250 * time.Millisecond); got != 150*time.Millisecond {
		t.Fatalf("cooldown(250ms high RTT) = %s, want 150ms cap", got)
	}

	// Simulate 120ms WAN link: cooldown adapts to 130ms via RTCP SR/RR round trip
	// and persists for ~1000ms instead of giving up at 240ms or spamming 5x/RTT.
	p := newNACKPacerInterceptor()
	t0 := time.Unix(1_700_000_000, 0)
	ntp := (uint64(0x12345678) << 16)
	lsr := uint32((ntp >> 16) & 0xffffffff)
	p.recordOutgoingSR([]rtcp.Packet{&rtcp.SenderReport{SSRC: 1, NTPTime: ntp}}, t0)
	// RR arrives 130ms later with 10ms DLSR -> measured RTT = 120ms -> cooldown = 130ms.
	dlsr := uint32(10 * 65536 / 1000)
	p.observeIncomingRTCP([]rtcp.Packet{
		&rtcp.ReceiverReport{
			SSRC: 2,
			Reports: []rtcp.ReceptionReport{{
				SSRC:             1,
				LastSenderReport: lsr,
				Delay:            dlsr,
			}},
		},
	}, t0.Add(130*time.Millisecond))
	if got := p.effectiveCooldown(); got < 128*time.Millisecond || got > 132*time.Millisecond {
		t.Fatalf("SR/RR-derived cooldown = %s, want ~130ms", got)
	}

	// Feed 6ms ticks for 1200ms on a 120ms WAN link (cooldown ~130ms).
	// Verify: (a) no duplicate NACK spam within 130ms, (b) persists past 700ms,
	// (c) stops cleanly after the 1000ms persistence window.
	pkt := &rtcp.TransportLayerNack{
		SenderSSRC: 1,
		MediaSSRC:  42,
		Nacks:      rtcp.NackPairsFromSequenceNumbers([]uint16{500}),
	}
	var sentTimes []time.Duration
	base := t0.Add(200 * time.Millisecond)
	for ms := time.Duration(0); ms <= 1200*time.Millisecond; ms += 6 * time.Millisecond {
		if got := p.filterPackets([]rtcp.Packet{pkt}, base.Add(ms)); len(got) == 1 {
			sentTimes = append(sentTimes, ms)
		}
	}
	if len(sentTimes) < 6 || len(sentTimes) > 10 {
		t.Fatalf("120ms WAN NACK send count over 1.2s = %d (%v), want 6..10", len(sentTimes), sentTimes)
	}
	if sentTimes[0] != 0 {
		t.Fatalf("first NACK delayed by %s, want 0", sentTimes[0])
	}
	if sentTimes[len(sentTimes)-1] < 750*time.Millisecond {
		t.Fatalf("WAN NACK gave up too early at %s, want persistence >= 750ms", sentTimes[len(sentTimes)-1])
	}
	if sentTimes[len(sentTimes)-1] > 1000*time.Millisecond {
		t.Fatalf("WAN NACK persisted past 1000ms window: %s", sentTimes[len(sentTimes)-1])
	}
	for i := 1; i < len(sentTimes); i++ {
		if gap := sentTimes[i] - sentTimes[i-1]; gap < 128*time.Millisecond {
			t.Fatalf("duplicate NACK spam on 120ms WAN: gap[%d]=%s < 128ms", i, gap)
		}
	}
}
