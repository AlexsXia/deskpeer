package session

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"
	"syngnat.top/deskpeer/internal/client"
)

func TestPrioritizeICECandidateSDPPromotesGlobalIPv6OverIPv4(t *testing.T) {
	ipv4Host := "candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host"
	ipv6Host := "candidate:2 1 udp 2122194687 240e:3b0:1234::1 50001 typ host"
	ipv4Srflx := "candidate:3 1 udp 1686052607 14.216.58.66 50002 typ srflx raddr 192.168.1.10 rport 50000"
	ipv6Srflx := "candidate:4 1 udp 1685987071 2409:8a00:1::2 50003 typ srflx raddr :: rport 0"
	relay := "candidate:5 1 udp 41885439 23.132.252.108 50004 typ relay"
	tcpHost := "candidate:6 1 tcp 2128609279 240e:3b0:1234::1 50005 typ host tcptype active"
	ipv4TCPHost := "candidate:7 1 tcp 2128609279 192.168.1.10 50006 typ host tcptype active"
	mdnsHost := "candidate:8 1 udp 2122260223 abcdef01-2345-6789-abcd-ef0123456789.local 50007 typ host"

	p4Host := PrioritizeICECandidateSDP(ipv4Host)
	p6Host := PrioritizeICECandidateSDP(ipv6Host)
	p4Srflx := PrioritizeICECandidateSDP(ipv4Srflx)
	p6Srflx := PrioritizeICECandidateSDP(ipv6Srflx)
	p4TCPHost := PrioritizeICECandidateSDP(ipv4TCPHost)

	prioOf := func(cand string) uint32 {
		t.Helper()
		fields := strings.Fields(cand)
		v, err := strconv.ParseUint(fields[3], 10, 32)
		if err != nil {
			t.Fatalf("parse priority %q: %v", cand, err)
		}
		return uint32(v)
	}

	rfcPrflx := iceCandidatePriority(110, 65535, 1)
	if prioOf(p6Host) <= ipv6PunchPrflxPriority {
		t.Fatalf("expected IPv6 host priority (%d) > IPv6 punch prflx (%d)", prioOf(p6Host), ipv6PunchPrflxPriority)
	}
	if ipv6PunchPrflxPriority <= prioOf(p6Srflx) {
		t.Fatalf("expected IPv6 punch prflx (%d) > IPv6 srflx (%d)", ipv6PunchPrflxPriority, prioOf(p6Srflx))
	}
	if prioOf(p6Srflx) <= prioOf(p4Host) {
		t.Fatalf("expected IPv6 srflx priority (%d) > IPv4 host priority (%d)", prioOf(p6Srflx), prioOf(p4Host))
	}
	if prioOf(p4Host) <= rfcPrflx {
		t.Fatalf("expected IPv4 host priority (%d) > RFC 8445 prflx (%d)", prioOf(p4Host), rfcPrflx)
	}
	if prioOf(p4Host) <= prioOf(p4Srflx) {
		t.Fatalf("expected IPv4 host priority (%d) > IPv4 srflx priority (%d)", prioOf(p4Host), prioOf(p4Srflx))
	}
	if prioOf(p4TCPHost) >= prioOf(p4Srflx) {
		t.Fatalf("expected TCP IPv4 host priority (%d) < UDP IPv4 srflx priority (%d)", prioOf(p4TCPHost), prioOf(p4Srflx))
	}
	if got := PrioritizeICECandidateSDP(relay); got != relay {
		t.Fatalf("relay candidate modified: %q", got)
	}
	if got := PrioritizeICECandidateSDP(tcpHost); got != tcpHost {
		t.Fatalf("TCP candidate modified: %q", got)
	}
	if got := PrioritizeICECandidateSDP(mdnsHost); got != mdnsHost {
		t.Fatalf("mDNS .local candidate modified: %q", got)
	}
	if !IsGlobalIPv6CandidateSDP(p6Host) || IsGlobalIPv6CandidateSDP(p4Host) {
		t.Fatal("IsGlobalIPv6CandidateSDP mismatch")
	}

	list := []webrtc.ICECandidateInit{
		{Candidate: p4Host},
		{Candidate: p6Host},
		{Candidate: relay},
		{Candidate: p6Srflx},
	}
	SortICECandidatesIPv6First(list)
	if !IsGlobalIPv6CandidateSDP(list[0].Candidate) || !IsGlobalIPv6CandidateSDP(list[1].Candidate) {
		t.Fatalf("SortICECandidatesIPv6First did not place global IPv6 first: %+v", list)
	}
}

