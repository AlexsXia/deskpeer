package session

import (
	"fmt"
	"strings"

	"github.com/pion/sdp/v3"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
)

const PlayoutDelayExtensionURI = "http://www.webrtc.org/experiments/rtp-hdrext/playout-delay"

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
	switch codec {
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

func VideoCodecFmtp(codec protocol.VideoCodec) string {
	if codec == protocol.VideoCodecVP9 {
		return "profile-id=0"
	}
	return ""
}

func VideoCodecParameters(codec protocol.VideoCodec) ([]webrtc.RTPCodecParameters, error) {
	codec = protocol.NormalizeVideoCodec(codec)
	var payloadType webrtc.PayloadType
	var rtxPayloadType webrtc.PayloadType
	switch codec {
	case protocol.VideoCodecVP9:
		payloadType, rtxPayloadType = 98, 99
	case protocol.VideoCodecVP8:
		payloadType, rtxPayloadType = 96, 97
	case protocol.VideoCodecAV1:
		payloadType, rtxPayloadType = 45, 46
	default:
		return nil, fmt.Errorf("video codec %q is not an RTP codec", codec)
	}
	return []webrtc.RTPCodecParameters{
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:     VideoCodecMime(codec),
				ClockRate:    90000,
				SDPFmtpLine:  VideoCodecFmtp(codec),
				RTCPFeedback: videoRTCPFeedback,
			},
			PayloadType: payloadType,
		},
		{
			RTPCodecCapability: webrtc.RTPCodecCapability{
				MimeType:    webrtc.MimeTypeRTX,
				ClockRate:   90000,
				SDPFmtpLine: fmt.Sprintf("apt=%d", payloadType),
			},
			PayloadType: rtxPayloadType,
		},
	}, nil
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
	return params[:1], nil
}

func VideoCodecFromMime(mime string) protocol.VideoCodec {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case strings.ToLower(webrtc.MimeTypeVP9):
		return protocol.VideoCodecVP9
	case strings.ToLower(webrtc.MimeTypeVP8):
		return protocol.VideoCodecVP8
	case strings.ToLower(webrtc.MimeTypeAV1):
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
			codec := VideoCodecFromMime("video/" + name)
			if codec == protocol.VideoCodecAuto {
				continue
			}
			if !seen[codec] {
				seen[codec] = true
				codecs = append(codecs, codec)
			}
			break
		}
	}
	return codecs, nil
}
