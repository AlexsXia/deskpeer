package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/pion/webrtc/v4"
	"golang.org/x/net/ipv4"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/natmap"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestBuildPunchPorts(t *testing.T) {
	w1 := buildPunchPorts(35059, 1)
	if len(w1) != 80 {
		t.Fatalf("wave 1 len = %d, want 80", len(w1))
	}
	seen := make(map[int]bool, len(w1))
	for _, p := range w1 {
		if p == 35059 || p < 1024 || p > 65535 {
			t.Fatalf("invalid port in wave 1: %d", p)
		}
		if seen[p] {
			t.Fatalf("duplicate port %d in wave 1", p)
		}
		seen[p] = true
	}
	if !seen[35060] || !seen[35059+64] || !seen[35058] || !seen[35059-16] {
		t.Fatal("wave 1 missing expected boundary ports")
	}

	w2 := buildPunchPorts(35059, 2)
	if len(w2) != 144 {
		t.Fatalf("wave 2 len = %d, want 144", len(w2))
	}

	w3 := buildPunchPorts(65520, 3)
	for _, p := range w3 {
		if p < 1024 || p > 65535 || p == 65520 {
			t.Fatalf("wave 3 port out of bounds: %d", p)
		}
	}

	if got := buildPunchPorts(0, 1); len(got) != 0 {
		t.Fatalf("invalid basePort produced %v", got)
	}
}

func TestBuildPunchPortsForHint(t *testing.T) {
	w1Plus4 := buildPunchPortsForHint(40000, 1, NATHint{
		PeerType:     protocol.NATTypeSymmetricSequential,
		PeerPortStep: 4,
	})
	if len(w1Plus4) < 100 {
		t.Fatalf("stride +4 wave 1 len = %d", len(w1Plus4))
	}
	if w1Plus4[0] != 40004 || w1Plus4[1] != 40008 || w1Plus4[47] != 40192 {
		t.Fatalf("stride +4 first ports = %v, %v, ..., %v", w1Plus4[0], w1Plus4[1], w1Plus4[47])
	}

	w1Minus2 := buildPunchPortsForHint(40000, 1, NATHint{
		PeerType:     protocol.NATTypeSymmetricSequential,
		PeerPortStep: -2,
	})
	if w1Minus2[0] != 39998 || w1Minus2[1] != 39996 {
		t.Fatalf("stride -2 first ports = %v, %v", w1Minus2[0], w1Minus2[1])
	}

	w1Rand := buildPunchPortsForHint(40000, 1, NATHint{
		PeerType: protocol.NATTypeSymmetricRandom,
	})
	if len(w1Rand) != 256 {
		t.Fatalf("symmetric-random wave 1 len = %d, want 256", len(w1Rand))
	}

	w1SymToCone := buildPunchPortsForHint(40000, 1, NATHint{
		LocalType: protocol.NATTypeSymmetricRandom,
		PeerType:  protocol.NATTypeCone,
	})
	if len(w1SymToCone) != 0 {
		t.Fatalf("symmetric->cone wrong-port probe len = %d, want 0", len(w1SymToCone))
	}

	w1Default := buildPunchPortsForHint(40000, 1, NATHint{PeerType: protocol.NATTypeCone})
	if len(w1Default) != 80 {
		t.Fatalf("default fallback wave 1 len = %d, want 80", len(w1Default))
	}
}