type simDualStackSwitch struct {
	mu          sync.Mutex
	blockIPv4   bool
	ipv6SPI     bool
	nextPortA   int
	nextPortB   int
	sockets4A   map[int]*simDualConn
	sockets4B   map[int]*simDualConn
	sockets6A   map[int]*simDualConn
	sockets6B   map[int]*simDualConn
	spiAllowedA map[string]bool
	spiAllowedB map[string]bool
	ip4A        net.IP
	ip4B        net.IP
	ip6A        net.IP
	ip6B        net.IP
}

func newSimDualStackSwitch(blockIPv4, ipv6SPI bool) *simDualStackSwitch {
	return &simDualStackSwitch{
		blockIPv4:   blockIPv4,
		ipv6SPI:     ipv6SPI,
		nextPortA:   31000,
		nextPortB:   41000,
		sockets4A:   make(map[int]*simDualConn),
		sockets4B:   make(map[int]*simDualConn),
		sockets6A:   make(map[int]*simDualConn),
		sockets6B:   make(map[int]*simDualConn),
		spiAllowedA: make(map[string]bool),
		spiAllowedB: make(map[string]bool),
		ip4A:        net.IPv4(198, 51, 100, 10).To4(),
		ip4B:        net.IPv4(203, 0, 113, 20).To4(),
		ip6A:        net.ParseIP("240e:3b0:100::1").To16(),
		ip6B:        net.ParseIP("2409:8a00:200::2").To16(),
	}
}

func (s *simDualStackSwitch) bind(peerA, isV6 bool) *simDualConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	var port int
	var ip net.IP
	if peerA {
		s.nextPortA++
		port = s.nextPortA
		if isV6 {
			ip = append(net.IP(nil), s.ip6A...)
		} else {
			ip = append(net.IP(nil), s.ip4A...)
		}
	} else {
		s.nextPortB++
		port = s.nextPortB
		if isV6 {
			ip = append(net.IP(nil), s.ip6B...)
		} else {
			ip = append(net.IP(nil), s.ip4B...)
		}
	}
	c := &simDualConn{
		sw:     s,
		peerA:  peerA,
		isV6:   isV6,
		local:  &net.UDPAddr{IP: ip, Port: port},
		rx:     make(chan simPacket, 256),
		notify: make(chan struct{}, 1),
		closed: make(chan struct{}),
	}
	if peerA {
		if isV6 {
			s.sockets6A[port] = c
		} else {
			s.sockets4A[port] = c
		}
	} else {
		if isV6 {
			s.sockets6B[port] = c
		} else {
			s.sockets4B[port] = c
		}
	}
	return c
}

