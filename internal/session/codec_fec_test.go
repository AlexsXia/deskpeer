package session

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

func TestMediaEngineNonCollidingPayloadTypesAndMultiProfileCodecs(t *testing.T) {
	seenPT := make(map[webrtc.PayloadType]string)
	for _, codec := range []protocol.VideoCodec{
		protocol.VideoCodecAV1,
		protocol.VideoCodecVP8,
		protocol.VideoCodecVP9,
		protocol.VideoCodecHEVC,
		protocol.VideoCodecH264,
	} {
		params, err := VideoCodecParameters(codec)
		if err != nil {
			t.Fatalf("VideoCodecParameters(%s): %v", codec, err)
		}
		for _, p := range params {
			if p.PayloadType == FECPayloadType {
				t.Fatalf("codec %s collided with FECPayloadType %d", codec, FECPayloadType)
			}
			if prev, exists := seenPT[p.PayloadType]; exists {
				t.Fatalf("payload type %d collided between %s and %s", p.PayloadType, prev, codec)
			}
			seenPT[p.PayloadType] = string(codec) + ":" + p.MimeType
		}
	}

	// Verify exact PT assignments from SPEC.md.
	wantPTs := map[webrtc.PayloadType]string{
		45:  "av1:video/AV1",
		46:  "av1:video/rtx",
		96:  "vp8:video/VP8",
		97:  "vp8:video/rtx",
		98:  "vp9:video/VP9",
		99:  "vp9:video/rtx",
		104: "hevc:video/H265",
		105: "hevc:video/rtx",
		106: "hevc:video/H265",
		107: "hevc:video/rtx",
		108: "h264:video/H264",
		109: "h264:video/rtx",
		110: "h264:video/H264",
		111: "h264:video/rtx",
	}
	for pt, want := range wantPTs {
		if got := seenPT[pt]; got != want {
			t.Errorf("PT %d = %q, want %q", pt, got, want)
		}
	}

	// VideoReceiverCodecParameters preserves multi-profile PTs without RTX.
	hevcRx, err := VideoReceiverCodecParameters(protocol.VideoCodecHEVC)
	if err != nil {
		t.Fatal(err)
	}
	if len(hevcRx) != 2 || hevcRx[0].PayloadType != 104 || hevcRx[1].PayloadType != 106 {
		t.Fatalf("HEVC receiver params = %+v, want PTs [104, 106] without RTX", hevcRx)
	}
	if hevcRx[0].SDPFmtpLine != HEVCMainFmtp || hevcRx[1].SDPFmtpLine != HEVC444Fmtp {
		t.Fatalf("HEVC receiver fmtps = (%q, %q), want (%q, %q)", hevcRx[0].SDPFmtpLine, hevcRx[1].SDPFmtpLine, HEVCMainFmtp, HEVC444Fmtp)
	}

	h264Rx, err := VideoReceiverCodecParameters(protocol.VideoCodecH264)
	if err != nil {
		t.Fatal(err)
	}
	if len(h264Rx) != 2 || h264Rx[0].PayloadType != 108 || h264Rx[1].PayloadType != 110 {
		t.Fatalf("H264 receiver params = %+v, want PTs [108, 110] without RTX", h264Rx)
	}
	for _, p := range append(hevcRx, h264Rx...) {
		if strings.EqualFold(p.MimeType, webrtc.MimeTypeRTX) {
			t.Fatalf("VideoReceiverCodecParameters leaked RTX: %+v", p)
		}
	}
}

func TestVideoCodecsFromSDPParsesMultiCodecAndIgnoresFEC(t *testing.T) {
	sdp := strings.Join([]string{
		"v=0",
		"o=- 1 2 IN IP4 127.0.0.1",
		"s=-",
		"t=0 0",
		"m=video 9 UDP/TLS/RTP/SAVPF 104 106 45 108 110 98 96 112",
		"a=rtpmap:104 H265/90000",
		"a=fmtp:104 profile-id=1",
		"a=rtpmap:106 H265/90000",
		"a=fmtp:106 profile-id=4",
		"a=rtpmap:45 AV1/90000",
		"a=rtpmap:108 H264/90000",
		"a=fmtp:108 level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=640033",
		"a=rtpmap:110 H264/90000",
		"a=fmtp:110 level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		"a=rtpmap:98 VP9/90000",
		"a=rtpmap:96 VP8/90000",
		"a=rtpmap:112 x-deskpeer-fec/90000",
	}, "\r\n") + "\r\n"

	got, err := VideoCodecsFromSDP(sdp)
	if err != nil {
		t.Fatal(err)
	}
	want := []protocol.VideoCodec{
		protocol.VideoCodecHEVC,
		protocol.VideoCodecAV1,
		protocol.VideoCodecH264,
		protocol.VideoCodecVP9,
		protocol.VideoCodecVP8,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("VideoCodecsFromSDP = %v, want %v", got, want)
	}
}