func TestNATPunchDisabledByEnv(t *testing.T) {
	t.Setenv("DESKPEER_DISABLE_NAT_PUNCH", "true")
	t.Setenv("DESKPEER_DISABLE_NAT_MAP", "1")
	p, err := NewWithOptions(client.ICECredentials{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.puncher != nil {
		t.Fatal("expected puncher to be nil when DESKPEER_DISABLE_NAT_PUNCH=true")
	}
	if p.punchNet != nil && p.punchNet.mapper != nil {
		t.Fatal("expected mapper to be nil when DESKPEER_DISABLE_NAT_MAP=1")
	}
}

func TestParseCandidateEndpointAndPublicIPv4(t *testing.T) {
	typ, proto, ip, port, ok := parseCandidateEndpoint("candidate:1 1 udp 1686052607 120.229.121.81 35059 typ srflx raddr 10.0.0.148 rport 55446")
	if !ok || typ != "srflx" || proto != "udp" || !ip.Equal(net.IPv4(120, 229, 121, 81)) || port != 35059 {
		t.Fatalf("unexpected parseCandidateEndpoint result: typ=%q proto=%q ip=%v port=%d ok=%v", typ, proto, ip, port, ok)
	}
	if !isPublicUnicastIPv4(net.IPv4(14, 216, 0, 36)) {
		t.Fatal("expected public IP to be accepted")
	}
	for _, bad := range []net.IP{
		net.IPv4(192, 168, 1, 1),
		net.IPv4(10, 0, 0, 1),
		net.IPv4(100, 64, 0, 1),
		net.IPv4(198, 18, 0, 1),
		net.IPv4(127, 0, 0, 1),
	} {
		if isPublicUnicastIPv4(bad) {
			t.Fatalf("isPublicUnicastIPv4(%s) = true, want false", bad)
		}
	}
}

func TestPeerOnExtraICECandidateBuffersAndFlushes(t *testing.T) {
	p, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	init, ok := buildMappedSRFLXCandidate(&natmap.Mapping{
		Method:       natmap.MethodUPnP,
		ExternalIP:   net.IPv4(203, 0, 113, 88),
		ExternalPort: 51234,
		InternalPort: 51234,
	}, net.IPv4(192, 168, 1, 142))
	if !ok {
		t.Fatal("buildMappedSRFLXCandidate returned false")
	}
	p.emitExtraICECandidate(init)

	var got []webrtc.ICECandidateInit
	p.OnExtraICECandidate(func(c webrtc.ICECandidateInit) {
		got = append(got, c)
	})
	if len(got) != 1 || !strings.Contains(got[0].Candidate, "203.0.113.88 51234 typ srflx") {
		t.Fatalf("flushed extra candidates = %+v", got)
	}
}

func runSimulatedNATPair(
	t *testing.T,
	nat4Offset int,
	nat3Opts Options,
	waitBudget time.Duration,
) (connected bool, relay bool, pairSummary string) {
	t.Helper()
	return runSimulatedNATPairWithPeerOpts(t, 0, nat4Offset, nat3Opts, Options{
		DisableNATPunch: true, // Android-like peer: no TX hole-punching
	}, waitBudget)
}

func TestHardNATPunchConnectsNAT3AndSequentialNAT4(t *testing.T) {
	fastCfg := PunchConfig{
		InitialDelay:   40 * time.Millisecond,
		Wave2Delay:     250 * time.Millisecond,
		Wave3Delay:     600 * time.Millisecond,
		Wave4Delay:     1100 * time.Millisecond,
		PacketInterval: 500 * time.Microsecond,
	}

	t.Run("without_punch_deadlocks", func(t *testing.T) {
		ok, _, _ := runSimulatedNATPair(t, 7, Options{DisableNATPunch: true, PunchConfig: &fastCfg}, 1200*time.Millisecond)
		if ok {
			t.Fatal("expected NAT3 <-> Sequential-NAT4 without punching to fail, but it connected")
		}
	})

	for _, offset := range []int{7, 45} {
		t.Run("with_punch_connects_p2p_offset_"+strconv.Itoa(offset), func(t *testing.T) {
			ok, relay, summary := runSimulatedNATPair(t, offset, Options{PunchConfig: &fastCfg}, 5*time.Second)
			if !ok {
				t.Fatalf("expected NAT3 <-> Sequential-NAT4 (offset +%d) with hard-NAT punching to connect", offset)
			}
			if relay {
				t.Fatalf("expected pure P2P path, got relay (%s)", summary)
			}
		})
	}
}

func TestHardNATPunchConnectsNAT3AndStride4NAT4(t *testing.T) {
	// Make Wave2 far away so ONLY Wave 1 stride-guided punching can hit +80 (20*4) in time.
	wave1OnlyCfg := PunchConfig{
		InitialDelay:   40 * time.Millisecond,
		Wave2Delay:     15 * time.Second,
		Wave3Delay:     20 * time.Second,
		Wave4Delay:     25 * time.Second,
		PacketInterval: 500 * time.Microsecond,
	}

	ok, relay, summary := runSimulatedNATPair(t, 80, Options{
		PunchConfig:     &wave1OnlyCfg,
		LocalNATType:    protocol.NATTypeCone,
		PeerNATType:     protocol.NATTypeSymmetricSequential,
		PeerNATPortStep: 4,
	}, 3*time.Second)
	if !ok {
		t.Fatal("expected Wave 1 stride-4 punching to connect NAT3 <-> Stride-4 NAT4 (+80 offset) within 3s")
	}
	if relay {
		t.Fatalf("expected pure P2P path, got relay (%s)", summary)
	}
}

func TestBuildSTUNPunchPacketAndSDPExtract(t *testing.T) {
	p, err := NewWithOptions(client.ICECredentials{}, Options{DisableNATMap: true, DisableNATPunch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.OpenChannels(); err != nil {
		t.Fatal(err)
	}
	offer, err := p.CreateOffer(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	localUfrag, localPwd := extractICECredentialsFromSDP(offer.SDP)
	if localUfrag == "" || localPwd == "" {
		t.Fatalf("failed to extract ICE credentials from SDP: ufrag=%q pwd=%q", localUfrag, localPwd)
	}

	raw, txID, ok := buildSTUNPunchPacket(localUfrag, "remUfrag1", "remPasswordSecret123456", true)
	if !ok || !stun.IsMessage(raw) {
		t.Fatalf("expected valid STUN packet, ok=%v len=%d", ok, len(raw))
	}
	msg := &stun.Message{Raw: raw}
	if err := msg.Decode(); err != nil {
		t.Fatalf("decode STUN punch packet: %v", err)
	}
	if msg.TransactionID != txID {
		t.Fatalf("transaction ID mismatch: %x != %x", msg.TransactionID, txID)
	}
	var user stun.Username
	if err := user.GetFrom(msg); err != nil || string(user) != "remUfrag1:"+localUfrag {
		t.Fatalf("unexpected STUN USERNAME: %q err=%v", string(user), err)
	}
	if !msg.Contains(stun.AttrPriority) {
		t.Fatal("expected STUN PRIORITY attribute")
	}
	if !msg.Contains(stun.AttrICEControlling) {
		t.Fatal("expected STUN ICE-CONTROLLING attribute")
	}
	if err := stun.NewShortTermIntegrity("remPasswordSecret123456").Check(msg); err != nil {
		t.Fatalf("STUN MESSAGE-INTEGRITY check failed: %v", err)
	}
	if err := stun.Fingerprint.Check(msg); err != nil {
		t.Fatalf("STUN FINGERPRINT check failed: %v", err)
	}

	rawCtrl, _, ok := buildSTUNPunchPacket(localUfrag, "remUfrag1", "remPasswordSecret123456", false)
	if !ok {
		t.Fatal("expected valid controlled STUN packet")
	}
	msgCtrl := &stun.Message{Raw: rawCtrl}
	if err := msgCtrl.Decode(); err != nil {
		t.Fatalf("decode controlled STUN punch packet: %v", err)
	}
	if !msgCtrl.Contains(stun.AttrICEControlled) {
		t.Fatal("expected STUN ICE-CONTROLLED attribute")
	}
}

func TestHardNATPunchSTUNRevivesLegacyPeerAfterMaxBindingRequests(t *testing.T) {
	// Legacy peer (e.g. v0.0.37) uses default MaxBindingRequests=7 (~1.4s) and DisableNATPunch=true.
	// Punching starts after 1.7s, after the legacy peer has exhausted its 7 binding requests.
	delayedCfg := PunchConfig{
		InitialDelay:   1700 * time.Millisecond,
		Wave2Delay:     2300 * time.Millisecond,
		Wave3Delay:     3000 * time.Millisecond,
		Wave4Delay:     4000 * time.Millisecond,
		Wave5Delay:     5000 * time.Millisecond,
		Wave6Delay:     6000 * time.Millisecond,
		PacketInterval: 500 * time.Microsecond,
	}

	t.Run("updated_controller_to_legacy_agent", func(t *testing.T) {
		ok, relay, summary := runSimulatedNATPairFull(t, 0, 7, true, Options{
			PunchConfig: &delayedCfg,
		}, Options{
			DisableNATPunch:       true,
			ICEMaxBindingRequests: 7,
		}, 6*time.Second)
		if !ok {
			t.Fatal("expected STUN punch from updated controller to revive legacy controlled agent (MaxBindingRequests=7) and connect P2P")
		}
		if relay {
			t.Fatalf("expected pure P2P path, got relay (%s)", summary)
		}
	})

	t.Run("legacy_controller_to_updated_agent", func(t *testing.T) {
		normalCfg := PunchConfig{
			InitialDelay:   250 * time.Millisecond,
			Wave2Delay:     800 * time.Millisecond,
			Wave3Delay:     1600 * time.Millisecond,
			Wave4Delay:     2600 * time.Millisecond,
			Wave5Delay:     3800 * time.Millisecond,
			Wave6Delay:     5000 * time.Millisecond,
			PacketInterval: 500 * time.Microsecond,
		}
		ok, relay, summary := runSimulatedNATPairFull(t, 0, 7, false, Options{
			PunchConfig: &normalCfg,
		}, Options{
			DisableNATPunch:       true,
			ICEMaxBindingRequests: 7,
		}, 6*time.Second)
		if !ok {
			t.Fatal("expected updated agent to connect P2P with legacy controlling controller (MaxBindingRequests=7)")
		}
		if relay {
			t.Fatalf("expected pure P2P path, got relay (%s)", summary)
		}
	})
}

func TestHardNATPunchConnectsSymmetricToSymmetric(t *testing.T) {
	fastCfg := PunchConfig{
		InitialDelay:   50 * time.Millisecond,
		Wave2Delay:     300 * time.Millisecond,
		Wave3Delay:     700 * time.Millisecond,
		Wave4Delay:     1200 * time.Millisecond,
		Wave5Delay:     1800 * time.Millisecond,
		Wave6Delay:     2500 * time.Millisecond,
		PacketInterval: 500 * time.Microsecond,
	}

	ok, relay, summary := runSimulatedNATPairWithPeerOpts(t, 7, 9, Options{
		PunchConfig:  &fastCfg,
		LocalNATType: protocol.NATTypeSymmetricSequential,
		PeerNATType:  protocol.NATTypeSymmetricSequential,
	}, Options{
		PunchConfig:  &fastCfg,
		LocalNATType: protocol.NATTypeSymmetricSequential,
		PeerNATType:  protocol.NATTypeSymmetricSequential,
	}, 5*time.Second)
	if !ok {
		t.Fatal("expected Symmetric(+7) <-> Symmetric(+9) with STUN punching to connect P2P")
	}
	if relay {
		t.Fatalf("expected pure P2P path, got relay (%s)", summary)
	}
}

func TestHardNATPunchConnectsLargeCGNATOffset(t *testing.T) {
	fastCfg := PunchConfig{
		InitialDelay:   40 * time.Millisecond,
		Wave2Delay:     200 * time.Millisecond,
		Wave3Delay:     450 * time.Millisecond,
		Wave4Delay:     900 * time.Millisecond,
		Wave5Delay:     1400 * time.Millisecond,
		Wave6Delay:     2000 * time.Millisecond,
		PacketInterval: 500 * time.Microsecond,
	}

	ok, relay, summary := runSimulatedNATPair(t, 300, Options{PunchConfig: &fastCfg}, 5*time.Second)
	if !ok {
		t.Fatal("expected Wave 3 punching to connect NAT3 <-> Large-CGNAT (+300 offset)")
	}
	if relay {
		t.Fatalf("expected pure P2P path, got relay (%s)", summary)
	}
}

func runSimulatedNATPairWithPeerOpts(
	t *testing.T,
	nat3Offset int,
	nat4Offset int,
	nat3Opts Options,
	nat4Opts Options,
	waitBudget time.Duration,
) (connected bool, relay bool, pairSummary string) {
	t.Helper()
	return runSimulatedNATPairFull(t, nat3Offset, nat4Offset, false, nat3Opts, nat4Opts, waitBudget)
}

func runSimulatedNATPairFull(
	t *testing.T,
	nat3Offset int,
	nat4Offset int,
	nat3IsOfferer bool,
	nat3Opts Options,
	nat4Opts Options,
	waitBudget time.Duration,
) (connected bool, relay bool, pairSummary string) {
	t.Helper()

	sw := newSimNATSwitch(nat4Offset)
	sw.nat3Offset = nat3Offset
	creds := client.ICECredentials{
		URLs: []string{"stun:192.0.2.1:3478"},
	}

	nat3Opts.P2POnly = true
	nat3Opts.Net = sw.hostNet(simRoleNAT3)
	nat3Opts.DisableNATMap = true
	nat3Peer, err := NewWithOptions(creds, nat3Opts)
	if err != nil {
		t.Fatal(err)
	}
	defer nat3Peer.Close()

	nat4Opts.P2POnly = true
	nat4Opts.Net = sw.hostNet(simRoleNAT4)
	nat4Opts.DisableNATMap = true
	nat4Peer, err := NewWithOptions(creds, nat4Opts)
	if err != nil {
		t.Fatal(err)
	}
	defer nat4Peer.Close()

	offerer, answerer := nat4Peer, nat3Peer
	if nat3IsOfferer {
		offerer, answerer = nat3Peer, nat4Peer
	}

	if err := offerer.AddVideoReceiver(protocol.VideoCodecVP8); err != nil {
		t.Fatal(err)
	}
	if _, err := offerer.OpenChannels(); err != nil {
		t.Fatal(err)
	}

	nat3StateCh := make(chan webrtc.PeerConnectionState, 16)
	nat4StateCh := make(chan webrtc.PeerConnectionState, 16)
	nat3Peer.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		select {
		case nat3StateCh <- s:
		default:
		}
	})
	nat4Peer.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		select {
		case nat4StateCh <- s:
		default:
		}
	})

	nat3Cands := make(chan webrtc.ICECandidateInit, 32)
	nat4Cands := make(chan webrtc.ICECandidateInit, 32)
	nat3Peer.OnICECandidate(candidateSink(nat3Cands))
	nat4Peer.OnICECandidate(candidateSink(nat4Cands))

	ctx, cancel := context.WithTimeout(context.Background(), waitBudget)
	defer cancel()

	offer, err := offerer.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := answerer.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := answerer.AddVideoTrack(protocol.VideoCodecVP8); err != nil {
		t.Fatal(err)
	}
	answer, err := answerer.CreateAnswer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := offerer.SetAnswer(answer); err != nil {
		t.Fatal(err)
	}

	go pumpCandidates(ctx, nat4Cands, nat3Peer.AddICECandidate)
	go pumpCandidates(ctx, nat3Cands, nat4Peer.AddICECandidate)

	var nat3OK, nat4OK bool
	for !nat3OK || !nat4OK {
		select {
		case s := <-nat3StateCh:
			if s == webrtc.PeerConnectionStateConnected {
				nat3OK = true
			}
		case s := <-nat4StateCh:
			if s == webrtc.PeerConnectionStateConnected {
				nat4OK = true
			}
		case <-ctx.Done():
			return false, false, ""
		}
	}

	if pair, pErr := nat3Peer.SelectedCandidatePair(); pErr == nil && pair != nil && pair.Local != nil && pair.Remote != nil {
		isRelay := pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay
		return true, isRelay, pair.Local.Typ.String() + "<->" + pair.Remote.Typ.String()
	}
	return true, false, ""
}

type simRole int

const (
	simRoleNAT3 simRole = iota + 1
	simRoleNAT4
)

type simPacket struct {
	data []byte
	from *net.UDPAddr
}

type simNATSwitch struct {
	stunIP     net.IP
	stunPort   int
	nat3LAN    net.IP
	nat3Pub    net.IP
	nat3Offset int
	nat4LAN    net.IP
	nat4Pub    net.IP
	nat4Offset int

	mu          sync.Mutex
	nextPort    int
	nat3Sockets map[int]*simUDPConn
	nat4Sockets map[int]*simUDPConn
	nat3Allowed map[string]bool // "pubPort|srcIP:srcPort"
	nat4Allowed map[string]bool // "pubPort|srcIP:srcPort"
	nat3STUNMap map[int]int     // localPort -> STUN mapped port (when nat3Offset != 0)
	nat3PeerMap map[int]int     // localPort -> peer mapped port (when nat3Offset != 0)
	nat3NextPub int
	nat4STUNMap   map[int]int // localPort -> STUN mapped port (e.g. 40000)
	nat4PeerMap   map[int]int // localPort -> peer mapped port (40000 + offset)
	nat4NextPub   int
	nat4Random    bool
	nat4RandState uint64
	nat4RandMap   map[string]int
	nat4RandOwner map[int]int
	nat4RandUsed  map[int]bool
}

func newSimNATSwitch(nat4Offset int) *simNATSwitch {
	return &simNATSwitch{
		stunIP:        net.IPv4(192, 0, 2, 1),
		stunPort:      3478,
		nat3LAN:       net.IPv4(192, 168, 10, 10),
		nat3Pub:       net.IPv4(203, 0, 113, 10),
		nat4LAN:       net.IPv4(10, 0, 10, 20),
		nat4Pub:       net.IPv4(198, 51, 100, 20),
		nat4Offset:    nat4Offset,
		nextPort:      51000,
		nat3Sockets:   make(map[int]*simUDPConn),
		nat4Sockets:   make(map[int]*simUDPConn),
		nat3Allowed:   make(map[string]bool),
		nat4Allowed:   make(map[string]bool),
		nat3STUNMap:   make(map[int]int),
		nat3PeerMap:   make(map[int]int),
		nat3NextPub:   30000,
		nat4STUNMap:   make(map[int]int),
		nat4PeerMap:   make(map[int]int),
		nat4NextPub:   40000,
		nat4RandState: 0x9e3779b97f4a7c15,
		nat4RandMap:   make(map[string]int),
		nat4RandOwner: make(map[int]int),
		nat4RandUsed:  make(map[int]bool),
	}
}

func (s *simNATSwitch) nextRandomNAT4PortLocked() int {
	for {
		// SplitMix64 step for uniform deterministic ports across [1024, 65535].
		s.nat4RandState += 0x9e3779b97f4a7c15
		z := s.nat4RandState
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		port := 1024 + int(z%uint64(65535-1024+1))
		if !s.nat4RandUsed[port] {
			s.nat4RandUsed[port] = true
			return port
		}
	}
}

func (s *simNATSwitch) nat4PublicPortLocked(localPort int, dstIP net.IP, dstPort int) int {
	key := strconv.Itoa(localPort) + "|" + dstIP.String() + ":" + strconv.Itoa(dstPort)
	if p, ok := s.nat4RandMap[key]; ok {
		return p
	}
	p := s.nextRandomNAT4PortLocked()
	s.nat4RandMap[key] = p
	s.nat4RandOwner[p] = localPort
	return p
}

func (s *simNATSwitch) hostNet(role simRole) transport.Net {
	return &simHostNet{sw: s, role: role}
}

func (s *simNATSwitch) bind(role simRole) *simUDPConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	port := s.nextPort
	s.nextPort++
	ip := s.nat3LAN
	table := s.nat3Sockets
	if role == simRoleNAT4 {
		ip = s.nat4LAN
		table = s.nat4Sockets
	}
	c := &simUDPConn{
		sw:         s,
		role:       role,
		local:      &net.UDPAddr{IP: append(net.IP(nil), ip...), Port: port},
		rxCh:       make(chan simPacket, 256),
		closed:     make(chan struct{}),
		deadlineCh: make(chan struct{}, 1),
	}
	table[port] = c
	return c
}

