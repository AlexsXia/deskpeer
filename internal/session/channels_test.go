package session

import (
	"testing"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/client"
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
