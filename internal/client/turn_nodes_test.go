package client

import (
	"context"
	"encoding/binary"
	"net"
	"reflect"
	"testing"
	"time"
)

func TestExtractTURNNodesFromLegacyURLsAndStructuredMetadata(t *testing.T) {
	legacy := ICECredentials{
		URLs: []string{
			"stun:43.139.148.5:3478",
			"turn:43.139.148.5:3478?transport=udp",
			"turn:43.139.148.5:3478?transport=tcp",
			"turn:129.204.155.85:3478?transport=udp",
			"turn:129.204.155.85:3478?transport=tcp",
		},
	}
	got := ExtractTURNNodes(legacy)
	if len(got) != 2 {
		t.Fatalf("legacy nodes = %d, want 2: %+v", len(got), got)
	}
	if got[0].Host != "43.139.148.5" || len(got[0].URLs) != 2 || got[0].DisplayName() != "43.139.148.5" {
		t.Fatalf("node[0] = %+v", got[0])
	}
	if got[1].Host != "129.204.155.85" || len(got[1].URLs) != 2 {
		t.Fatalf("node[1] = %+v", got[1])
	}

	structured := ICECredentials{
		URLs: legacy.URLs,
		TurnNodes: []TURNNode{
			{Host: "43.139.148.5", Label: "广州 1", URLs: []string{"turn:43.139.148.5:3478?transport=udp"}},
			{Host: "129.204.155.85", Label: "广州 MH", URLs: []string{"turn:129.204.155.85:3478?transport=udp"}},
		},
	}
	gotStruct := ExtractTURNNodes(structured)
	if len(gotStruct) != 2 || gotStruct[0].DisplayName() != "广州 1" || gotStruct[1].DisplayName() != "广州 MH" {
		t.Fatalf("structured nodes = %+v", gotStruct)
	}
}

func TestSelectTURNCredentialsAutoAndManualAndFallback(t *testing.T) {
	creds := ICECredentials{
		URLs: []string{
			"stun:43.139.148.5:3478",
			"stun:129.204.155.85:3478",
			"turn:43.139.148.5:3478?transport=udp",
			"turn:43.139.148.5:3478?transport=tcp",
			"turn:129.204.155.85:3478?transport=udp",
			"turn:129.204.155.85:3478?transport=tcp",
		},
		TurnNodes: []TURNNode{
			{Host: "43.139.148.5", Label: "广州 1", URLs: []string{"turn:43.139.148.5:3478?transport=udp", "turn:43.139.148.5:3478?transport=tcp"}},
			{Host: "129.204.155.85", Label: "广州 MH", URLs: []string{"turn:129.204.155.85:3478?transport=udp", "turn:129.204.155.85:3478?transport=tcp"}},
		},
	}
	probes := []TURNProbeResult{
		{Host: "43.139.148.5", Reachable: true, RTT: 35 * time.Millisecond, Transport: "udp"},
		{Host: "129.204.155.85", Reachable: true, RTT: 9 * time.Millisecond, Transport: "udp"},
	}

	// Auto mode picks lowest-RTT reachable node (129.204.155.85).
	autoCreds, chosen := SelectTURNCredentials(creds, "", probes)
	if chosen != "129.204.155.85" {
		t.Fatalf("auto chosen = %q, want 129.204.155.85", chosen)
	}
	wantAuto := []string{
		"stun:43.139.148.5:3478",
		"stun:129.204.155.85:3478",
		"turn:129.204.155.85:3478?transport=udp",
		"turn:129.204.155.85:3478?transport=tcp",
	}
	if !reflect.DeepEqual(autoCreds.URLs, wantAuto) {
		t.Fatalf("auto URLs = %v, want %v", autoCreds.URLs, wantAuto)
	}

	// Manual mode pins the requested node even if slower.
	manualCreds, chosen := SelectTURNCredentials(creds, "43.139.148.5", probes)
	if chosen != "43.139.148.5" {
		t.Fatalf("manual chosen = %q, want 43.139.148.5", chosen)
	}
	wantManual := []string{
		"stun:43.139.148.5:3478",
		"stun:129.204.155.85:3478",
		"turn:43.139.148.5:3478?transport=udp",
		"turn:43.139.148.5:3478?transport=tcp",
	}
	if !reflect.DeepEqual(manualCreds.URLs, wantManual) {
		t.Fatalf("manual URLs = %v, want %v", manualCreds.URLs, wantManual)
	}

	// Stale manual host falls back to best probed auto node.
	staleCreds, chosen := SelectTURNCredentials(creds, "9.9.9.9", probes)
	if chosen != "129.204.155.85" || !reflect.DeepEqual(staleCreds.URLs, wantAuto) {
		t.Fatalf("stale fallback chosen=%q urls=%v", chosen, staleCreds.URLs)
	}

	// Unreachable probes preserve all URLs as fallback.
	fallbackCreds, chosen := SelectTURNCredentials(creds, "", []TURNProbeResult{
		{Host: "43.139.148.5", Reachable: false, Err: "timeout"},
		{Host: "129.204.155.85", Reachable: false, Err: "timeout"},
	})
	if chosen != "" || !reflect.DeepEqual(fallbackCreds.URLs, creds.URLs) {
		t.Fatalf("unreachable fallback chosen=%q urls=%v", chosen, fallbackCreds.URLs)
	}
}