func (s *simNATSwitch) unbind(role simRole, port int) {
	s.mu.Lock()
	if role == simRoleNAT3 {
		delete(s.nat3Sockets, port)
	} else {
		delete(s.nat4Sockets, port)
	}
	s.mu.Unlock()
}

func (s *simNATSwitch) send(role simRole, fromPort int, dst *net.UDPAddr, data []byte) {
	if dst == nil || dst.IP == nil || dst.Port <= 0 {
		return
	}
	dstIP4 := dst.IP.To4()
	if dstIP4 == nil {
		return
	}
	pktCopy := append([]byte(nil), data...)

	s.mu.Lock()
	// STUN server handling: respond immediately with XOR-MAPPED-ADDRESS for the translated source.
	if dstIP4.Equal(s.stunIP) && dst.Port == s.stunPort {
		var extIP net.IP
		var extPort int
		var targetSock *simUDPConn
		if role == simRoleNAT3 {
			extIP = s.nat3Pub
			if s.nat3Offset == 0 {
				extPort = fromPort // Endpoint-independent mapping on NAT3
			} else {
				p, ok := s.nat3STUNMap[fromPort]
				if !ok {
					p = s.nat3NextPub
					s.nat3NextPub += s.nat3Offset + 10
					s.nat3STUNMap[fromPort] = p
				}
				extPort = p
			}
			targetSock = s.nat3Sockets[fromPort]
			s.nat3Allowed[natRuleKey(extPort, s.stunIP, s.stunPort)] = true
		} else {
			extIP = s.nat4Pub
			if s.nat4Random {
				extPort = s.nat4PublicPortLocked(fromPort, dstIP4, dst.Port)
			} else {
				p, ok := s.nat4STUNMap[fromPort]
				if !ok {
					p = s.nat4NextPub
					s.nat4NextPub += s.nat4Offset + 10
					s.nat4STUNMap[fromPort] = p
				}
				extPort = p
			}
			targetSock = s.nat4Sockets[fromPort]
			s.nat4Allowed[natRuleKey(extPort, s.stunIP, s.stunPort)] = true
		}
		s.mu.Unlock()
		if targetSock != nil {
			if resp := buildFakeSTUNBindingSuccess(pktCopy, extIP, extPort); resp != nil {
				targetSock.deliver(resp, &net.UDPAddr{IP: append(net.IP(nil), s.stunIP...), Port: s.stunPort})
			}
		}
		return
	}

	if role == simRoleNAT3 {
		pubPort := fromPort
		if s.nat3Offset != 0 {
			var ok bool
			pubPort, ok = s.nat3PeerMap[fromPort]
			if !ok {
				stunBase, hasStun := s.nat3STUNMap[fromPort]
				if !hasStun {
					stunBase = s.nat3NextPub
					s.nat3NextPub += s.nat3Offset + 10
					s.nat3STUNMap[fromPort] = stunBase
				}
				pubPort = stunBase + s.nat3Offset
				s.nat3PeerMap[fromPort] = pubPort
			}
		}
		// NAT3 outbound: records pinhole for (pubPort <- dstIP4:dst.Port)
		s.nat3Allowed[natRuleKey(pubPort, dstIP4, dst.Port)] = true
		if dstIP4.Equal(s.nat4Pub) {
			if !s.nat4Allowed[natRuleKey(dst.Port, s.nat3Pub, pubPort)] {
				s.mu.Unlock()
				return
			}
			// Find local NAT4 socket owning dst.Port (could be nat4RandOwner, nat4PeerMap, or nat4STUNMap)
			var dstSock *simUDPConn
			if s.nat4Random {
				if lp, ok := s.nat4RandOwner[dst.Port]; ok {
					dstSock = s.nat4Sockets[lp]
				}
			} else {
				for lp, pubP := range s.nat4PeerMap {
					if pubP == dst.Port {
						dstSock = s.nat4Sockets[lp]
						break
					}
				}
				if dstSock == nil {
					for lp, pubP := range s.nat4STUNMap {
						if pubP == dst.Port {
							dstSock = s.nat4Sockets[lp]
							break
						}
					}
				}
			}
			fromPub := &net.UDPAddr{IP: append(net.IP(nil), s.nat3Pub...), Port: pubPort}
			s.mu.Unlock()
			if dstSock != nil {
				dstSock.deliver(pktCopy, fromPub)
			}
			return
		}
		s.mu.Unlock()
		return
	}

	// NAT4 outbound (Symmetric NAT):
	// Sending to NAT3 public IP uses STUNPort + nat4Offset or independent random port.
	var pubPort int
	if s.nat4Random {
		pubPort = s.nat4PublicPortLocked(fromPort, dstIP4, dst.Port)
	} else {
		var ok bool
		pubPort, ok = s.nat4PeerMap[fromPort]
		if !ok {
			stunBase, hasStun := s.nat4STUNMap[fromPort]
			if !hasStun {
				stunBase = s.nat4NextPub
				s.nat4NextPub += s.nat4Offset + 10
				s.nat4STUNMap[fromPort] = stunBase
			}
			pubPort = stunBase + s.nat4Offset
			s.nat4PeerMap[fromPort] = pubPort
		}
	}
	s.nat4Allowed[natRuleKey(pubPort, dstIP4, dst.Port)] = true
	if dstIP4.Equal(s.nat3Pub) {
		if !s.nat3Allowed[natRuleKey(dst.Port, s.nat4Pub, pubPort)] {
			s.mu.Unlock()
			return
		}
		var dstSock *simUDPConn
		if s.nat3Offset == 0 {
			dstSock = s.nat3Sockets[dst.Port]
		} else {
			for lp, pubP := range s.nat3PeerMap {
				if pubP == dst.Port {
					dstSock = s.nat3Sockets[lp]
					break
				}
			}
			if dstSock == nil {
				for lp, pubP := range s.nat3STUNMap {
					if pubP == dst.Port {
						dstSock = s.nat3Sockets[lp]
						break
					}
				}
			}
		}
		fromPub := &net.UDPAddr{IP: append(net.IP(nil), s.nat4Pub...), Port: pubPort}
		s.mu.Unlock()
		if dstSock != nil {
			dstSock.deliver(pktCopy, fromPub)
		}
		return
	}
	s.mu.Unlock()
}