func TestAddVideoTrackWithFmtpNegotiatesHEVC444AndFECTrack(t *testing.T) {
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

	if err := controller.AddVideoReceiver(protocol.VideoCodecHEVC); err != nil {
		t.Fatal(err)
	}
	if err := controller.AddVideoFECReceiver(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offer, err := controller.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(offer.SDP, "profile-id=4") || !strings.Contains(offer.SDP, "profile-id=1") {
		t.Fatalf("HEVC offer missing multi-profile fmtp lines:\n%s", offer.SDP)
	}
	if !strings.Contains(offer.SDP, "x-deskpeer-fec/90000") {
		t.Fatalf("offer missing PT 112 FEC track:\n%s", offer.SDP)
	}

	if err := agent.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agent.AddVideoTrackWithFmtp(protocol.VideoCodecHEVC, HEVC444Fmtp); err != nil {
		t.Fatal(err)
	}
	fecTrack, _, err := agent.AddVideoFECTrack()
	if err != nil {
		t.Fatal(err)
	}
	if fecTrack.Codec().MimeType != MimeTypeFEC {
		t.Fatalf("FEC track mime = %q, want %q", fecTrack.Codec().MimeType, MimeTypeFEC)
	}
	answer, err := agent.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer.SDP, "profile-id=4") {
		t.Fatalf("HEVC 4:4:4 answer missing profile-id=4:\n%s", answer.SDP)
	}
}

func TestShouldEnableVideoFECRequiresMutualCapability(t *testing.T) {
	if ShouldEnableVideoFEC(nil, &protocol.VideoCodecCapabilities{FEC: true}) {
		t.Fatal("expected false when local caps nil")
	}
	if ShouldEnableVideoFEC(&protocol.VideoCodecCapabilities{FEC: true}, &protocol.VideoCodecCapabilities{FEC: false}) {
		t.Fatal("expected false when remote FEC=false")
	}
	if !ShouldEnableVideoFEC(&protocol.VideoCodecCapabilities{FEC: true}, &protocol.VideoCodecCapabilities{FEC: true}) {
		t.Fatal("expected true when both peers advertise FEC=true")
	}
}

