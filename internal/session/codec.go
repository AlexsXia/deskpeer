package session

import (
	"fmt"
	"strings"

	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
)

const PlayoutDelayExtensionURI = "http://www.webrtc.org/experiments/rtp-hdrext/playout-delay"

const (
	MimeTypeFEC      = "video/x-deskpeer-fec"
	FECPayloadType   = webrtc.PayloadType(112)
	HEVCMainFmtp     = "profile-id=1"
	HEVC444Fmtp      = "profile-id=4"
	H264HighFmtp     = "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=640033"
	H264BaselineFmtp = "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f"
)

var videoRTCPFeedback = []webrtc.RTCPFeedback{
	{Type: "goog-remb"},
	{Type: "transport-cc"},
	{Type: "ccm", Parameter: "fir"},
	{Type: "nack"},
	{Type: "nack", Parameter: "pli"},
}

func newVideoMediaEngine() (*webrtc.MediaEngine, error) {
	engine := &webrtc.MediaEngine{}
	codecs := []webrtc.RTPCodecParameters{
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        96,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=96"},
			PayloadType:        97,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP9, ClockRate: 90000, SDPFmtpLine: "profile-id=0", RTCPFeedback: videoRTCPFeedback},
			PayloadType:        98,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=98"},
			PayloadType:        99,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeAV1, ClockRate: 90000, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        45,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=45"},
			PayloadType:        46,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH265, ClockRate: 90000, SDPFmtpLine: HEVCMainFmtp, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        104,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=104"},
			PayloadType:        105,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH265, ClockRate: 90000, SDPFmtpLine: HEVC444Fmtp, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        106,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=106"},
			PayloadType:        107,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000, SDPFmtpLine: H264HighFmtp, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        108,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=108"},
			PayloadType:        109,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000, SDPFmtpLine: H264BaselineFmtp, RTCPFeedback: videoRTCPFeedback},
			PayloadType:        110,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeRTX, ClockRate: 90000, SDPFmtpLine: "apt=110"},
			PayloadType:        111,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: MimeTypeFEC, ClockRate: 90000},
			PayloadType:        FECPayloadType,
		},
	}
	for _, codec := range codecs {
		if err := engine.RegisterCodec(codec, webrtc.RTPCodecTypeVideo); err != nil {
			return nil, fmt.Errorf("register %s: %w", codec.MimeType, err)
		}
	}
	if err := engine.RegisterHeaderExtension(
		webrtc.RTPHeaderExtensionCapability{URI: PlayoutDelayExtensionURI},
		webrtc.RTPCodecTypeVideo,
	); err != nil {
		return nil, fmt.Errorf("register playout-delay header extension: %w", err)
	}
	return engine, nil
}

// PlayoutDelayExtensionID returns the negotiated 1-byte RFC 5285 header
// extension ID for playout-delay on sender, or 0 if not negotiated.
func PlayoutDelayExtensionID(sender *webrtc.RTPSender) uint8 {
	if sender == nil {
		return 0
	}
	for _, ext := range sender.GetParameters().HeaderExtensions {
		if ext.URI == PlayoutDelayExtensionURI && ext.ID > 0 && ext.ID <= 14 {
			return uint8(ext.ID)
		}
	}
	return 0
}

func VideoCodecMime(codec protocol.VideoCodec) string {
	switch protocol.NormalizeVideoCodec(codec) {
	case protocol.VideoCodecHEVC:
		return webrtc.MimeTypeH265
	case protocol.VideoCodecH264:
		return webrtc.MimeTypeH264
	case protocol.VideoCodecVP9:
		return webrtc.MimeTypeVP9
	case protocol.VideoCodecVP8:
		return webrtc.MimeTypeVP8
	case protocol.VideoCodecAV1:
		return webrtc.MimeTypeAV1
	default:
		return ""
	}
}

// HEVCFmtpForChroma returns profile-id=4 only when 4:4:4 chroma is explicitly
// requested, preserving profile-id=1 (Main 4:2:0) as the baseline HEVC track.
func HEVCFmtpForChroma(chroma444 bool) string {
	if chroma444 {
		return HEVC444Fmtp
	}
	return HEVCMainFmtp
}

func VideoCodecFmtp(codec protocol.VideoCodec) string {
	switch protocol.NormalizeVideoCodec(codec) {
	case protocol.VideoCodecVP9:
		return "profile-id=0"
	case protocol.VideoCodecHEVC:
		return HEVCMainFmtp
	case protocol.VideoCodecH264:
		return H264BaselineFmtp
	default:
		return ""
	}
}

func rtpCodecWithRTX(mime string, pt webrtc.PayloadType, rtxPT webrtc.PayloadType, fmtp string) []webrtc.RTPCodecParameters {
	return []webrtc.RTPCodecParameters{
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     mime,
				ClockRate:    90000,
				SDPFmtpLine:  fmtp,
				RTCPFeedback: videoRTCPFeedback,
			},
			PayloadType: pt,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:    webrtc.MimeTypeRTX,
				ClockRate:   90000,
				SDPFmtpLine: fmt.Sprintf("apt=%d", pt),
			},
			PayloadType: rtxPT,
		},
	}
}