func natRuleKey(port int, ip net.IP, remotePort int) string {
	return strconv.Itoa(port) + "|" + ip.String() + ":" + strconv.Itoa(remotePort)
}

func buildFakeSTUNBindingSuccess(req []byte, mappedIP net.IP, mappedPort int) []byte {
	// RFC 5389 Binding Request: 20-byte header with magic cookie 0x2112A442.
	if len(req) < 20 || binary.BigEndian.Uint16(req[0:2]) != 0x0001 {
		return nil
	}
	ip4 := mappedIP.To4()
	if ip4 == nil {
		return nil
	}
	// 20-byte header + 12-byte XOR-MAPPED-ADDRESS attribute.
	resp := make([]byte, 32)
	binary.BigEndian.PutUint16(resp[0:2], 0x0101) // Binding Success Response
	binary.BigEndian.PutUint16(resp[2:4], 12)     // Attribute payload length
	copy(resp[4:20], req[4:20])                   // Magic cookie + Transaction ID
	binary.BigEndian.PutUint16(resp[20:22], 0x0020)
	binary.BigEndian.PutUint16(resp[22:24], 8)
	resp[24] = 0
	resp[25] = 0x01 // IPv4
	binary.BigEndian.PutUint16(resp[26:28], uint16(mappedPort)^0x2112)
	cookie := []byte{0x21, 0x12, 0xA4, 0x42}
	for i := 0; i < 4; i++ {
		resp[28+i] = ip4[i] ^ cookie[i]
	}
	return resp
}