func TestPrioritizeTURNCredentialsMovesPreferredHostFirst(t *testing.T) {
	creds := ICECredentials{
		URLs: []string{
			"stun:43.139.148.5:3478",
			"turn:43.139.148.5:3478?transport=udp",
			"turn:43.139.148.5:3478?transport=tcp",
			"turn:129.204.155.85:3478?transport=udp",
			"turn:129.204.155.85:3478?transport=tcp",
		},
	}
	got := PrioritizeTURNCredentials(creds, "129.204.155.85")
	want := []string{
		"stun:43.139.148.5:3478",
		"turn:129.204.155.85:3478?transport=udp",
		"turn:129.204.155.85:3478?transport=tcp",
		"turn:43.139.148.5:3478?transport=udp",
		"turn:43.139.148.5:3478?transport=tcp",
	}
	if !reflect.DeepEqual(got.URLs, want) {
		t.Fatalf("prioritized URLs = %v, want %v", got.URLs, want)
	}
}

func startFakeSTUNResponder(t *testing.T, delay time.Duration) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 20 || binary.BigEndian.Uint32(buf[4:8]) != stunMagicCookie {
				continue
			}
			var resp [20]byte
			binary.BigEndian.PutUint16(resp[0:2], 0x0101)
			binary.BigEndian.PutUint16(resp[2:4], 0)
			binary.BigEndian.PutUint32(resp[4:8], stunMagicCookie)
			copy(resp[8:20], buf[8:20])
			go func(dst net.Addr, pkt [20]byte) {
				if delay > 0 {
					time.Sleep(delay)
				}
				_, _ = pc.WriteTo(pkt[:], dst)
			}(addr, resp)
		}
	}()
	return pc.LocalAddr().String()
}