func VideoCodecParameters(codec protocol.VideoCodec) ([]webrtc.RTPCodecParameters, error) {
	codec = protocol.NormalizeVideoCodec(codec)
	switch codec {
	case protocol.VideoCodecVP9:
		return rtpCodecWithRTX(webrtc.MimeTypeVP9, 98, 99, "profile-id=0"), nil
	case protocol.VideoCodecVP8:
		return rtpCodecWithRTX(webrtc.MimeTypeVP8, 96, 97, ""), nil
	case protocol.VideoCodecAV1:
		return rtpCodecWithRTX(webrtc.MimeTypeAV1, 45, 46, ""), nil
	case protocol.VideoCodecHEVC:
		out := make([]webrtc.RTPCodecParameters, 0, 4)
		out = append(out, rtpCodecWithRTX(webrtc.MimeTypeH265, 104, 105, HEVCMainFmtp)...)
		out = append(out, rtpCodecWithRTX(webrtc.MimeTypeH265, 106, 107, HEVC444Fmtp)...)
		return out, nil
	case protocol.VideoCodecH264:
		out := make([]webrtc.RTPCodecParameters, 0, 4)
		out = append(out, rtpCodecWithRTX(webrtc.MimeTypeH264, 108, 109, H264HighFmtp)...)
		out = append(out, rtpCodecWithRTX(webrtc.MimeTypeH264, 110, 111, H264BaselineFmtp)...)
		return out, nil
	default:
		return nil, fmt.Errorf("video codec %q is not an RTP codec", codec)
	}
}

// VideoCodecParametersWithFmtp returns the codec parameters (including RTX)
// for a specific FMTP profile when non-empty, or all registered profiles for
// codec when fmtp is empty.
func VideoCodecParametersWithFmtp(codec protocol.VideoCodec, fmtp string) ([]webrtc.RTPCodecParameters, error) {
	params, err := VideoCodecParameters(codec)
	if err != nil {
		return nil, err
	}
	wantFmtp := strings.TrimSpace(fmtp)
	if wantFmtp == "" {
		return params, nil
	}
	matchedPTs := make(map[string]bool)
	out := make([]webrtc.RTPCodecParameters, 0, 2)
	for _, p := range params {
		if strings.EqualFold(p.MimeType, webrtc.MimeTypeRTX) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.SDPFmtpLine), wantFmtp) {
			matchedPTs[fmt.Sprintf("apt=%d", p.PayloadType)] = true
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("unsupported fmtp %q for video codec %q", fmtp, codec)
	}
	for _, p := range params {
		if strings.EqualFold(p.MimeType, webrtc.MimeTypeRTX) && matchedPTs[strings.TrimSpace(p.SDPFmtpLine)] {
			out = append(out, p)
		}
	}
	return out, nil
}

// VideoReceiverCodecParameters returns the primary video codec parameters
// without RFC 4588 RTX for Pion receive-only transceivers.
//
// Pion's RTPReceiver unwraps RTX packets on a separate repairStreamChannel that
// bypasses the primary stream's nack.GeneratorInterceptor receiveLog and RTCP
// ReceiverReport loss counter; negotiating RTX on a Pion receiver causes every
// lost packet to remain permanently missing in receiveLog and be re-NACKed
// repeatedly until it falls out of the 4096-packet window (7x-10x UDP storm).
// Without RTX in the Go controller's offer, the agent's NACK responder resends
// directly on the primary SSRC so receiveLog marks recovered packets immediately,
// while newVideoMediaEngine still keeps RTX registered for Android/iOS (libwebrtc)
// offers.
func VideoReceiverCodecParameters(codec protocol.VideoCodec) ([]webrtc.RTPCodecParameters, error) {
	params, err := VideoCodecParameters(codec)
	if err != nil {
		return nil, err
	}
	out := make([]webrtc.RTPCodecParameters, 0, len(params))
	for _, p := range params {
		if strings.EqualFold(p.MimeType, webrtc.MimeTypeRTX) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func VideoCodecFromMime(mime string) protocol.VideoCodec {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case strings.ToLower(webrtc.MimeTypeH265), "video/hevc":
		return protocol.VideoCodecHEVC
	case strings.ToLower(webrtc.MimeTypeH264), "video/avc":
		return protocol.VideoCodecH264
	case strings.ToLower(webrtc.MimeTypeVP9):
		return protocol.VideoCodecVP9
	case strings.ToLower(webrtc.MimeTypeVP8):
		return protocol.VideoCodecVP8
	case strings.ToLower(webrtc.MimeTypeAV1), "video/av1x":
		return protocol.VideoCodecAV1
	default:
		return protocol.VideoCodecAuto
	}
}

func VideoCodecsFromSDP(raw string) ([]protocol.VideoCodec, error) {
	parsed := &sdp.SessionDescription{}
	if err := parsed.Unmarshal([]byte(raw)); err != nil {
		return nil, fmt.Errorf("parse SDP: %w", err)
	}
	var codecs []protocol.VideoCodec
	seen := make(map[protocol.VideoCodec]bool)
	for _, media := range parsed.MediaDescriptions {
		if !strings.EqualFold(media.MediaName.Media, "video") || media.MediaName.Port.Value == 0 {
			continue
		}
		for _, attribute := range media.Attributes {
			if attribute.Key != "rtpmap" {
				continue
			}
			value := strings.TrimSpace(attribute.Value)
			_, encoding, ok := strings.Cut(value, " ")
			if !ok {
				continue
			}
			name, _, _ := strings.Cut(encoding, "/")
			if strings.EqualFold("video/"+name, MimeTypeFEC) {
				continue
			}
			codec := VideoCodecFromMime("video/" + name)
			if codec == protocol.VideoCodecAuto {
				continue
			}
			if !seen[codec] {
				seen[codec] = true
				codecs = append(codecs, codec)
			}
		}
	}
	return codecs, nil
}