type simHostNet struct {
	sw   *simNATSwitch
	role simRole
}

func (h *simHostNet) Interfaces() ([]*transport.Interface, error) {
	ip := h.sw.nat3LAN
	if h.role == simRoleNAT4 {
		ip = h.sw.nat4LAN
	}
	ifc := transport.NewInterface(net.Interface{
		Index: 1,
		MTU:   1500,
		Name:  "eth0",
		Flags: net.FlagUp | net.FlagBroadcast | net.FlagMulticast,
	})
	ifc.AddAddress(&net.IPNet{IP: append(net.IP(nil), ip...), Mask: net.CIDRMask(24, 32)})
	return []*transport.Interface{ifc}, nil
}

func (h *simHostNet) InterfaceByIndex(index int) (*transport.Interface, error) {
	ifaces, _ := h.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Index == index {
			return ifc, nil
		}
	}
	return nil, errors.New("interface not found")
}

func (h *simHostNet) InterfaceByName(name string) (*transport.Interface, error) {
	ifaces, _ := h.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Name == name {
			return ifc, nil
		}
	}
	return nil, errors.New("interface not found")
}

func (h *simHostNet) ListenUDP(network string, _ *net.UDPAddr) (transport.UDPConn, error) {
	if strings.Contains(network, "6") {
		return nil, errors.New("ipv6 disabled in simulator")
	}
	return h.sw.bind(h.role), nil
}

