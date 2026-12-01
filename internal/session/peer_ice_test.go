package session

import (
	"reflect"
	"testing"
)

func TestFilterICEURLs(t *testing.T) {
	urls := []string{
		"stun:stun.syngnat.top:3478",
		"turn:turn.syngnat.top:3478?transport=udp",
		"turns:turn.syngnat.top:5349?transport=tcp",
	}
	if got := filterICEURLs(urls, Options{P2POnly: true}); !reflect.DeepEqual(got, urls[:1]) {
		t.Fatalf("p2p URLs = %v", got)
	}
	if got := filterICEURLs(urls, Options{ForceRelay: true}); !reflect.DeepEqual(got, urls[1:]) {
		t.Fatalf("relay URLs = %v", got)
	}
	if got := filterICEURLs(urls, Options{}); !reflect.DeepEqual(got, urls) {
		t.Fatalf("auto URLs = %v", got)
	}
	if got := filterICEURLs(urls[1:], Options{P2POnly: true}); !reflect.DeepEqual(got, []string{"stun:stun.syngnat.top:3478"}) {
		t.Fatalf("derived STUN URLs = %v", got)
	}
}

func TestCandidateAllowedFollowsTransportMode(t *testing.T) {
	host := "candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host"
	srflx := "candidate:2 1 udp 1686052607 203.0.113.10 50001 typ srflx"
	relay := "candidate:3 1 udp 41885439 198.51.100.10 50002 typ relay"
	if candidateAllowed(relay, true, false) {
		t.Fatal("P2P-only accepted a relay candidate")
	}
	if !candidateAllowed(host, true, false) || !candidateAllowed(srflx, true, false) {
		t.Fatal("P2P-only rejected a direct candidate")
	}
	if !candidateAllowed(relay, false, true) {
		t.Fatal("relay-only rejected a relay candidate")
	}
	if candidateAllowed(host, false, true) || candidateAllowed(srflx, false, true) {
		t.Fatal("relay-only accepted a direct candidate")
	}
	if !candidateAllowed(host, false, false) || !candidateAllowed(relay, false, false) {
		t.Fatal("auto mode rejected a candidate")
	}
}