func (s *simDualStackSwitch) send(fromA, isV6 bool, fromPort int, pkt []byte, dst *net.UDPAddr) {
	if dst == nil || dst.IP == nil {
		return
	}
	pktCopy := append([]byte(nil), pkt...)
	s.mu.Lock()
	if !isV6 {
		if s.blockIPv4 {
			s.mu.Unlock()
			return
		}
		var target *simDualConn
		var srcIP net.IP
		if fromA && dst.IP.Equal(s.ip4B) {
			target = s.sockets4B[dst.Port]
			srcIP = s.ip4A
		} else if !fromA && dst.IP.Equal(s.ip4A) {
			target = s.sockets4A[dst.Port]
			srcIP = s.ip4B
		}
		s.mu.Unlock()
		if target != nil {
			target.deliver(pktCopy, &net.UDPAddr{IP: append(net.IP(nil), srcIP...), Port: fromPort})
		}
		return
	}

	dst16 := dst.IP.To16()
	if dst16 == nil {
		s.mu.Unlock()
		return
	}
	if fromA && dst16.Equal(s.ip6B) {
		rule := strconv.Itoa(fromPort) + "|" + s.ip6B.String() + ":" + strconv.Itoa(dst.Port)
		s.spiAllowedA[rule] = true
		reverseRule := strconv.Itoa(dst.Port) + "|" + s.ip6A.String() + ":" + strconv.Itoa(fromPort)
		if s.ipv6SPI && !s.spiAllowedB[reverseRule] {
			s.mu.Unlock()
			return
		}
		target := s.sockets6B[dst.Port]
		s.mu.Unlock()
		if target != nil {
			target.deliver(pktCopy, &net.UDPAddr{IP: append(net.IP(nil), s.ip6A...), Port: fromPort})
		}
		return
	}
	if !fromA && dst16.Equal(s.ip6A) {
		rule := strconv.Itoa(fromPort) + "|" + s.ip6A.String() + ":" + strconv.Itoa(dst.Port)
		s.spiAllowedB[rule] = true
		reverseRule := strconv.Itoa(dst.Port) + "|" + s.ip6B.String() + ":" + strconv.Itoa(fromPort)
		if s.ipv6SPI && !s.spiAllowedA[reverseRule] {
			s.mu.Unlock()
			return
		}
		target := s.sockets6A[dst.Port]
		s.mu.Unlock()
		if target != nil {
			target.deliver(pktCopy, &net.UDPAddr{IP: append(net.IP(nil), s.ip6B...), Port: fromPort})
		}
		return
	}
	s.mu.Unlock()
}

type simDualConn struct {
	sw        *simDualStackSwitch
	peerA     bool
	isV6      bool
	local     *net.UDPAddr
	rx        chan simPacket
	notify    chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
	closedAt  atomic.Bool
	dlMu      sync.Mutex
	readDL    time.Time
}

func (c *simDualConn) deliver(pkt []byte, src *net.UDPAddr) {
	if c.closedAt.Load() {
		return
	}
	select {
	case c.rx <- simPacket{data: pkt, from: src}:
	default:
	}
}

func (c *simDualConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	for {
		c.dlMu.Lock()
		dl := c.readDL
		c.dlMu.Unlock()
		var timer *time.Timer
		var ch <-chan time.Time
		if !dl.IsZero() {
			wait := time.Until(dl)
			if wait <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(wait)
			ch = timer.C
		}
		select {
		case <-c.closed:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, net.ErrClosed
		case <-c.notify:
			if timer != nil {
				timer.Stop()
			}
		case <-ch:
			return 0, nil, os.ErrDeadlineExceeded
		case pkt := <-c.rx:
			if timer != nil {
				timer.Stop()
			}
			n := copy(b, pkt.data)
			return n, pkt.from, nil
		}
	}
}

func (c *simDualConn) ReadFrom(b []byte) (int, net.Addr, error) { return c.ReadFromUDP(b) }
func (c *simDualConn) Read(b []byte) (int, error) {
	n, _, err := c.ReadFromUDP(b)
	return n, err
}
func (c *simDualConn) ReadMsgUDP(b, _ []byte) (int, int, int, *net.UDPAddr, error) {
	n, addr, err := c.ReadFromUDP(b)
	return n, 0, 0, addr, err
}
func (c *simDualConn) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	if c.closedAt.Load() {
		return 0, net.ErrClosed
	}
	c.sw.send(c.peerA, c.isV6, c.local.Port, b, addr)
	return len(b), nil
}
func (c *simDualConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	ua, _ := addr.(*net.UDPAddr)
	return c.WriteToUDP(b, ua)
}
func (c *simDualConn) Write([]byte) (int, error) { return 0, errors.New("unconnected") }
func (c *simDualConn) WriteMsgUDP(b, _ []byte, addr *net.UDPAddr) (int, int, error) {
	n, err := c.WriteToUDP(b, addr)
	return n, 0, err
}
func (c *simDualConn) Close() error {
	c.closeOnce.Do(func() {
		c.closedAt.Store(true)
		close(c.closed)
	})
	return nil
}
func (c *simDualConn) LocalAddr() net.Addr  { return c.local }
func (c *simDualConn) RemoteAddr() net.Addr { return nil }
func (c *simDualConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}
func (c *simDualConn) SetReadDeadline(t time.Time) error {
	c.dlMu.Lock()
	c.readDL = t
	c.dlMu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
	return nil
}
func (c *simDualConn) SetWriteDeadline(time.Time) error { return nil }
func (c *simDualConn) SetReadBuffer(int) error          { return nil }
func (c *simDualConn) SetWriteBuffer(int) error         { return nil }

