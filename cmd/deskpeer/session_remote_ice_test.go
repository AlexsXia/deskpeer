package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestHandleRemoteICECandidateCountsOnlyAllowedCandidates(t *testing.T) {
	cs := &controllerSession{
		id:      "sess-ice-count",
		p2pOnly: true,
	}

	// Disallowed candidates must not increment counters or enter pendingRemoteICE.
	for _, cand := range []string{
		"candidate:1 1 udp 2122260223 198.18.0.5 50000 typ host",
		"candidate:2 1 udp 2122260223 fe80::1%en0 50001 typ host",
		"candidate:3 1 udp 2122260223 fd00::1 50002 typ host",
		"candidate:4 1 udp 2122260223 2001:db8::1 50003 typ host",
		"candidate:5 1 udp 2122260223 ::ffff:192.168.1.10 50004 typ host",
		"candidate:6 1 udp 41885439 23.132.252.108 50005 typ relay",
	} {
		cs.handleRemoteICECandidate(protocol.ICEPayload{Candidate: cand, SDPMid: "0"})
	}
	if cs.remoteHostCands != 0 || cs.remoteSrflxCands != 0 || cs.remoteIPv6Cands != 0 || len(cs.pendingRemoteICE) != 0 {
		t.Fatalf("disallowed candidates incremented counters: host=%d srflx=%d ipv6=%d pending=%d",
			cs.remoteHostCands, cs.remoteSrflxCands, cs.remoteIPv6Cands, len(cs.pendingRemoteICE))
	}

	// Allowed candidates increment matching counters and queue properly.
	cs.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:10 1 udp 2122260223 192.168.1.10 50010 typ host",
		SDPMid:    "0",
	})
	cs.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:11 1 udp 1686052607 14.216.58.66 50011 typ srflx",
		SDPMid:    "0",
	})
	cs.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:12 1 udp 2122194687 240e:3b0:1234::1 50012 typ host",
		SDPMid:    "0",
	})
	if cs.remoteHostCands != 2 || cs.remoteSrflxCands != 1 || cs.remoteIPv6Cands != 1 || len(cs.pendingRemoteICE) != 3 {
		t.Fatalf("unexpected counts for allowed candidates: host=%d srflx=%d ipv6=%d pending=%d",
			cs.remoteHostCands, cs.remoteSrflxCands, cs.remoteIPv6Cands, len(cs.pendingRemoteICE))
	}

	// In forceRelay mode (controller uses local ICETransportPolicyRelay), valid
	// remote direct (host/srflx) and relay candidates are both accepted so ICE
	// can establish a single-leg TURN path (local relay <-> remote srflx) while
	// still blocking disallowed IPs (Fake-IP, link-local, ULA).
	relayCS := &controllerSession{
		id:         "sess-relay-count",
		forceRelay: true,
	}
	relayCS.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:19 1 udp 2122260223 198.18.0.5 50019 typ host",
		SDPMid:    "0",
	})
	relayCS.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:20 1 udp 2122194687 240e:3b0:1234::1 50020 typ host",
		SDPMid:    "0",
	})
	relayCS.handleRemoteICECandidate(protocol.ICEPayload{
		Candidate: "candidate:21 1 udp 41885439 23.132.252.108 50021 typ relay",
		SDPMid:    "0",
	})
	if relayCS.remoteHostCands != 1 || relayCS.remoteIPv6Cands != 1 || len(relayCS.pendingRemoteICE) != 2 {
		t.Fatalf("relay mode unexpected counts: host=%d ipv6=%d pending=%d",
			relayCS.remoteHostCands, relayCS.remoteIPv6Cands, len(relayCS.pendingRemoteICE))
	}
}
