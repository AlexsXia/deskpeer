package session

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/h264stream"
)

func TestH264VideoAnswerNegotiatesSendOnly(t *testing.T) {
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

	if err := controller.AddVideoReceiver(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddH264Track(h264stream.FmtpLine(1920, 1080, 60)); err != nil {
		t.Fatal(err)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	upper := strings.ToUpper(answer.SDP)
	if !strings.Contains(upper, "M=VIDEO") || !strings.Contains(upper, "H264") {
		t.Fatalf("answer did not include H264 video: %s", answer.SDP)
	}
	if !strings.Contains(answer.SDP, "a=sendonly") && !strings.Contains(answer.SDP, "a=sendrecv") {
		t.Fatalf("answer video is not send-only or send-recv: %s", answer.SDP)
	}
}

func TestH264RTPFlowsOverLoopback(t *testing.T) {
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

	if err := controller.AddVideoReceiver(); err != nil {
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
	localTrack, _, err := agent.AddH264Track(h264stream.FmtpLine(1920, 1080, 60))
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
		packetizer := h264stream.NewPacketizer(60)
		packets := packetizer.Packetize([]byte{0, 0, 0, 1, 0x65, 0x80, 0x01})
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
		t.Fatal("timed out waiting for H264 track")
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
	nal, err := (&codecs.H264Packet{}).Unmarshal(packet.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(nal, []byte{0, 0, 0, 1}) && !bytes.HasPrefix(nal, []byte{0, 0, 1}) {
		t.Fatalf("depacketized H264 has no Annex-B start code: %x", nal)
	}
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
		case candidate := <-src:
			_ = add(candidate)
		}
	}
}