type simDualNet struct {
	sw    *simDualStackSwitch
	peerA bool
}

func (n *simDualNet) Interfaces() ([]*transport.Interface, error) {
	ip4 := n.sw.ip4B
	ip6 := n.sw.ip6B
	if n.peerA {
		ip4 = n.sw.ip4A
		ip6 = n.sw.ip6A
	}
	ifc := transport.NewInterface(net.Interface{
		Index: 1,
		MTU:   1500,
		Name:  "eth0",
		Flags: net.FlagUp | net.FlagBroadcast | net.FlagMulticast,
	})
	ifc.AddAddress(&net.IPNet{IP: append(net.IP(nil), ip4...), Mask: net.CIDRMask(24, 32)})
	ifc.AddAddress(&net.IPNet{IP: append(net.IP(nil), ip6...), Mask: net.CIDRMask(64, 128)})
	return []*transport.Interface{ifc}, nil
}

func (n *simDualNet) InterfaceByIndex(idx int) (*transport.Interface, error) {
	ifaces, _ := n.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Index == idx {
			return ifc, nil
		}
	}
	return nil, errors.New("not found")
}

func (n *simDualNet) InterfaceByName(name string) (*transport.Interface, error) {
	ifaces, _ := n.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Name == name {
			return ifc, nil
		}
	}
	return nil, errors.New("not found")
}

func (n *simDualNet) ListenUDP(_ string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	isV6 := locAddr != nil && locAddr.IP != nil && locAddr.IP.To4() == nil
	return n.sw.bind(n.peerA, isV6), nil
}

func (n *simDualNet) ResolveUDPAddr(_ string, address string) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return nil, errors.New("bad ip")
	}
	return &net.UDPAddr{IP: ip, Port: port}, nil
}

func (n *simDualNet) ListenPacket(string, string) (net.PacketConn, error) {
	return nil, errors.New("no")
}
func (n *simDualNet) ListenTCP(string, *net.TCPAddr) (transport.TCPListener, error) {
	return nil, errors.New("no")
}
func (n *simDualNet) Dial(string, string) (net.Conn, error) { return nil, errors.New("no") }
func (n *simDualNet) DialTCP(string, *net.TCPAddr, *net.TCPAddr) (transport.TCPConn, error) {
	return nil, errors.New("no")
}
func (n *simDualNet) DialUDP(string, *net.UDPAddr, *net.UDPAddr) (transport.UDPConn, error) {
	return nil, errors.New("no")
}
func (n *simDualNet) CreateDialer(*net.Dialer) transport.Dialer { return nil }
func (n *simDualNet) CreateListenConfig(*net.ListenConfig) transport.ListenConfig {
	return nil
}
func (n *simDualNet) ResolveIPAddr(_ string, address string) (*net.IPAddr, error) {
	ip := net.ParseIP(strings.Trim(address, "[]"))
	if ip == nil {
		return nil, errors.New("unknown host")
	}
	return &net.IPAddr{IP: ip}, nil
}
func (n *simDualNet) ResolveTCPAddr(string, string) (*net.TCPAddr, error) {
	return nil, errors.New("tcp disabled")
}