func (h *simHostNet) ResolveUDPAddr(_ string, address string) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, errors.New("unknown host in simulator")
	}
	return &net.UDPAddr{IP: ip, Port: port}, nil
}

func (h *simHostNet) ListenPacket(string, string) (net.PacketConn, error) {
	return nil, errors.New("unsupported")
}
func (h *simHostNet) ListenTCP(string, *net.TCPAddr) (transport.TCPListener, error) {
	return nil, errors.New("tcp disabled in simulator")
}
func (h *simHostNet) Dial(string, string) (net.Conn, error) {
	return nil, errors.New("unsupported")
}
func (h *simHostNet) DialUDP(string, *net.UDPAddr, *net.UDPAddr) (transport.UDPConn, error) {
	return nil, errors.New("unsupported")
}
func (h *simHostNet) DialTCP(string, *net.TCPAddr, *net.TCPAddr) (transport.TCPConn, error) {
	return nil, errors.New("tcp disabled in simulator")
}
func (h *simHostNet) ResolveIPAddr(_ string, address string) (*net.IPAddr, error) {
	ip := net.ParseIP(address)
	if ip == nil {
		return nil, errors.New("unknown host")
	}
	return &net.IPAddr{IP: ip}, nil
}
func (h *simHostNet) ResolveTCPAddr(string, string) (*net.TCPAddr, error) {
	return nil, errors.New("tcp disabled in simulator")
}
func (h *simHostNet) CreateDialer(*net.Dialer) transport.Dialer { return nil }
func (h *simHostNet) CreateListenConfig(*net.ListenConfig) transport.ListenConfig {
	return nil
}

type simUDPConn struct {
	sw         *simNATSwitch
	role       simRole
	local      *net.UDPAddr
	rxCh       chan simPacket
	closed     chan struct{}
	deadlineCh chan struct{}
	once       sync.Once
	isDead     atomic.Bool

	mu           sync.Mutex
	readDeadline time.Time
}

func (c *simUDPConn) deliver(data []byte, from *net.UDPAddr) {
	if c.isDead.Load() {
		return
	}
	select {
	case c.rxCh <- simPacket{data: data, from: from}:
	default:
	}
}

func (c *simUDPConn) Close() error {
	c.once.Do(func() {
		c.isDead.Store(true)
		close(c.closed)
		c.sw.unbind(c.role, c.local.Port)
	})
	return nil
}

func (c *simUDPConn) LocalAddr() net.Addr  { return c.local }
func (c *simUDPConn) RemoteAddr() net.Addr { return nil }
func (c *simUDPConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.mu.Unlock()
	if c.deadlineCh != nil {
		select {
		case c.deadlineCh <- struct{}{}:
		default:
		}
	}
	return nil
}
func (c *simUDPConn) SetReadDeadline(t time.Time) error { return c.SetDeadline(t) }
func (c *simUDPConn) SetWriteDeadline(time.Time) error  { return nil }
func (c *simUDPConn) SetReadBuffer(int) error           { return nil }
func (c *simUDPConn) SetWriteBuffer(int) error          { return nil }

func (c *simUDPConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	for {
		var timer *time.Timer
		var deadlineCh <-chan time.Time
		c.mu.Lock()
		dl := c.readDeadline
		c.mu.Unlock()
		if !dl.IsZero() {
			d := time.Until(dl)
			if d <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(d)
			deadlineCh = timer.C
		}
		select {
		case <-c.closed:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, io.EOF
		case <-deadlineCh:
			return 0, nil, os.ErrDeadlineExceeded
		case <-c.deadlineCh:
			if timer != nil {
				timer.Stop()
			}
			continue
		case pkt := <-c.rxCh:
			if timer != nil {
				timer.Stop()
			}
			n := copy(b, pkt.data)
			return n, pkt.from, nil
		}
	}
}

func (c *simUDPConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.ReadFromUDP(p)
}

func (c *simUDPConn) Read(b []byte) (int, error) {
	n, _, err := c.ReadFromUDP(b)
	return n, err
}

func (c *simUDPConn) ReadMsgUDP(b, _ []byte) (n, oobn, flags int, addr *net.UDPAddr, err error) {
	n, addr, err = c.ReadFromUDP(b)
	return n, 0, 0, addr, err
}

func (c *simUDPConn) Write([]byte) (int, error) { return 0, errors.New("unconnected") }
func (c *simUDPConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	ua, ok := addr.(*net.UDPAddr)
	if !ok {
		return 0, errors.New("invalid addr")
	}
	return c.WriteToUDP(p, ua)
}

func (c *simUDPConn) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	if c.isDead.Load() {
		return 0, net.ErrClosed
	}
	c.sw.send(c.role, c.local.Port, addr, b)
	return len(b), nil
}

func (c *simUDPConn) WriteMsgUDP(b, _ []byte, addr *net.UDPAddr) (int, int, error) {
	n, err := c.WriteToUDP(b, addr)
	return n, 0, err
}

type mockBufferUDPConn struct {
	transport.UDPConn
	maxAccepted int
	readTried   []int
	writeTried  []int
	readSet     int
	writeSet    int
}

func (m *mockBufferUDPConn) SetReadBuffer(bytes int) error {
	m.readTried = append(m.readTried, bytes)
	if m.maxAccepted > 0 && bytes > m.maxAccepted {
		return errors.New("buffer too large")
	}
	m.readSet = bytes
	return nil
}

func (m *mockBufferUDPConn) SetWriteBuffer(bytes int) error {
	m.writeTried = append(m.writeTried, bytes)
	if m.maxAccepted > 0 && bytes > m.maxAccepted {
		return errors.New("buffer too large")
	}
	m.writeSet = bytes
	return nil
}

