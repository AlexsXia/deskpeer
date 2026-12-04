package session

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

	p4Host := PrioritizeICECandidateSDP(ipv4Host)
	p6Host := PrioritizeICECandidateSDP(ipv6Host)
	p4Srflx := PrioritizeICECandidateSDP(ipv4Srflx)
	p6Srflx := PrioritizeICECandidateSDP(ipv6Srflx)

	prioOf := func(cand string) uint32 {
		t.Helper()
		fields := strings.Fields(cand)
		v, err := strconv.ParseUint(fields[3], 10, 32)
		if err != nil {
			t.Fatalf("parse priority %q: %v", cand, err)
		}
		return uint32(v)
	}

	if prioOf(p6Host) <= prioOf(p4Host) {
		t.Fatalf("expected IPv6 host priority (%d) > IPv4 host priority (%d)", prioOf(p6Host), prioOf(p4Host))
	}
	if prioOf(p6Srflx) <= prioOf(p4Srflx) {
		t.Fatalf("expected IPv6 srflx priority (%d) > IPv4 srflx priority (%d)", prioOf(p6Srflx), prioOf(p4Srflx))
	}
	if got := PrioritizeICECandidateSDP(relay); got != relay {
		t.Fatalf("relay candidate modified: %q", got)
	}
	if got := PrioritizeICECandidateSDP(tcpHost); got != tcpHost {
		t.Fatalf("TCP candidate modified: %q", got)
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
func (c *simDualConn) SetReadBuffer(int) error           { return nil }
func (c *simDualConn) SetWriteBuffer(int) error          { return nil }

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

func (n *simDualNet) ListenPacket(string, string) (net.PacketConn, error) { return nil, errors.New("no") }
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

	go pumpCandidates(ctx, candsA, peerB.AddICECandidate)
	go pumpCandidates(ctx, candsB, peerA.AddICECandidate)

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