func runDualStackTestPair(t *testing.T, blockIPv4, ipv6SPI bool) (localIP, remoteIP string) {
	t.Helper()
	sw := newSimDualStackSwitch(blockIPv4, ipv6SPI)
	peerA, err := NewWithOptions(client.ICECredentials{}, Options{
		P2POnly:       true,
		Net:           &simDualNet{sw: sw, peerA: true},
		DisableNATMap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peerA.Close()

	peerB, err := NewWithOptions(client.ICECredentials{}, Options{
		P2POnly:       true,
		Net:           &simDualNet{sw: sw, peerA: false},
		DisableNATMap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peerB.Close()

	chA, err := peerA.OpenChannels()
	if err != nil {
		t.Fatal(err)
	}
	chBOpen := make(chan struct{})
	peerB.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() == chA.Control.Label() {
			dc.OnOpen(func() { close(chBOpen) })
		}
	})

	connectedA := make(chan struct{})
	var connOnce sync.Once
	peerA.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			connOnce.Do(func() { close(connectedA) })
		}
	})

	candsA := make(chan webrtc.ICECandidateInit, 32)
	candsB := make(chan webrtc.ICECandidateInit, 32)
	peerA.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil {
			candsA <- PrioritizeICECandidateInit(c.ToJSON())
		}
	})
	peerB.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil {
			candsB <- PrioritizeICECandidateInit(c.ToJSON())
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	offer, err := peerA.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := peerB.AcceptOffer(ctx, offer)
	if err != nil {
		t.Fatal(err)
	}
	if err := peerA.SetAnswer(answer); err != nil {
		t.Fatal(err)
	}

	waitForICECandidateCount(t, ctx, candsA, 2)
	waitForICECandidateCount(t, ctx, candsB, 2)
	listA := drainICECandidates(candsA)
	listB := drainICECandidates(candsB)
	SortICECandidatesIPv6First(listA)
	SortICECandidatesIPv6First(listB)
	go pumpCandidates(ctx, candidateChannel(listA), peerB.AddICECandidate)
	go pumpCandidates(ctx, candidateChannel(listB), peerA.AddICECandidate)

	select {
	case <-connectedA:
	case <-ctx.Done():
		t.Fatalf("dual-stack connection (blockIPv4=%v ipv6SPI=%v) timed out", blockIPv4, ipv6SPI)
	}
	select {
	case <-chBOpen:
	case <-ctx.Done():
		t.Fatal("control channel did not open")
	}

	pair, err := peerA.SelectedCandidatePair()
	if err != nil || pair == nil || pair.Local == nil || pair.Remote == nil {
		t.Fatalf("SelectedCandidatePair = (%v, %v)", pair, err)
	}
	return pair.Local.Address, pair.Remote.Address
}

func waitForICECandidateCount(t *testing.T, ctx context.Context, ch <-chan webrtc.ICECandidateInit, want int) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for len(ch) < want {
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %d ICE candidates; buffered=%d", want, len(ch))
		case <-ticker.C:
		}
	}
}

func drainICECandidates(ch <-chan webrtc.ICECandidateInit) []webrtc.ICECandidateInit {
	var out []webrtc.ICECandidateInit
	for {
		select {
		case cand := <-ch:
			out = append(out, cand)
		default:
			return out
		}
	}
}

func candidateChannel(cands []webrtc.ICECandidateInit) <-chan webrtc.ICECandidateInit {
	ch := make(chan webrtc.ICECandidateInit, len(cands))
	for _, cand := range cands {
		ch <- cand
	}
	close(ch)
	return ch
}
func TestPeerIPv6DirectPrioritizedAndPunchesSPIFirewall(t *testing.T) {
	t.Run("dual_stack_prefers_ipv6_over_ipv4", func(t *testing.T) {
		localAddr, remoteAddr := runDualStackTestPair(t, false, false)
		if !strings.Contains(localAddr, ":") || !strings.Contains(remoteAddr, ":") {
			t.Fatalf("expected IPv6 pair to be selected over IPv4, got %s <-> %s", localAddr, remoteAddr)
		}
	})

	t.Run("ipv4_blocked_ipv6_spi_firewall_connects", func(t *testing.T) {
		localAddr, remoteAddr := runDualStackTestPair(t, true, true)
		if !strings.Contains(localAddr, ":") || !strings.Contains(remoteAddr, ":") {
			t.Fatalf("expected IPv6 pair through SPI firewall, got %s <-> %s", localAddr, remoteAddr)
		}
	})
}