func TestConfigureUDPConnBuffersFallsBackWhenOSLimitsSize(t *testing.T) {
	full := &mockBufferUDPConn{}
	configureUDPConnBuffers(full)
	if full.readSet != 4<<20 || full.writeSet != 4<<20 {
		t.Fatalf("full read/write = %d/%d, want 4MiB/4MiB", full.readSet, full.writeSet)
	}

	capped := &mockBufferUDPConn{maxAccepted: 1 << 20}
	configureUDPConnBuffers(capped)
	if capped.readSet != 1<<20 || capped.writeSet != 1<<20 {
		t.Fatalf("capped read/write = %d/%d, want 1MiB/1MiB", capped.readSet, capped.writeSet)
	}
	if len(capped.readTried) != 3 || capped.readTried[0] != 4<<20 || capped.readTried[1] != 2<<20 || capped.readTried[2] != 1<<20 {
		t.Fatalf("unexpected fallback read attempts: %v", capped.readTried)
	}
}

func TestPunchNetSetOnMappedReplaysExistingMappings(t *testing.T) {
	pn := newPunchNet(nil, nil, false, nil, nil)
	pn.mu.Lock()
	pn.mappings = append(pn.mappings, &natmap.Mapping{
		Method:       natmap.MethodUPnP,
		ExternalIP:   net.IPv4(203, 0, 113, 44),
		ExternalPort: 54321,
		InternalPort: 54321,
	})
	pn.mu.Unlock()

	var replayed []*natmap.Mapping
	pn.setOnMapped(func(m *natmap.Mapping, _ net.IP) {
		replayed = append(replayed, m)
	})
	if len(replayed) != 1 || replayed[0].ExternalPort != 54321 {
		t.Fatalf("replayed = %+v, want 1 mapping with port 54321", replayed)
	}
}

func TestHardNATPuncherObserveConcurrentWithStopDoesNotPanic(t *testing.T) {
	pn := newPunchNet(nil, nil, false, nil, nil)
	for i := 0; i < 40; i++ {
		cfg := PunchConfig{
			InitialDelay:   time.Millisecond,
			PacketInterval: time.Millisecond,
		}
		h := newHardNATPuncher(pn, cfg, NATHint{}, nil)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			h.ObserveRemoteSrflx(net.IPv4(203, 0, 113, 10), 40000+i)
		}()
		go func() {
			defer wg.Done()
			h.Stop()
		}()
		wg.Wait()
	}
}

type stubListenUDPNet struct {
	transport.Net
	listenFn func(network string, locAddr *net.UDPAddr) (transport.UDPConn, error)
}

func (s *stubListenUDPNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	return s.listenFn(network, locAddr)
}

type mockAddrUDPConn struct {
	mockBufferUDPConn
	localAddr net.Addr
}

func (m *mockAddrUDPConn) LocalAddr() net.Addr { return m.localAddr }
func (m *mockAddrUDPConn) Close() error        { return nil }

func TestPunchNetSkipsWrappingMulticastAndBroadcastSockets(t *testing.T) {
	t.Run("multicast_v4_preserves_raw_udpconn", func(t *testing.T) {
		rawConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			t.Fatal(err)
		}
		defer rawConn.Close()

		pn := newPunchNet(&stubListenUDPNet{
			listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
				return rawConn, nil
			},
		}, nil, false, nil, nil)

		got, err := pn.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
		if err != nil {
			t.Fatal(err)
		}
		if _, wrapped := got.(*trackedUDPConn); wrapped {
			t.Fatal("punchNet wrapped IPv4 multicast UDP socket in trackedUDPConn; breaks x/net/ipv4.NewPacketConn")
		}
		if got != rawConn {
			t.Fatalf("expected raw *net.UDPConn to be returned unwrapped")
		}
		if _, ok := got.(syscall.Conn); !ok {
			t.Fatal("returned multicast UDP conn does not implement syscall.Conn")
		}
		if socks := pn.punchSockets(0); len(socks) != 0 {
			t.Fatalf("multicast socket must not be tracked for NAT punching, got %d sockets", len(socks))
		}
	})

	t.Run("multicast_v6_preserves_raw_udpconn", func(t *testing.T) {
		mockConn := &mockAddrUDPConn{localAddr: &net.UDPAddr{IP: net.ParseIP("ff02::fb"), Port: 5353}}
		pn := newPunchNet(&stubListenUDPNet{
			listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
				return mockConn, nil
			},
		}, nil, false, nil, nil)

		got, err := pn.ListenUDP("udp6", &net.UDPAddr{IP: net.ParseIP("ff02::fb"), Port: 5353})
		if err != nil {
			t.Fatal(err)
		}
		if got != mockConn {
			t.Fatal("expected IPv6 multicast UDP conn to be returned unwrapped")
		}
		if len(mockConn.readTried) != 0 || len(mockConn.writeTried) != 0 {
			t.Fatalf("multicast UDP conn should not resize socket buffers: read=%v write=%v", mockConn.readTried, mockConn.writeTried)
		}
	})

	t.Run("multicast_and_broadcast_local_addr_unwrapped", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ip   net.IP
		}{
			{name: "multicast_local_addr", ip: net.IPv4(224, 0, 0, 251)},
			{name: "broadcast_local_addr", ip: net.IPv4bcast},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mockConn := &mockAddrUDPConn{localAddr: &net.UDPAddr{IP: tc.ip, Port: 5353}}
				pn := newPunchNet(&stubListenUDPNet{
					listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
						return mockConn, nil
					},
				}, nil, false, nil, nil)

				got, err := pn.ListenUDP("udp4", nil)
				if err != nil {
					t.Fatal(err)
				}
				if got != mockConn {
					t.Fatalf("expected %s socket to be returned unwrapped", tc.name)
				}
				if socks := pn.punchSockets(0); len(socks) != 0 {
					t.Fatalf("%s socket must not be tracked for NAT punching, got %d", tc.name, len(socks))
				}
			})
		}
	})

	t.Run("broadcast_loc_addr_with_unspecified_local_addr_unwrapped", func(t *testing.T) {
		mockConn := &mockAddrUDPConn{localAddr: &net.UDPAddr{IP: net.IPv4zero, Port: 5353}}
		pn := newPunchNet(&stubListenUDPNet{
			listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
				return mockConn, nil
			},
		}, nil, false, nil, nil)

		got, err := pn.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4bcast, Port: 5353})
		if err != nil {
			t.Fatal(err)
		}
		if got != mockConn {
			t.Fatalf("expected broadcast locAddr socket to be returned unwrapped, got %T", got)
		}
		if len(mockConn.readTried) != 0 || len(mockConn.writeTried) != 0 {
			t.Fatalf("broadcast locAddr should not resize socket buffers: read=%v write=%v", mockConn.readTried, mockConn.writeTried)
		}
		if socks := pn.punchSockets(0); len(socks) != 0 {
			t.Fatalf("broadcast locAddr socket must not be tracked for NAT punching, got %d", len(socks))
		}
	})

	t.Run("unicast_v4_still_tracked_and_buffered", func(t *testing.T) {
		mockConn := &mockAddrUDPConn{localAddr: &net.UDPAddr{IP: net.IPv4(192, 168, 1, 20), Port: 45000}}
		pn := newPunchNet(&stubListenUDPNet{
			listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
				return mockConn, nil
			},
		}, nil, false, nil, nil)

		got, err := pn.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(192, 168, 1, 20), Port: 0})
		if err != nil {
			t.Fatal(err)
		}
		if _, wrapped := got.(*trackedUDPConn); !wrapped {
			t.Fatal("expected unicast IPv4 ICE socket to be wrapped in trackedUDPConn")
		}
		if mockConn.readSet != 4<<20 || mockConn.writeSet != 4<<20 {
			t.Fatalf("unicast read/write buffers = %d/%d, want 4MiB/4MiB", mockConn.readSet, mockConn.writeSet)
		}
		if socks := pn.punchSockets(45000); len(socks) != 1 {
			t.Fatalf("expected unicast socket on port 45000 to be tracked, got %d", len(socks))
		}
	})

	t.Run("bufferedUDPNet_skips_multicast_and_broadcast_buffer_resize", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			locIP   net.IP
			localIP net.IP
		}{
			{name: "multicast", locIP: net.IPv4(224, 0, 0, 251), localIP: net.IPv4(224, 0, 0, 251)},
			{name: "broadcast_with_unspecified_local", locIP: net.IPv4bcast, localIP: net.IPv4zero},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mockConn := &mockAddrUDPConn{localAddr: &net.UDPAddr{IP: tc.localIP, Port: 5353}}
				bn := &bufferedUDPNet{
					Net: &stubListenUDPNet{
						listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
							return mockConn, nil
						},
					},
				}
				got, err := bn.ListenUDP("udp4", &net.UDPAddr{IP: tc.locIP, Port: 5353})
				if err != nil {
					t.Fatal(err)
				}
				if got != mockConn {
					t.Fatal("expected bufferedUDPNet to return underlying conn")
				}
				if len(mockConn.readTried) != 0 || len(mockConn.writeTried) != 0 {
					t.Fatalf("bufferedUDPNet should not resize %s buffers: read=%v write=%v", tc.name, mockConn.readTried, mockConn.writeTried)
				}
			})
		}
	})
}

