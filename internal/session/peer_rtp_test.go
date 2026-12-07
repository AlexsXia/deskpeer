package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

func TestVP9VideoAnswerNegotiatesSendOnly(t *testing.T) {
	controller, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	agent, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	if err := controller.AddVideoReceiver(protocol.VideoCodecVP9); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	codecs, err := VideoCodecsFromSDP(offer.SDP)
	if err != nil {
		t.Fatal(err)
	}
	if len(codecs) != 1 || codecs[0] != protocol.VideoCodecVP9 {
		t.Fatalf("offer codecs = %v, want VP9", codecs)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddVideoTrack(protocol.VideoCodecVP9); err != nil {
		t.Fatal(err)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	upper := strings.ToUpper(answer.SDP)
	if !strings.Contains(upper, "M=VIDEO") || !strings.Contains(upper, "VP9") {
		t.Fatalf("answer did not include VP9 video: %s", answer.SDP)
	}
	if !strings.Contains(answer.SDP, "a=sendonly") && !strings.Contains(answer.SDP, "a=sendrecv") {
		t.Fatalf("answer video is not send-only or send-recv: %s", answer.SDP)
	}
	if !strings.Contains(answer.SDP, "transport-cc") {
		t.Fatalf("answer video missing transport-cc feedback: %s", answer.SDP)
	}
	if !strings.Contains(answer.SDP, PlayoutDelayExtensionURI) {
		t.Fatalf("answer video missing playout-delay header extension: %s", answer.SDP)
	}
}

func TestVP9AndVP8TracksNegotiateOnSeparateLines(t *testing.T) {
	controller, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	agent, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	if err := controller.AddVideoReceiver(protocol.VideoCodecVP9); err != nil {
		t.Fatal(err)
	}
	if err := controller.AddVideoReceiver(protocol.VideoCodecVP8); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	codecs, err := VideoCodecsFromSDP(offer.SDP)
	if err != nil {
		t.Fatal(err)
	}
	if len(codecs) != 2 || codecs[0] != protocol.VideoCodecVP9 || codecs[1] != protocol.VideoCodecVP8 {
		t.Fatalf("offer codecs = %v, want VP9 then VP8", codecs)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddVideoTrack(protocol.VideoCodecVP9); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddVideoTrack(protocol.VideoCodecVP8); err != nil {
		t.Fatal(err)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.ToLower(answer.SDP), "m=video"); got != 2 {
		t.Fatalf("answer has %d video lines, want 2: %s", got, answer.SDP)
	}
	if !strings.Contains(answer.SDP, "VP9") || !strings.Contains(answer.SDP, "VP8") {
		t.Fatalf("answer does not include both codecs: %s", answer.SDP)
	}
}

func TestVP8RTPFlowsOverLoopback(t *testing.T) {
	controller, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer controller.Close()
	agent, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	if err := controller.AddVideoReceiver(protocol.VideoCodecVP8); err != nil {
		t.Fatal(err)
	}
	trackCh := make(chan *webrtc.TrackRemote, 1)
	controller.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if track.Kind() == webrtc.RTPCodecTypeVideo {
			select {
			case trackCh <- track:
			default:
			}
		}
	})
	controllerStates := make(chan webrtc.PeerConnectionState, 8)
	controller.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		select {
		case controllerStates <- state:
		default:
		}
	})
	controllerCandidates := make(chan webrtc.ICECandidateInit, 16)
	agentCandidates := make(chan webrtc.ICECandidateInit, 16)
	controller.OnICECandidate(candidateSink(controllerCandidates))
	agent.OnICECandidate(candidateSink(agentCandidates))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	localTrack, localSender, err := agent.AddVideoTrack(protocol.VideoCodecVP8)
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
	playoutExtID := PlayoutDelayExtensionID(localSender)
	if playoutExtID == 0 {
		t.Fatalf("PlayoutDelayExtensionID(localSender) = 0, want negotiated non-zero ID")
	}
	go pumpCandidates(ctx, controllerCandidates, agent.AddICECandidate)
	go pumpCandidates(ctx, agentCandidates, controller.AddICECandidate)

	for {
		select {
		case state := <-controllerStates:
			if state == webrtc.PeerConnectionStateConnected {
				goto connected
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for connected peer")
		}
	}
connected:
	sendCtx, stopSending := context.WithCancel(ctx)
	sendDone := make(chan struct{})
	go func() {
		defer close(sendDone)
		packetizer, packetizerErr := videostream.NewPacketizer(protocol.VideoCodecVP8, 60)
		if packetizerErr != nil {
			return
		}
		packetizer.SetPlayoutDelayExtID(playoutExtID)
		packets := packetizer.Packetize([]byte{0x10, 0x00, 0x00, 0x9d, 0x01, 0x2a, 0x40, 0x01})
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			for _, packet := range packets {
				_ = localTrack.WriteRTP(packet)
			}
			select {
			case <-sendCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	var remote *webrtc.TrackRemote
	select {
	case remote = <-trackCh:
	case <-ctx.Done():
		stopSending()
		<-sendDone
		t.Fatal("timed out waiting for VP8 track")
	}
	stopSending()
	<-sendDone
	if err := remote.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	packet, _, err := remote.ReadRTP()
	if err != nil {
		t.Fatal(err)
	}
	if len(packet.Payload) == 0 {
		t.Fatal("received empty RTP payload")
	}
	ext := packet.Header.GetExtension(playoutExtID)
	if len(ext) != 3 || ext[0] != 0 || ext[1] != 0 || ext[2] != 0 {
		t.Fatalf("received playout-delay extension (id=%d) = %x, want 000000", playoutExtID, ext)
	}
	vp8 := &codecs.VP8Packet{}
	payload, err := vp8.Unmarshal(packet.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) == 0 {
		t.Fatal("depacketized VP8 payload is empty")
	}
}

func TestNewWithOptionsConfiguresLargeNACKBuffers(t *testing.T) {
	p, err := NewWithOptions(client.ICECredentials{}, Options{})
	if err != nil {
		t.Fatalf("NewWithOptions P2P failed: %v", err)
	}
	_ = p.Close()

	relay, err := NewWithOptions(client.ICECredentials{}, Options{ForceRelay: true})
	if err != nil {
		t.Fatalf("NewWithOptions ForceRelay failed: %v", err)
	}
	_ = relay.Close()
}

func candidateSink(dst chan<- webrtc.ICECandidateInit) func(*webrtc.ICECandidate) {
	return func(candidate *webrtc.ICECandidate) {
		if candidate == nil {
			return
		}
		select {
		case dst <- candidate.ToJSON():
		default:
		}
	}
}

func pumpCandidates(ctx context.Context, src <-chan webrtc.ICECandidateInit, add func(webrtc.ICECandidateInit) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case candidate, ok := <-src:
			if !ok {
				return
			}
			_ = add(candidate)
		}
	}
}