func TestSanitizeAndPrioritizeSDPPreservesLineEndingsAndFiltersCandidates(t *testing.T) {
	for _, tc := range []struct {
		name string
		eol  string
	}{
		{name: "crlf", eol: "\r\n"},
		{name: "lf", eol: "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := []string{
				"v=0",
				"a=fingerprint:sha-256 AA:BB:CC",
				"a=candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host",
				"a=candidate:2 1 udp 2122194687 240e:3b0:1234::1 50001 typ host",
				"a=candidate:3 1 udp 2122260223 fe80::1%en0 50002 typ host",
				"a=candidate:4 1 udp 2122260223 fd00::1 50003 typ host",
				"a=candidate:5 1 udp 2122260223 ::ffff:192.168.1.10 50004 typ host",
				"a=candidate:6 1 udp 2122260223 2001:db8::1 50005 typ host",
				"a=candidate:7 1 udp 41885439 23.132.252.108 50006 typ relay",
				"a=candidate:8 1 tcp 2128609279 192.168.1.10 50007 typ host tcptype active",
				"a=end-of-candidates",
			}
			raw := strings.Join(lines, tc.eol) + tc.eol
			sanitized, kept := SanitizeAndPrioritizeSDP(raw, true, false)

			if tc.eol == "\n" && strings.Contains(sanitized, "\r\n") {
				t.Fatalf("LF input unexpectedly gained CRLF: %q", sanitized)
			}
			if tc.eol == "\r\n" && strings.Contains(strings.ReplaceAll(sanitized, "\r\n", ""), "\n") {
				t.Fatalf("CRLF input unexpectedly gained bare LF: %q", sanitized)
			}
			if !strings.Contains(sanitized, "a=fingerprint:sha-256 AA:BB:CC"+tc.eol) {
				t.Fatalf("fingerprint line altered: %q", sanitized)
			}
			for _, forbidden := range []string{"fe80::1%en0", "fd00::1", "::ffff:192.168.1.10", "2001:db8::1", "typ relay"} {
				if strings.Contains(sanitized, forbidden) {
					t.Fatalf("sanitized SDP kept disallowed candidate %q:\n%s", forbidden, sanitized)
				}
			}
			if len(kept) != 3 {
				t.Fatalf("kept candidates len = %d (%v), want 3", len(kept), kept)
			}
			v4Prio, _ := strconv.ParseUint(strings.Fields(kept[0])[3], 10, 32)
			v6Prio, _ := strconv.ParseUint(strings.Fields(kept[1])[3], 10, 32)
			tcp4Prio, _ := strconv.ParseUint(strings.Fields(kept[2])[3], 10, 32)
			if v6Prio <= v4Prio || tcp4Prio >= v4Prio {
				t.Fatalf("unexpected shaped priorities v6=%d v4=%d tcp4=%d", v6Prio, v4Prio, tcp4Prio)
			}

			relaySanitized, relayKept := SanitizeAndPrioritizeSDP(raw, false, true)
			if len(relayKept) != 1 || !strings.Contains(relayKept[0], "typ relay") {
				t.Fatalf("relayOnly kept = %v, want only relay", relayKept)
			}
			if strings.Contains(relaySanitized, "192.168.1.10") || strings.Contains(relaySanitized, "240e:3b0:1234::1") {
				t.Fatalf("relayOnly SDP retained direct candidates:\n%s", relaySanitized)
			}
		})
	}
}

