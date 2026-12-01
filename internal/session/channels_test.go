package session

import (
	"testing"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestOpenChannelsUsesBoundedReliabilityForMedia(t *testing.T) {
	peer, err := New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	channels, err := peer.OpenChannels()
	if err != nil {
		t.Fatal(err)
	}

	for name, channel := range map[string]*webrtc.DataChannel{
		"pointer":      channels.Pointer,
		"audio-system": channels.AudioSystem,
		"audio-mic":    channels.AudioMic,
	} {
		if channel == nil {
			t.Fatalf("%s channel is nil", name)
		}
		retransmits := channel.MaxRetransmits()
		if retransmits == nil || *retransmits != 0 {
			t.Fatalf("%s should skip retransmits", name)
		}
	}

	for name, channel := range map[string]*webrtc.DataChannel{
		"control":   channels.Control,
		"input":     channels.Input,
		"clipboard": channels.Clipboard,
		"files":     channels.Files,
	} {
		if channel == nil {
			t.Fatalf("%s channel is nil", name)
		}
		if channel.MaxRetransmits() != nil || channel.MaxPacketLifeTime() != nil {
			t.Fatalf("%s should stay reliable", name)
		}
	}
}

func TestVideoCodecsFromSDPDeduplicatesAndSkipsRejected(t *testing.T) {
	sdpText := "v=0\r\n" +
		"o=- 0 0 IN IP4 127.0.0.1\r\n" +
		"s=-\r\n" +
		"t=0 0\r\n" +
		"m=video 0 UDP/TLS/RTP/SAVPF 45\r\n" +
		"a=rtpmap:45 AV1/90000\r\n" +
		"m=video 9 UDP/TLS/RTP/SAVPF 98\r\n" +
		"a=rtpmap:98 VP9/90000\r\n" +
		"m=video 9 UDP/TLS/RTP/SAVPF 98\r\n" +
		"a=rtpmap:98 VP9/90000\r\n" +
		"m=video 9 UDP/TLS/RTP/SAVPF 96\r\n" +
		"a=rtpmap:96 VP8/90000\r\n"
	got, err := VideoCodecsFromSDP(sdpText)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != protocol.VideoCodecVP9 || got[1] != protocol.VideoCodecVP8 {
		t.Fatalf("VideoCodecsFromSDP = %#v, want [vp9 vp8]", got)
	}
}