func TestWirePacerDropsPT112FECUnderTURNDebtAndLowCapWithoutDroppingPrimary(t *testing.T) {
	limiter := newVideoWireRateLimiter()
	defer limiter.Close()

	// 1) Low TURN cap <= 6 Mbps disables FEC immediately so primary video is never starved.
	limiter.SetRateBps(videoWirePacerFECCapDisableBps)
	if limiter.ShouldEmitFEC() {
		t.Fatal("expected ShouldEmitFEC() == false at 6 Mbps cap")
	}
	icLow, err := (videoWirePacerFactory{limiter: limiter}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	fecWrittenLow := 0
	fecWriterLow := icLow.BindLocalStream(&interceptor.StreamInfo{
		MimeType:    MimeTypeFEC,
		PayloadType: uint8(FECPayloadType),
	}, interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		fecWrittenLow++
		return len(payload), nil
	}))
	if _, err := fecWriterLow.Write(&rtp.Header{Version: 2, PayloadType: uint8(FECPayloadType), SequenceNumber: 1}, make([]byte, 200), nil); err != nil {
		t.Fatal(err)
	}
	if fecWrittenLow != 0 {
		t.Fatalf("expected PT 112 FEC packet to be dropped at <= 6 Mbps TURN cap, wrote %d", fecWrittenLow)
	}

	// 2) High TURN cap (> 6 Mbps) permits FEC normally, EXCEPT when pacing debt >= 150ms.
	limiter2 := newVideoWireRateLimiter()
	defer limiter2.Close()
	limiter2.SetRateBps(12_000_000)
	if !limiter2.ShouldEmitFEC() {
		t.Fatal("expected ShouldEmitFEC() == true at 12 Mbps cap")
	}

	ic, err := (videoWirePacerFactory{limiter: limiter2}).NewInterceptor("")
	if err != nil {
		t.Fatal(err)
	}
	var primaryWritten, fecWritten int
	primaryWriter := ic.BindLocalStream(&interceptor.StreamInfo{
		MimeType:    webrtc.MimeTypeH265,
		PayloadType: 104,
	}, interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		primaryWritten++
		return len(payload), nil
	}))
	fecWriter := ic.BindLocalStream(&interceptor.StreamInfo{
		MimeType:    MimeTypeFEC,
		PayloadType: uint8(FECPayloadType),
	}, interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		fecWritten++
		return len(payload), nil
	}))

	// Inject >= 150ms TURN debt directly into limiter2.
	limiter2.mu.Lock()
	limiter2.debtEnd = time.Now().Add(videoWirePacerMaxDebt + wirePacerBurstWindow(12_000_000) + 20*time.Millisecond)
	limiter2.mu.Unlock()

	if _, err := fecWriter.Write(&rtp.Header{Version: 2, PayloadType: uint8(FECPayloadType), SequenceNumber: 10}, make([]byte, 800), nil); err != nil {
		t.Fatalf("fecWriter.Write: %v", err)
	}
	if fecWritten != 0 {
		t.Fatalf("expected PT 112 FEC packet to drop under >=150ms TURN debt, wrote %d", fecWritten)
	}

	// Reset debt so primary packet writes cleanly even after debt spike (and verify primary never silently drops under high debt).
	limiter2.mu.Lock()
	limiter2.debtEnd = time.Now().Add(videoWirePacerMaxDebt + wirePacerBurstWindow(12_000_000) + 20*time.Millisecond)
	limiter2.mu.Unlock()
	if _, err := primaryWriter.Write(&rtp.Header{Version: 2, PayloadType: 104, SequenceNumber: 1}, make([]byte, 800), nil); err != nil {
		t.Fatalf("primaryWriter.Write: %v", err)
	}
	if primaryWritten != 1 {
		t.Fatalf("primaryWritten = %d, want 1 (primary video must never drop under TURN debt)", primaryWritten)
	}

	// Verify VideoFECSender skips emission cleanly when peer TURN wire rate <= 6 Mbps.
	p, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.SetVideoWireRateCap(videoWirePacerFECCapDisableBps)
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: MimeTypeFEC, ClockRate: 90000}, "fec", "deskpeer")
	if err != nil {
		t.Fatal(err)
	}
	sender := NewVideoFECSender(p, track)
	pool := videostream.NewPacketPool(16)
	pkt := pool.Acquire()
	pkt.PayloadLen = 64
	defer pkt.Release()
	if n, err := sender.EmitFrameParity(1, 1, []*videostream.PooledPacket{pkt}, 0.05, pool); err != nil || n != 0 {
		t.Fatalf("EmitFrameParity under <=6M TURN = (%d, %v), want (0, nil)", n, err)
	}
}

func TestEmitFrameParityPacedInvokesPaceAndReleasesPoolOnCancel(t *testing.T) {
	p, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	track, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: MimeTypeFEC, ClockRate: 90000}, "fec", "deskpeer")
	if err != nil {
		t.Fatal(err)
	}
	sender := NewVideoFECSender(p, track)
	pool := videostream.NewPacketPool(64)
	data := make([]*videostream.PooledPacket, 16)
	for i := range data {
		pkt := pool.Acquire()
		pkt.Header.SequenceNumber = uint16(100 + i)
		pkt.PayloadLen = 800
		data[i] = pkt
	}
	defer videostream.ReleaseAll(data)

	var pacedSizes []int
	paceErr := errors.New("pacer canceled")
	sent, err := sender.EmitFrameParityPaced(7, 100, data, 0.15, pool, func(wireBytes int) error {
		pacedSizes = append(pacedSizes, wireBytes)
		if len(pacedSizes) == 2 {
			return paceErr
		}
		return nil
	})
	if !errors.Is(err, paceErr) {
		t.Fatalf("EmitFrameParityPaced err = %v, want %v", err, paceErr)
	}
	if sent != 1 || len(pacedSizes) != 2 || pacedSizes[0] <= 800 {
		t.Fatalf("EmitFrameParityPaced sent=%d pacedSizes=%v", sent, pacedSizes)
	}
	// All acquired parity packets must have been returned to pool despite mid-burst error.
	if gotAvail := pool.Available(); gotAvail != 64-len(data) {
		t.Fatalf("pool leak after canceled EmitFrameParityPaced: avail=%d, want %d", gotAvail, 64-len(data))
	}
}