func TestPeerEmbeddedSDPCandidatesTriggerPunchAndFilterDisallowed(t *testing.T) {
	sw := newSimDualStackSwitch(false, false)
	peerA, err := NewWithOptions(client.ICECredentials{}, Options{
		P2POnly:       true,
		Net:           &simDualNet{sw: sw, peerA: true},
		DisableNATMap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peerA.Close()

	peerB, err := NewWithOptions(client.ICECredentials{}, Options{
		P2POnly:       true,
		Net:           &simDualNet{sw: sw, peerA: false},
		DisableNATMap: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peerB.Close()

	if _, err := peerA.OpenChannels(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offer, err := peerA.CreateOffer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Inject embedded candidates (global IPv6 host + public IPv4 srflx + disallowed ULA & relay).
	embedded := strings.Join([]string{
		"a=candidate:emb1 1 udp 2122194687 240e:3b0:100::1 31001 typ host",
		"a=candidate:emb2 1 udp 1686052607 198.51.100.10 31002 typ srflx raddr 192.168.1.10 rport 31002",
		"a=candidate:emb3 1 udp 2122260223 fd12:3456::1 31003 typ host",
		"a=candidate:emb4 1 udp 41885439 23.132.252.108 31004 typ relay",
	}, "\r\n") + "\r\n"
	offer.SDP += embedded

	if err := peerB.SetRemoteOffer(offer); err != nil {
		t.Fatal(err)
	}
	peerB.puncher.mu.Lock()
	_, sawV6 := peerB.puncher.seenIPv6Targets["[240e:3b0:100::1]:31001"]
	_, sawV4 := peerB.puncher.seenTargets["198.51.100.10:31002"]
	peerB.puncher.mu.Unlock()
	if !sawV6 {
		t.Fatal("SetRemoteOffer did not feed embedded global IPv6 candidate into puncher.ObserveRemoteIPv6")
	}
	if !sawV4 {
		t.Fatal("SetRemoteOffer did not feed embedded IPv4 srflx candidate into puncher.ObserveRemoteSrflx")
	}
}

func TestRecordLocalICECandidateForPunchIgnoresIPv6Srflx(t *testing.T) {
	pn := newPunchNet(nil, nil, false, nil, nil)
	puncher := newHardNATPuncher(pn, PunchConfig{}, NATHint{}, nil)
	defer puncher.Stop()

	p := &Peer{puncher: puncher}
	p.recordLocalICECandidateForPunch(&webrtc.ICECandidate{
		Typ:         webrtc.ICECandidateTypeSrflx,
		Address:     "2409:8a00:1::5",
		Port:        50001,
		RelatedPort: 51001,
	})
	p.recordLocalICECandidateForPunch(&webrtc.ICECandidate{
		Typ:         webrtc.ICECandidateTypeSrflx,
		Address:     "::ffff:14.216.58.66",
		Port:        50002,
		RelatedPort: 51002,
	})
	puncher.mu.Lock()
	gotAfterV6 := puncher.localSrflxPort
	portsAfterV6 := len(puncher.localSrflxPorts)
	puncher.mu.Unlock()
	if gotAfterV6 != 0 || portsAfterV6 != 0 {
		t.Fatalf("IPv6/mapped srflx poisoned localSrflxPort=%d ports=%d", gotAfterV6, portsAfterV6)
	}

	p.recordLocalICECandidateForPunch(&webrtc.ICECandidate{
		Typ:         webrtc.ICECandidateTypeSrflx,
		Address:     "14.216.58.66",
		Port:        50003,
		RelatedPort: 52000,
	})
	puncher.mu.Lock()
	gotAfterV4 := puncher.localSrflxPort
	_, hasV4Port := puncher.localSrflxPorts[52000]
	puncher.mu.Unlock()
	if gotAfterV4 != 52000 || !hasV4Port {
		t.Fatalf("IPv4 srflx not recorded: port=%d has=%v", gotAfterV4, hasV4Port)
	}
}

func TestReorderInterfacesIPv6FirstAndPunchNetNilGuards(t *testing.T) {
	ifcV4Only := transport.NewInterface(net.Interface{Index: 1, Name: "eth0", Flags: net.FlagUp})
	ifcV4Only.AddAddress(&net.IPNet{IP: net.IPv4(192, 168, 1, 10), Mask: net.CIDRMask(24, 32)})

	ifcDual := transport.NewInterface(net.Interface{Index: 2, Name: "wlan0", Flags: net.FlagUp})
	ifcDual.AddAddress(&net.IPNet{IP: net.IPv4(192, 168, 1, 11), Mask: net.CIDRMask(24, 32)})
	ifcDual.AddAddress(&net.IPNet{IP: net.ParseIP("240e:3b0:1234::2"), Mask: net.CIDRMask(64, 128)})

	ifcULAOnly := transport.NewInterface(net.Interface{Index: 3, Name: "eth1", Flags: net.FlagUp})
	ifcULAOnly.AddAddress(&net.IPNet{IP: net.ParseIP("fd00::1"), Mask: net.CIDRMask(64, 128)})

	ordered := reorderInterfacesIPv6First([]*transport.Interface{ifcV4Only, ifcULAOnly, ifcDual})
	if len(ordered) != 3 || ordered[0].Name != "wlan0" || ordered[1].Name != "eth0" || ordered[2].Name != "eth1" {
		t.Fatalf("unexpected interface order: %v %v %v", ordered[0].Name, ordered[1].Name, ordered[2].Name)
	}
	addrs, err := ordered[0].Addrs()
	if err != nil || len(addrs) != 2 || !isGlobalUnicastIPv6(addrIP(addrs[0])) {
		t.Fatalf("expected global IPv6 address first inside wlan0, got %v (err=%v)", addrs, err)
	}

	var nilNet *punchNet
	if _, err := nilNet.Interfaces(); err == nil {
		t.Fatal("nil punchNet.Interfaces() expected error")
	}
	emptyNet := &punchNet{}
	if _, err := emptyNet.Interfaces(); err == nil {
		t.Fatal("empty punchNet.Interfaces() expected error")
	}
	if _, err := emptyNet.InterfaceByIndex(1); err == nil {
		t.Fatal("empty punchNet.InterfaceByIndex() expected error")
	}
	if _, err := emptyNet.InterfaceByName("eth0"); err == nil {
		t.Fatal("empty punchNet.InterfaceByName() expected error")
	}
}

func TestHardNATPuncherStableTieBreakerSwallows487AndEarlyExitIPv6(t *testing.T) {
	pn := newPunchNet(nil, nil, false, nil, nil)
	h := newHardNATPuncher(pn, PunchConfig{}, NATHint{}, nil)
	defer h.Stop()

	if h.tieBreaker == 0 {
		t.Fatal("expected non-zero puncher tieBreaker")
	}
	pkt1, _, ok1 := buildSTUNPunchPacketWithOptions("loc", "rem", "secret1234567890", true, ipv6PunchPrflxPriority, h.tieBreaker)
	pkt2, _, ok2 := buildSTUNPunchPacketWithOptions("loc", "rem", "secret1234567890", true, ipv6PunchPrflxPriority, h.tieBreaker)
	if !ok1 || !ok2 {
		t.Fatal("buildSTUNPunchPacketWithOptions failed")
	}
	extractTieBreaker := func(raw []byte) uint64 {
		t.Helper()
		var msg stun.Message
		msg.Raw = raw
		if err := msg.Decode(); err != nil {
			t.Fatal(err)
		}
		v, err := msg.Get(stun.AttrICEControlling)
		if err != nil || len(v) != 8 {
			t.Fatalf("missing ICE-CONTROLLING: %v", err)
		}
		return binary.BigEndian.Uint64(v)
	}
	if tb1, tb2 := extractTieBreaker(pkt1), extractTieBreaker(pkt2); tb1 != h.tieBreaker || tb2 != h.tieBreaker {
		t.Fatalf("tieBreaker not stable: pkt1=%d pkt2=%d want=%d", tb1, tb2, h.tieBreaker)
	}

	// Verify 0x0111 (487 Role Conflict) matching pendingTx is swallowed without calling onDiscover,
	// while unmatched 0x0111 passes through.
	var discovered atomic.Int32
	h.SetOnDiscover(func(net.IP, int) { discovered.Add(1) })
	var knownTx [12]byte
	copy(knownTx[:], []byte("123456789012"))
	h.recordTxID(knownTx)

	errPkt := make([]byte, 20)
	binary.BigEndian.PutUint16(errPkt[0:2], stunBindingError)
	binary.BigEndian.PutUint32(errPkt[4:8], stunMagicCookie)
	copy(errPkt[8:20], knownTx[:])
	src := &net.UDPAddr{IP: net.IPv4(198, 51, 100, 10), Port: 50000}
	if !h.handleInboundPacket(errPkt, src) {
		t.Fatal("expected matching 0x0111 error response to be swallowed")
	}
	if h.handleInboundPacket(errPkt, src) {
		t.Fatal("expected already-consumed/unmatched 0x0111 error response to pass through")
	}
	if discovered.Load() != 0 {
		t.Fatalf("0x0111 error response unexpectedly triggered onDiscover %d times", discovered.Load())
	}

	// Verify runIPv6Target exits early when there are no local IPv6 sockets.
	h.SetLocalICECredentials("loc", "locpwd")
	h.SetRemoteICECredentials("rem", "rempwd")
	start := time.Now()
	h.ObserveRemoteIPv6(net.ParseIP("240e:3b0:1234::9"), 55555)
	h.wg.Wait()
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Fatalf("runIPv6Target with no IPv6 sockets took %s, expected early exit after ~120ms", elapsed)
	}
}
