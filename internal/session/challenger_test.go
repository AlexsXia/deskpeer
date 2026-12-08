package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestWirePacerAllPrimaryPTsNeverDroppedWhilePT112FECDropped(t *testing.T) {
	primaryStreams := []struct {
		mime string
		pt   uint8
	}{
		{webrtc.MimeTypeAV1, 45},
		{webrtc.MimeTypeVP8, 96},
		{webrtc.MimeTypeVP9, 98},
		{webrtc.MimeTypeH265, 104},
		{webrtc.MimeTypeH265, 106},
		{webrtc.MimeTypeH264, 108},
		{webrtc.MimeTypeH264, 110},
	}

	// 1) TURN cap <= 6 Mbps: PT 112 FEC dropped, ALL primary PTs never dropped.
	limiterLow := newVideoWireRateLimiter()
	defer limiterLow.Close()
	limiterLow.SetRateBps(videoWirePacerFECCapDisableBps)

	icLow, err := (videoWirePacerFactory{limiter: limiterLow}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	fecLowWritten := 0
	fecLowWriter := icLow.BindLocalStream(&interceptor.StreamInfo{
		MimeType:    MimeTypeFEC,
		PayloadType: uint8(FECPayloadType),
	}, interceptor.RTPWriterFunc(func(_ *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
		fecLowWritten++
		return len(payload), nil
	}))
	if _, err := fecLowWriter.Write(&rtp.Header{Version: 2, PayloadType: uint8(FECPayloadType), SequenceNumber: 1}, make([]byte, 200), nil); err != nil {
		t.Fatal(err)
	}
	if fecLowWritten != 0 {
		t.Fatalf("PT 112 FEC wrote %d packets at 6 Mbps cap, want 0", fecLowWritten)
	}

	for _, ps := range primaryStreams {
		written := 0
		w := icLow.BindLocalStream(&interceptor.StreamInfo{
			MimeType:    ps.mime,
			PayloadType: ps.pt,
		}, interceptor.RTPWriterFunc(func(_ *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
			written++
			return len(payload), nil
		}))
		// Saturate debt beyond 150ms before writing each primary packet.
		limiterLow.mu.Lock()
		limiterLow.debtEnd = time.Now().Add(videoWirePacerMaxDebt + wirePacerBurstWindow(videoWirePacerFECCapDisableBps) + 50*time.Millisecond)
		limiterLow.mu.Unlock()
		if _, err := w.Write(&rtp.Header{Version: 2, PayloadType: ps.pt, SequenceNumber: 1}, make([]byte, 200), nil); err != nil {
			t.Fatalf("primary PT %d Write: %v", ps.pt, err)
		}
		if written != 1 {
			t.Fatalf("primary PT %d (%s) was dropped under 6 Mbps cap + >=150ms debt", ps.pt, ps.mime)
		}
	}

	// 2) TURN cap > 6 Mbps (12 Mbps) with >= 150ms debt: PT 112 FEC dropped, ALL primary PTs never dropped.
	limiterDebt := newVideoWireRateLimiter()
	defer limiterDebt.Close()
	limiterDebt.SetRateBps(12_000_000)

	icDebt, err := (videoWirePacerFactory{limiter: limiterDebt}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	fecDebtWritten := 0
	fecDebtWriter := icDebt.BindLocalStream(&interceptor.StreamInfo{
		MimeType:    MimeTypeFEC,
		PayloadType: uint8(FECPayloadType),
	}, interceptor.RTPWriterFunc(func(_ *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
		fecDebtWritten++
		return len(payload), nil
	}))
	limiterDebt.mu.Lock()
	limiterDebt.debtEnd = time.Now().Add(videoWirePacerMaxDebt + wirePacerBurstWindow(12_000_000) + 25*time.Millisecond)
	limiterDebt.mu.Unlock()
	if _, err := fecDebtWriter.Write(&rtp.Header{Version: 2, PayloadType: uint8(FECPayloadType), SequenceNumber: 1}, make([]byte, 400), nil); err != nil {
		t.Fatal(err)
	}
	if fecDebtWritten != 0 {
		t.Fatalf("PT 112 FEC wrote %d packets under >=150ms TURN debt, want 0", fecDebtWritten)
	}

	for _, ps := range primaryStreams {
		written := 0
		w := icDebt.BindLocalStream(&interceptor.StreamInfo{
			MimeType:    ps.mime,
			PayloadType: ps.pt,
		}, interceptor.RTPWriterFunc(func(_ *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
			written++
			return len(payload), nil
		}))
		limiterDebt.mu.Lock()
		limiterDebt.debtEnd = time.Now().Add(videoWirePacerMaxDebt + wirePacerBurstWindow(12_000_000) + 25*time.Millisecond)
		limiterDebt.mu.Unlock()
		if _, err := w.Write(&rtp.Header{Version: 2, PayloadType: ps.pt, SequenceNumber: 1}, make([]byte, 400), nil); err != nil {
			t.Fatalf("primary PT %d Write under debt: %v", ps.pt, err)
		}
		if written != 1 {
			t.Fatalf("primary PT %d (%s) was dropped under >=150ms TURN debt", ps.pt, ps.mime)
		}
	}
}

func TestMultiProfileSDPNegotiationAndFallbackCodecs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Test HEVC profile-id=1, H264 High (640033), H264 Baseline (42e01f), and fallbacks AV1/VP9/VP8.
	cases := []struct {
		name         string
		offerCodecs  []protocol.VideoCodec
		answerCodec  protocol.VideoCodec
		answerFmtp   string
		expectSubstr string
	}{
		{
			name:         "HEVC_Main_profile1",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecHEVC, protocol.VideoCodecAV1},
			answerCodec:  protocol.VideoCodecHEVC,
			answerFmtp:   HEVCMainFmtp,
			expectSubstr: "profile-id=1",
		},
		{
			name:         "HEVC_444_profile4",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecHEVC},
			answerCodec:  protocol.VideoCodecHEVC,
			answerFmtp:   HEVC444Fmtp,
			expectSubstr: "profile-id=4",
		},
		{
			name:         "H264_High_640033",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecH264, protocol.VideoCodecVP9},
			answerCodec:  protocol.VideoCodecH264,
			answerFmtp:   H264HighFmtp,
			expectSubstr: "profile-level-id=640033",
		},
		{
			name:         "H264_Baseline_42e01f",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecH264},
			answerCodec:  protocol.VideoCodecH264,
			answerFmtp:   H264BaselineFmtp,
			expectSubstr: "profile-level-id=42e01f",
		},
		{
			name:         "Fallback_AV1",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecAV1},
			answerCodec:  protocol.VideoCodecAV1,
			answerFmtp:   "",
			expectSubstr: "AV1/90000",
		},
		{
			name:         "Fallback_VP9",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecVP9},
			answerCodec:  protocol.VideoCodecVP9,
			answerFmtp:   "profile-id=0",
			expectSubstr: "VP9/90000",
		},
		{
			name:         "Fallback_VP8",
			offerCodecs:  []protocol.VideoCodec{protocol.VideoCodecVP8},
			answerCodec:  protocol.VideoCodecVP8,
			answerFmtp:   "",
			expectSubstr: "VP8/90000",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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

			for _, c := range tc.offerCodecs {
				if err := controller.AddVideoReceiver(c); err != nil {
					t.Fatalf("AddVideoReceiver(%s): %v", c, err)
				}
			}
			offer, err := controller.CreateOffer(ctx)
			if err != nil {
				t.Fatalf("CreateOffer: %v", err)
			}
			offeredCodecs, err := VideoCodecsFromSDP(offer.SDP)
			if err != nil {
				t.Fatalf("VideoCodecsFromSDP: %v", err)
			}
			if len(offeredCodecs) == 0 {
				t.Fatalf("VideoCodecsFromSDP returned empty for offer:\n%s", offer.SDP)
			}

			if err := agent.SetRemoteOffer(offer); err != nil {
				t.Fatalf("SetRemoteOffer: %v", err)
			}
			if _, _, err := agent.AddVideoTrackWithFmtp(tc.answerCodec, tc.answerFmtp); err != nil {
				t.Fatalf("AddVideoTrackWithFmtp(%s, %q): %v", tc.answerCodec, tc.answerFmtp, err)
			}
			answer, err := agent.CreateAnswer(ctx)
			if err != nil {
				t.Fatalf("CreateAnswer: %v", err)
			}
			if !strings.Contains(answer.SDP, tc.expectSubstr) {
				t.Fatalf("answer SDP missing %q:\n%s", tc.expectSubstr, answer.SDP)
			}
			if err := controller.SetAnswer(answer); err != nil {
				t.Fatalf("SetAnswer: %v", err)
			}
		})
	}
}