func TestPunchNetMulticastSocketWorksWithIPv4PacketConn(t *testing.T) {
	rawConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	pn := newPunchNet(&stubListenUDPNet{
		listenFn: func(_ string, _ *net.UDPAddr) (transport.UDPConn, error) {
			return rawConn, nil
		},
	}, nil, false, nil, nil)

	got, err := pn.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	if err != nil {
		_ = rawConn.Close()
		t.Fatal(err)
	}

	pktConn := ipv4.NewPacketConn(got)
	readErrCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 1500)
		_, _, _, rerr := pktConn.ReadFrom(buf)
		readErrCh <- rerr
	}()

	// Verify ReadFrom is genuinely blocked on the socket rather than spinning on errInvalidConn.
	select {
	case rerr := <-readErrCh:
		_ = rawConn.Close()
		t.Fatalf("ipv4.PacketConn.ReadFrom returned immediately instead of blocking: %v", rerr)
	case <-time.After(80 * time.Millisecond):
	}

	if err := pktConn.Close(); err != nil {
		_ = rawConn.Close()
		t.Fatalf("ipv4.PacketConn.Close() failed (wrapped conn breaks x/net/ipv4): %v", err)
	}

	select {
	case rerr := <-readErrCh:
		if !errors.Is(rerr, net.ErrClosed) {
			t.Fatalf("ipv4.PacketConn.ReadFrom after Close = %v, want net.ErrClosed", rerr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ipv4.PacketConn.ReadFrom did not unblock after Close()")
	}
}

func TestPeerDisablesMDNSInP2PAndRelayModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts Options
	}{
		{name: "p2p", opts: Options{P2POnly: true, DisableNATMap: true}},
		{name: "force_relay", opts: Options{ForceRelay: true, DisableNATMap: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseNet, err := stdnet.NewNet()
			if err != nil {
				t.Fatal(err)
			}
			var multicastCalls atomic.Int32
			spyNet := &stubListenUDPNet{
				Net: baseNet,
				listenFn: func(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
					if isMulticastOrBroadcastUDPAddr(locAddr) {
						multicastCalls.Add(1)
					}
					return baseNet.ListenUDP(network, locAddr)
				},
			}
			opts := tc.opts
			opts.Net = spyNet
			peer, err := NewWithOptions(client.ICECredentials{}, opts)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := peer.CreateDataChannel(protocol.DataChannelControl, nil); err != nil {
				_ = peer.Close()
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := peer.CreateOffer(ctx); err != nil {
				_ = peer.Close()
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)

			if calls := multicastCalls.Load(); calls != 0 {
				_ = peer.Close()
				t.Fatalf("Peer(%s) opened %d multicast UDP sockets; want 0 with MulticastDNSModeDisabled", tc.name, calls)
			}
			var openBuf bytes.Buffer
			_ = pprof.Lookup("goroutine").WriteTo(&openBuf, 2)
			openStacks := openBuf.String()
			if strings.Contains(openStacks, "pion/mdns/v2.(*Conn).readLoop") || strings.Contains(openStacks, "pion/mdns/v2.(*Conn).sweepLoop") {
				_ = peer.Close()
				t.Fatalf("Peer(%s) unexpectedly started pion/mdns/v2 goroutines while open", tc.name)
			}

			if err := peer.Close(); err != nil {
				t.Fatalf("peer.Close(): %v", err)
			}
		})
	}
}

func TestPeerCloseDoesNotLeakMDNSReadLoop(t *testing.T) {
	peer, err := NewWithOptions(client.ICECredentials{}, Options{
		P2POnly:       true,
		DisableNATMap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.CreateDataChannel(protocol.DataChannelControl, nil); err != nil {
		_ = peer.Close()
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := peer.CreateOffer(ctx); err != nil {
		_ = peer.Close()
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := peer.Close(); err != nil {
		t.Fatalf("peer.Close(): %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		var buf bytes.Buffer
		_ = pprof.Lookup("goroutine").WriteTo(&buf, 2)
		stacks := buf.String()
		if !strings.Contains(stacks, "pion/mdns/v2.(*Conn).readLoop") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pion/mdns/v2.(*Conn).readLoop goroutine leaked after Peer.Close(); likely spinning on errInvalidConn")
		}
		time.Sleep(25 * time.Millisecond)
	}
}
