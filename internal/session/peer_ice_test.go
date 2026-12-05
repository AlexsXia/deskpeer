package session

import (
	"net"
	"reflect"
	"testing"

	"syngnat.top/deskpeer/internal/client"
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
	ipTurnURLs := []string{
		"turn:23.132.252.108:3478?transport=udp",
		"turns:turn.syngnat.top:5349?transport=tcp",
	}
	if got := filterICEURLs(ipTurnURLs, Options{P2POnly: true}); !reflect.DeepEqual(got, []string{"stun:23.132.252.108:3478"}) {
		t.Fatalf("derived IP STUN URLs = %v", got)
	}
	portlessTurn := []string{"turn:turn.example.com?transport=udp"}
	if got := filterICEURLs(portlessTurn, Options{P2POnly: true}); !reflect.DeepEqual(got, []string{"stun:stun.example.com:3478"}) {
		t.Fatalf("portless TURN URLs = %v", got)
	}
	doubleStun := []string{"turn:stun.example.com:3478?transport=udp"}
	if got := filterICEURLs(doubleStun, Options{P2POnly: true}); !reflect.DeepEqual(got, []string{"stun:stun.example.com:3478"}) {
		t.Fatalf("double-stun TURN URLs = %v", got)
	}
	stunsOnly := []string{" stuns:stun.example.com:5349 "}
	if got := filterICEURLs(stunsOnly, Options{P2POnly: true}); !reflect.DeepEqual(got, []string{" stuns:stun.example.com:5349 ", "stun:stun.example.com:3478"}) {
		t.Fatalf("stuns-only URLs = %v", got)
	}
}

func TestAllowICEIPRejectsFakeIPAndLinkLocalRanges(t *testing.T) {
	for _, raw := range []string{
		"198.18.0.1", "198.19.255.254", "169.254.1.2", "fe80::1", "0.0.0.0", "224.0.0.1",
		"fc00::1", "fd12:3456:789a::1", "fdfe:dcba:9876::1", "2001:0::1", "2002:c000:0201::1", "ff02::fb", "::",
		"2001:2::1", "2001:10::1", "2001:1f:ffff::1", "2001:20::1", "2001:2f:ffff::1",
		"2001:db8::1", "3fff::1", "3fff:fff::1",
	} {
		if allowICEIP(net.ParseIP(raw)) {
			t.Fatalf("allowICEIP(%s) = true, want false", raw)
		}
	}
	for _, raw := range []string{
		"192.168.1.142", "14.216.58.66", "198.20.0.1", "10.0.0.5", "127.0.0.1",
		"240e:3b0:1234::1", "2409:8a00:1::5", "240e:3b0::1", "2001:2:1::1", "2001:30::1", "3fff:1000::1", "::1",
	} {
		if !allowICEIP(net.ParseIP(raw)) {
			t.Fatalf("allowICEIP(%s) = false, want true", raw)
		}
	}
}