func TestProbeTURNNodesMeasuresUDPSTUNAndTCPFallback(t *testing.T) {
	slowAddr := startFakeSTUNResponder(t, 45*time.Millisecond)
	fastAddr := startFakeSTUNResponder(t, 0)

	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tcpLn.Close() })
	go func() {
		for {
			c, err := tcpLn.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	nodes := []TURNNode{
		{Host: "slow.turn.test", Label: "Slow", URLs: []string{"turn:" + slowAddr + "?transport=udp"}},
		{Host: "fast.turn.test", Label: "Fast", URLs: []string{"turn:" + fastAddr + "?transport=udp"}},
		{Host: "tcp.turn.test", Label: "TCP", URLs: []string{"turn:" + tcpLn.Addr().String() + "?transport=tcp"}},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	results := ProbeTURNNodes(ctx, nodes)
	if len(results) != 3 {
		t.Fatalf("results len = %d, want 3", len(results))
	}
	if !results[0].Reachable || results[0].Transport != "udp" {
		t.Fatalf("slow probe = %+v", results[0])
	}
	if !results[1].Reachable || results[1].Transport != "udp" {
		t.Fatalf("fast probe = %+v", results[1])
	}
	if !results[2].Reachable || results[2].Transport != "tcp" {
		t.Fatalf("tcp probe = %+v", results[2])
	}
	if results[1].RTT >= results[0].RTT {
		t.Fatalf("expected fast RTT (%s) < slow RTT (%s)", results[1].RTT, results[0].RTT)
	}
}

func TestTURNNodeMaxKbpsResolvesByHostAndConservativeFallback(t *testing.T) {
	creds := ICECredentials{
		TurnNodes: []TURNNode{
			{Host: "43.139.148.5", Label: "广州 1 (4M)", MaxKbps: 3200, URLs: []string{"turn:43.139.148.5:3478?transport=udp"}},
			{Host: "129.204.155.85", Label: "广州 MH (3M)", MaxKbps: 2400, URLs: []string{"turn:129.204.155.85:3478?transport=udp"}},
			{Host: "hk-200m.example", Label: "香港 (200M)", MaxKbps: 160000, URLs: []string{"turn:hk-200m.example:3478?transport=udp"}},
			{Host: "sg-1g.example", Label: "新加坡 (1G)", MaxKbps: 800000, URLs: []string{"turn:sg-1g.example:3478?transport=udp"}},
		},
	}
	if got := TURNNodeMaxKbps(creds, "43.139.148.5"); got != 3200 {
		t.Fatalf("43.139.148.5 max_kbps = %d, want 3200", got)
	}
	if got := TURNNodeMaxKbps(creds, "129.204.155.85"); got != 2400 {
		t.Fatalf("129.204.155.85 max_kbps = %d, want 2400", got)
	}
	if got := TURNNodeMaxKbps(creds, "hk-200m.example"); got != 160000 {
		t.Fatalf("hk-200m max_kbps = %d, want 160000", got)
	}
	if got := TURNNodeMaxKbps(creds, "sg-1g.example"); got != 800000 {
		t.Fatalf("sg-1g max_kbps = %d, want 800000", got)
	}
	if got := TURNNodeMaxKbps(creds, ""); got != 2400 {
		t.Fatalf("unspecified host conservative min max_kbps = %d, want 2400", got)
	}
}

func TestTURNNodeMaxKbpsUncappedCustomNodePolicy(t *testing.T) {
	uncappedCustomOnly := ICECredentials{
		TurnNodes: []TURNNode{
			{Host: "my-relay.example", Label: "My Relay", Custom: true, MaxKbps: 0, URLs: []string{"turn:my-relay.example:3478?transport=udp"}},
		},
	}
	if got := TURNNodeMaxKbps(uncappedCustomOnly, "my-relay.example"); got != DefaultUncappedCustomTURNMaxKbps {
		t.Fatalf("uncapped custom host max_kbps = %d, want %d", got, DefaultUncappedCustomTURNMaxKbps)
	}
	if got := TURNNodeMaxKbps(uncappedCustomOnly, ""); got != DefaultUncappedCustomTURNMaxKbps {
		t.Fatalf("uncapped custom-only empty host max_kbps = %d, want %d", got, DefaultUncappedCustomTURNMaxKbps)
	}

	// Custom node with explicit MaxKbps strictly preserves its configured cap.
	mixed := ICECredentials{
		TurnNodes: []TURNNode{
			{Host: "custom-uncapped.example", Custom: true, MaxKbps: 0, URLs: []string{"turn:custom-uncapped.example:3478?transport=udp"}},
			{Host: "custom-8m.example", Custom: true, MaxKbps: 8000, URLs: []string{"turn:custom-8m.example:3478?transport=udp"}},
			{Host: "official-4m.example", Custom: false, MaxKbps: 3200, URLs: []string{"turn:official-4m.example:3478?transport=udp"}},
		},
	}
	if got := TURNNodeMaxKbps(mixed, "custom-uncapped.example"); got != DefaultUncappedCustomTURNMaxKbps {
		t.Fatalf("custom-uncapped max_kbps = %d, want %d", got, DefaultUncappedCustomTURNMaxKbps)
	}
	if got := TURNNodeMaxKbps(mixed, "custom-8m.example"); got != 8000 {
		t.Fatalf("custom-8m max_kbps = %d, want 8000", got)
	}
	if got := TURNNodeMaxKbps(mixed, "official-4m.example"); got != 3200 {
		t.Fatalf("official-4m max_kbps = %d, want 3200", got)
	}
	if got := TURNNodeMaxKbps(mixed, ""); got != 3200 {
		t.Fatalf("mixed conservative min max_kbps = %d, want 3200", got)
	}

	// Non-custom legacy node with MaxKbps == 0 still returns 0 (preserving 3.2M/30fps fallback).
	legacyOfficial := ICECredentials{
		TurnNodes: []TURNNode{
			{Host: "custom-uncapped.example", Custom: true, MaxKbps: 0, URLs: []string{"turn:custom-uncapped.example:3478?transport=udp"}},
			{Host: "legacy-official.example", Custom: false, MaxKbps: 0, URLs: []string{"turn:legacy-official.example:3478?transport=udp"}},
		},
	}
	if got := TURNNodeMaxKbps(legacyOfficial, "legacy-official.example"); got != 0 {
		t.Fatalf("legacy official max_kbps = %d, want 0", got)
	}
	if got := TURNNodeMaxKbps(legacyOfficial, ""); got != 0 {
		t.Fatalf("mixed with legacy official max_kbps = %d, want 0", got)
	}
}
