package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

// Regression: the controller used to downgrade an explicit codec choice back to
// the codec that the current SDP happened to negotiate. Clicking HEVC/H.264/VP9/
// VP8 therefore sent AV1 to the host and the stream never changed. The agent's
// advertised codec list is the capability boundary; the current SDP is not.
func TestCodecSwitchUsesAgentSupportNotCurrentSDP(t *testing.T) {
	all := allDesktopUIVideoCodecs()
	cs := &controllerSession{
		preferredVideoCodec:   protocol.VideoCodecHEVC,
		activeVideoCodec:      protocol.VideoCodecAV1,
		videoCodecChoices:     all,
		videoCodecIndex:       uiVideoCodecIndex(protocol.VideoCodecHEVC),
		agentVideoCodecs:      []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecHEVC, protocol.VideoCodecH264, protocol.VideoCodecVP9, protocol.VideoCodecVP8},
		negotiatedVideoCodecs: []protocol.VideoCodec{protocol.VideoCodecAV1},
	}

	if got := cs.currentVideoCodecPreference(); got != protocol.VideoCodecHEVC {
		t.Fatalf("currentVideoCodecPreference() = %q, want hevc even though only AV1 is negotiated", got)
	}
	if reason := cs.codecUnavailableReason(protocol.VideoCodecHEVC, cs.negotiatedVideoCodecs, cs.agentVideoCodecs); reason != "" {
		t.Fatalf("HEVC should stay selectable because the agent advertises it; reason = %q", reason)
	}

	// A codec the agent does not advertise must still fall back to the
	// negotiated set instead of sending an unsupported preference.
	cs.preferredVideoCodec = protocol.VideoCodecVP9
	cs.videoCodecIndex = uiVideoCodecIndex(protocol.VideoCodecVP9)
	cs.agentVideoCodecs = []protocol.VideoCodec{protocol.VideoCodecAV1, protocol.VideoCodecH264}
	if got := cs.currentVideoCodecPreference(); got == protocol.VideoCodecVP9 {
		t.Fatalf("currentVideoCodecPreference() = %q, want fallback when the agent does not support VP9", got)
	}
}