func TestAllowICEInterfaceFiltersVirtualAndTunnelAdapters(t *testing.T) {
	rejected := []string{
		"docker0", "veth123abc", "br-0a1b2c", "virbr0", "utun3", "tun0", "tap0",
		"tailscale0", "wg0", "vmnet8", "vboxnet0", "Meta", "Clash", "mihomo",
		"vEthernet (WSL)", "awdl0", "llw0", "bridge0",
		"VMware Network Adapter VMnet8", "VirtualBox Host-Only Ethernet Adapter",
		"ZeroTier One [8056c2e21c000001]", "Radmin VPN", "WireGuard Tunnel",
		"OpenVPN Data Channel Offload", "Tailscale Tunnel",
	}
	for _, name := range rejected {
		if allowICEInterface(name) {
			t.Fatalf("allowICEInterface(%q) = true, want false", name)
		}
	}
	allowed := []string{"en0", "en1", "eth0", "wlan0", "Ethernet", "WLAN", "Wi-Fi", "lo0", ""}
	for _, name := range allowed {
		if !allowICEInterface(name) {
			t.Fatalf("allowICEInterface(%q) = false, want true", name)
		}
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
	if !candidateAllowed("", false, true) || !candidateAllowed("", true, false) {
		t.Fatal("end-of-candidates (empty candidate) should be allowed in all transport modes")
	}
}

func TestCandidateAllowedRejectsLoopbackUnspecifiedAndFakeIP(t *testing.T) {
	bad := []string{
		"candidate:1 1 udp 2122260223 127.0.0.1 60095 typ host",
		"candidate:2 1 tcp 2122260223 ::1 35914 typ host tcptype active",
		"candidate:3 1 udp 2122260223 0.0.0.0 60096 typ host",
		"candidate:4 1 udp 2122260223 :: 60097 typ host",
		"candidate:5 1 udp 2122260223 198.18.0.1 60098 typ host",
		"candidate:6 1 udp 41885439 198.19.255.254 50002 typ relay",
		"candidate:7 1 udp 2122260223 fe80::1%en0 50003 typ host",
		"candidate:8 1 udp 2122260223 fd00::1%utun0 50004 typ host",
		"candidate:9 1 udp 2122260223 ::1%lo0 50005 typ host",
		"candidate:10 1 udp 2122260223 ::ffff:192.168.1.10 50006 typ host",
		"candidate:11 1 udp 2122260223 ::ffff:c0a8:010a 50007 typ host",
		"candidate:12 1 udp 2122260223 2001:db8::1 50008 typ host",
		"candidate:13 1 udp 2122260223 2001:2::1 50009 typ host",
		"candidate:14 1 udp 2122260223 2001:10::1 50010 typ host",
		"candidate:15 1 udp 2122260223 2001:20::1 50011 typ host",
		"candidate:16 1 udp 2122260223 3fff::1 50012 typ host",
	}
	for _, raw := range bad {
		if candidateAllowed(raw, true, false) || candidateAllowed(raw, false, true) || candidateAllowed(raw, false, false) {
			t.Fatalf("candidateAllowed unexpectedly accepted invalid candidate %q", raw)
		}
	}

	zonedGlobal := "candidate:17 1 udp 2122194687 240e:3b0::1%en0 50013 typ host"
	if !candidateAllowed(zonedGlobal, true, false) {
		t.Fatalf("candidateAllowed rejected valid zoned global IPv6 %q", zonedGlobal)
	}
	typ, proto, ip, port, ok := parseCandidateEndpoint(zonedGlobal)
	if !ok || typ != "host" || proto != "udp" || port != 50013 || !isGlobalUnicastIPv6(ip) {
		t.Fatalf("parseCandidateEndpoint(%q) = (%q, %q, %v, %d, %v)", zonedGlobal, typ, proto, ip, port, ok)
	}
	if _, _, _, _, ok := parseCandidateEndpoint("candidate:10 1 udp 2122260223 ::ffff:192.168.1.10 50006 typ host"); ok {
		t.Fatal("parseCandidateEndpoint unexpectedly accepted IPv4-mapped IPv6")
	}
}

func TestBuildICEServersSeparatesStunAndTurnCredentials(t *testing.T) {
	creds := client.ICECredentials{
		URLs: []string{
			"stun:stun.syngnat.top:3478",
			"turn:turn.syngnat.top:3478?transport=udp",
			"turns:turn.syngnat.top:5349?transport=tcp",
		},
		Username:   "user-1",
		Credential: "secret-1",
	}

	autoServers := buildICEServers(creds, Options{})
	if len(autoServers) != 2 {
		t.Fatalf("auto servers len = %d, want 2", len(autoServers))
	}
	if autoServers[0].Username != "" || autoServers[0].Credential != nil {
		t.Fatalf("STUN server unexpectedly carries credentials: %#v", autoServers[0])
	}
	if !reflect.DeepEqual(autoServers[0].URLs, []string{"stun:stun.syngnat.top:3478"}) {
		t.Fatalf("STUN server URLs = %v", autoServers[0].URLs)
	}
	if autoServers[1].Username != "user-1" || autoServers[1].Credential != "secret-1" {
		t.Fatalf("TURN server missing credentials: %#v", autoServers[1])
	}

	p2pServers := buildICEServers(creds, Options{P2POnly: true})
	if len(p2pServers) != 1 || p2pServers[0].Username != "" || p2pServers[0].Credential != nil {
		t.Fatalf("P2P servers unexpected: %#v", p2pServers)
	}
}

func TestSummarizeICECandidate(t *testing.T) {
	typ, proto, addr := SummarizeICECandidate("candidate:1 1 udp 1686052607 14.216.58.66 12452 typ srflx raddr 192.168.1.142 rport 50000")
	if typ != "srflx" || proto != "udp" || addr != "14.216.58.66:12452" {
		t.Fatalf("SummarizeICECandidate = (%q, %q, %q)", typ, proto, addr)
	}
	typ2, proto2, addr2 := SummarizeICECandidate("malformed")
	if typ2 != "unknown" || proto2 != "unknown" || addr2 != "unknown" {
		t.Fatalf("SummarizeICECandidate(malformed) = (%q, %q, %q)", typ2, proto2, addr2)
	}
}

func TestForceRelayAllowsDirectRemoteCandidatesForSingleLegTURN(t *testing.T) {
	srflx := "candidate:1 1 udp 1686052607 14.216.58.66 12452 typ srflx raddr 192.168.1.142 rport 50000"
	host := "candidate:2 1 udp 2122194687 240e:3b0:1234::1 50020 typ host"
	relay := "candidate:3 1 udp 41885439 43.139.148.5 49500 typ relay"
	fakeIP := "candidate:4 1 udp 2122260223 198.18.0.5 50000 typ host"
	ula := "candidate:5 1 udp 2122260223 fd00::1 50002 typ host"

	// ForceRelay controller uses local ICETransportPolicyRelay, so it must
	// accept remote srflx/host/relay candidates to form single-leg TURN pairs
	// (local relay <-> remote srflx) while still blocking disallowed IPs.
	for _, cand := range []string{srflx, host, relay} {
		if !IsAllowedRemoteICECandidate(cand, false, true) {
			t.Fatalf("forceRelay rejected valid remote candidate for single-leg TURN: %s", cand)
		}
	}
	for _, cand := range []string{fakeIP, ula} {
		if IsAllowedRemoteICECandidate(cand, false, true) {
			t.Fatalf("forceRelay accepted disallowed remote IP: %s", cand)
		}
	}
	// P2P-only still blocks relay candidates.
	if IsAllowedRemoteICECandidate(relay, true, false) {
		t.Fatal("p2pOnly accepted relay candidate")
	}
}

func TestBuildICEServersSupportsPerNodeCredentials(t *testing.T) {
	creds := client.ICECredentials{
		URLs: []string{
			"stun:203.0.113.50:3478",
			"turn:203.0.113.50:3478?transport=udp",
			"turn:43.139.148.5:3478?transport=udp",
		},
		Username:   "official-u",
		Credential: "official-c",
		TurnNodes: []client.TURNNode{
			{
				Host:       "203.0.113.50",
				Label:      "Custom HK",
				URLs:       []string{"turn:203.0.113.50:3478?transport=udp"},
				Username:   "custom-u",
				Credential: "custom-c",
				Custom:     true,
			},
			{
				Host:       "43.139.148.5",
				Label:      "Official GZ",
				URLs:       []string{"turn:43.139.148.5:3478?transport=udp"},
				Username:   "official-u",
				Credential: "official-c",
			},
		},
	}

	got := buildICEServers(creds, Options{})
	if len(got) != 3 {
		t.Fatalf("buildICEServers count = %d, want 3 (1 stun + 2 distinct turn): %+v", len(got), got)
	}
	if len(got[0].URLs) != 1 || got[0].URLs[0] != "stun:203.0.113.50:3478" {
		t.Fatalf("servers[0] = %+v", got[0])
	}
	if got[1].Username != "custom-u" || got[1].Credential != "custom-c" || got[1].URLs[0] != "turn:203.0.113.50:3478?transport=udp" {
		t.Fatalf("servers[1] = %+v", got[1])
	}
	if got[2].Username != "official-u" || got[2].Credential != "official-c" || got[2].URLs[0] != "turn:43.139.148.5:3478?transport=udp" {
		t.Fatalf("servers[2] = %+v", got[2])
	}

	// Selecting a single custom node narrows both URLs and top-level/per-node credentials.
	selected, host := client.SelectTURNCredentials(creds, "203.0.113.50", nil)
	if host != "203.0.113.50" || selected.Username != "custom-u" || selected.Credential != "custom-c" {
		t.Fatalf("SelectTURNCredentials = (%q, %+v)", host, selected)
	}
	relayOnly := buildICEServers(selected, Options{ForceRelay: true})
	if len(relayOnly) != 1 || relayOnly[0].Username != "custom-u" || relayOnly[0].URLs[0] != "turn:203.0.113.50:3478?transport=udp" {
		t.Fatalf("ForceRelay servers = %+v", relayOnly)
	}
}
