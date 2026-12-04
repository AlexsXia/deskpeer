package session

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/natmap"
	"syngnat.top/deskpeer/internal/protocol"
)

const (
	punchPayloadTag      = "DPNP"
	punchPrflxPriority   = uint32((110 << 24) | (65535 << 8) | 255)
	stunBindingSuccess   = uint16(0x0101)
	stunBindingError     = uint16(0x0111)
	stunMagicCookie      = uint32(0x2112A442)
	maxPunchPendingTx      = 4096
	maxPunchDiscovered     = 4
	maxPunchTargets        = 6
	maxPunchTargetsPerIP   = 2
	maxLocalSrflxPublicIPs = 4
	maxNATMappingsPerNet   = 4
)

// PunchConfig controls timing for multi-wave hard-NAT UDP hole punching.
type PunchConfig struct {
	InitialDelay    time.Duration
	Wave2Delay      time.Duration
	Wave3Delay      time.Duration
	Wave4Delay      time.Duration
	Wave5Delay      time.Duration
	Wave6Delay      time.Duration
	PacketInterval  time.Duration
	BirthdaySockets int
	RandIntN        func(int) int
}

func defaultPunchConfig() PunchConfig {
	return PunchConfig{
		InitialDelay:   250 * time.Millisecond,
		Wave2Delay:     1000 * time.Millisecond,
		Wave3Delay:     2000 * time.Millisecond,
		Wave4Delay:     3500 * time.Millisecond,
		Wave5Delay:     5500 * time.Millisecond,
		Wave6Delay:     8000 * time.Millisecond,
		PacketInterval: 5 * time.Millisecond,
	}
}

func (c PunchConfig) withDefaults() PunchConfig {
	d := defaultPunchConfig()
	if c.InitialDelay <= 0 {
		c.InitialDelay = d.InitialDelay
	}
	if c.Wave2Delay <= 0 {
		c.Wave2Delay = d.Wave2Delay
	}
	if c.Wave3Delay <= 0 {
		c.Wave3Delay = d.Wave3Delay
	}
	if c.Wave4Delay <= 0 {
		c.Wave4Delay = d.Wave4Delay
	}
	if c.Wave5Delay <= 0 {
		c.Wave5Delay = d.Wave5Delay
		if c.Wave4Delay > d.Wave4Delay {
			c.Wave5Delay = c.Wave4Delay + (d.Wave5Delay - d.Wave4Delay)
		}
	}
	if c.Wave6Delay <= 0 {
		c.Wave6Delay = d.Wave6Delay
		if c.Wave5Delay > d.Wave5Delay {
			c.Wave6Delay = c.Wave5Delay + (d.Wave6Delay - d.Wave5Delay)
		}
	}
	if c.PacketInterval <= 0 {
		c.PacketInterval = d.PacketInterval
	}
	return c
}

type trackedUDPConn struct {
	transport.UDPConn
	net     *punchNet
	port    int
	ip      net.IP
	onClose func(*trackedUDPConn)
	once    sync.Once

	bridge           atomic.Pointer[bridgedRoute]
	bridgeMu         sync.Mutex
	bridgeRx         chan bridgedPacket
	bridgeReady      atomic.Bool
	origPumpOnce     sync.Once
	activeDirect     atomic.Int32
	closed           atomic.Bool
	closedCh         chan struct{}
	deadlineNotify   chan struct{}
	userReadDeadline time.Time
}

func (c *trackedUDPConn) readDirectUDP(b []byte) (int, *net.UDPAddr, error) {
	for {
		if c.bridgeReady.Load() {
			return c.readBridged(b)
		}
		c.activeDirect.Add(1)
		if c.bridgeReady.Load() {
			c.activeDirect.Add(-1)
			return c.readBridged(b)
		}
		n, addr, err := c.UDPConn.ReadFromUDP(b)
		c.activeDirect.Add(-1)
		if err != nil {
			if !c.closed.Load() && c.bridgeReady.Load() && isTimeoutErr(err) {
				return c.readBridged(b)
			}
			return n, addr, err
		}
		if c.net != nil && c.net.handleInboundPacket(b[:n], addr) {
			continue
		}
		return n, addr, nil
	}
}

func (c *trackedUDPConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, addr, err := c.readDirectUDP(b)
	if addr == nil {
		return n, nil, err
	}
	return n, addr, err
}

func (c *trackedUDPConn) ReadFromUDP(b []byte) (int, *net.UDPAddr, error) {
	return c.readDirectUDP(b)
}

func (c *trackedUDPConn) ReadMsgUDP(b, oob []byte) (n, oobn, flags int, addr *net.UDPAddr, err error) {
	if c.bridgeReady.Load() {
		n, addr, err = c.readBridged(b)
		return n, 0, 0, addr, err
	}
	n, addr, err = c.readDirectUDP(b)
	return n, 0, 0, addr, err
}

func (c *trackedUDPConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if route := c.bridge.Load(); route != nil && route.matchesAddr(addr) {
		return route.conn.WriteTo(p, addr)
	}
	return c.UDPConn.WriteTo(p, addr)
}

func (c *trackedUDPConn) WriteToUDP(b []byte, addr *net.UDPAddr) (int, error) {
	if route := c.bridge.Load(); route != nil && route.matchesUDPAddr(addr) {
		return route.conn.WriteToUDP(b, addr)
	}
	return c.UDPConn.WriteToUDP(b, addr)
}

func (c *trackedUDPConn) WriteMsgUDP(b, oob []byte, addr *net.UDPAddr) (int, int, error) {
	if route := c.bridge.Load(); route != nil && route.matchesUDPAddr(addr) {
		return route.conn.WriteMsgUDP(b, oob, addr)
	}
	return c.UDPConn.WriteMsgUDP(b, oob, addr)
}

func (c *trackedUDPConn) notifyDeadlineChange() {
	if c == nil || c.deadlineNotify == nil {
		return
	}
	select {
	case c.deadlineNotify <- struct{}{}:
	default:
	}
}

func (c *trackedUDPConn) SetReadDeadline(t time.Time) error {
	c.bridgeMu.Lock()
	c.userReadDeadline = t
	bridged := c.bridgeReady.Load()
	c.bridgeMu.Unlock()
	if !bridged {
		return c.UDPConn.SetReadDeadline(t)
	}
	c.notifyDeadlineChange()
	return nil
}

func (c *trackedUDPConn) SetWriteDeadline(t time.Time) error {
	if route := c.bridge.Load(); route != nil && route.conn != nil {
		return route.conn.SetWriteDeadline(t)
	}
	return c.UDPConn.SetWriteDeadline(t)
}

func (c *trackedUDPConn) SetDeadline(t time.Time) error {
	c.bridgeMu.Lock()
	c.userReadDeadline = t
	bridged := c.bridgeReady.Load()
	c.bridgeMu.Unlock()
	if !bridged {
		return c.UDPConn.SetDeadline(t)
	}
	c.notifyDeadlineChange()
	return c.SetWriteDeadline(t)
}

func (c *trackedUDPConn) Close() error {
	var route *bridgedRoute
	c.once.Do(func() {
		c.bridgeMu.Lock()
		c.closed.Store(true)
		if c.closedCh != nil {
			close(c.closedCh)
		}
		route = c.bridge.Load()
		c.bridgeMu.Unlock()
		if route != nil && route.conn != nil {
			_ = route.conn.Close()
		}
		if c.onClose != nil {
			c.onClose(c)
		}
	})
	return c.UDPConn.Close()
}

type punchNet struct {
	transport.Net
	mapper    *natmap.Mapper
	relayOnly bool
	log       *slog.Logger

	onMapped func(*natmap.Mapping, net.IP)

	mu              sync.Mutex
	closed          bool
	pendingMappings int
	onPacket        func([]byte, net.Addr) bool
	conns           map[int]*trackedUDPConn
	conns6          map[string]*trackedUDPConn
	mappings        []*natmap.Mapping
	mapped          map[int]bool
}

func newPunchNet(base transport.Net, mapper *natmap.Mapper, relayOnly bool, logger *slog.Logger, onMapped func(*natmap.Mapping, net.IP)) *punchNet {
	return &punchNet{
		Net:       base,
		mapper:    mapper,
		relayOnly: relayOnly,
		log:       logger,
		onMapped:  onMapped,
		conns:     make(map[int]*trackedUDPConn),
		conns6:    make(map[string]*trackedUDPConn),
		mapped:    make(map[int]bool),
	}
}

func (n *punchNet) setPacketHandler(fn func([]byte, net.Addr) bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.onPacket = fn
	n.mu.Unlock()
}

func (n *punchNet) handleInboundPacket(pkt []byte, src net.Addr) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	fn := n.onPacket
	n.mu.Unlock()
	if fn == nil {
		return false
	}
	return fn(pkt, src)
}

var udpSocketBufferTargets = []int{4 << 20, 2 << 20, 1 << 20, 512 << 10}

func configureUDPConnBuffers(c transport.UDPConn) {
	if c == nil {
		return
	}
	if rc, ok := c.(interface{ SetReadBuffer(int) error }); ok {
		for _, size := range udpSocketBufferTargets {
			if rc.SetReadBuffer(size) == nil {
				break
			}
		}
	}
	if wc, ok := c.(interface{ SetWriteBuffer(int) error }); ok {
		for _, size := range udpSocketBufferTargets {
			if wc.SetWriteBuffer(size) == nil {
				break
			}
		}
	}
}

func isMulticastOrBroadcastUDPAddr(addr *net.UDPAddr) bool {
	if addr == nil || addr.IP == nil {
		return false
	}
	if addr.IP.IsMulticast() {
		return true
	}
	if ip4 := addr.IP.To4(); ip4 != nil && ip4.Equal(net.IPv4bcast) {
		return true
	}
	return false
}

func isMulticastOrBroadcastUDPConn(locAddr *net.UDPAddr, c transport.UDPConn) bool {
	if isMulticastOrBroadcastUDPAddr(locAddr) {
		return true
	}
	if c == nil {
		return false
	}
	ua, ok := c.LocalAddr().(*net.UDPAddr)
	return ok && isMulticastOrBroadcastUDPAddr(ua)
}

type bufferedUDPNet struct {
	transport.Net
}

func (n *bufferedUDPNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, locAddr)
	if err != nil {
		return nil, err
	}
	if !isMulticastOrBroadcastUDPConn(locAddr, c) {
		configureUDPConnBuffers(c)
	}
	return c, nil
}

func (n *punchNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, locAddr)
	if err != nil {
		return nil, err
	}
	// Never wrap multicast or broadcast sockets (such as Pion ICE's mDNS 224.0.0.251:5353 / [ff02::fb]:5353).
	// Callers like x/net/ipv4.NewPacketConn / ipv6.NewPacketConn require the underlying
	// *net.UDPConn (SyscallConn + ReadMsgUDP); wrapping in trackedUDPConn causes
	// ipv4.PacketConn.ReadFrom and Close to return errInvalidConn, leaking a 100%-CPU
	// spinning mdns.(*Conn).readLoop goroutine for every P2P session.
	if isMulticastOrBroadcastUDPConn(locAddr, c) {
		return c, nil
	}
	configureUDPConnBuffers(c)
	ua, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || ua.Port <= 0 {
		return c, nil
	}
	if ua.IP.To4() == nil {
		if !isGlobalUnicastIPv6(ua.IP) {
			return c, nil
		}
		ip16 := append(net.IP(nil), ua.IP.To16()...)
		tc := &trackedUDPConn{
			UDPConn:        c,
			net:            n,
			port:           ua.Port,
			ip:             ip16,
			onClose:        n.untrackConn,
			closedCh:       make(chan struct{}),
			deadlineNotify: make(chan struct{}, 1),
		}
		n.mu.Lock()
		if n.conns6 == nil {
			n.conns6 = make(map[string]*trackedUDPConn)
		}
		n.conns6[net.JoinHostPort(ip16.String(), strconv.Itoa(ua.Port))] = tc
		n.mu.Unlock()
		return tc, nil
	}
	ip4 := ua.IP.To4()
	if ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.Equal(net.IPv4bcast) || isFakeIPv4(ip4) {
		return c, nil
	}

	tc := &trackedUDPConn{
		UDPConn:        c,
		net:            n,
		port:           ua.Port,
		ip:             append(net.IP(nil), ip4...),
		onClose:        n.untrackConn,
		closedCh:       make(chan struct{}),
		deadlineNotify: make(chan struct{}, 1),
	}
	shouldTryMap := false
	n.mu.Lock()
	n.conns[ua.Port] = tc
	if !n.closed && !n.relayOnly && n.mapper != nil && !n.mapped[ua.Port] && (len(n.mappings)+n.pendingMappings) < maxNATMappingsPerNet {
		n.mapped[ua.Port] = true
		n.pendingMappings++
		shouldTryMap = true
	}
	n.mu.Unlock()

	if shouldTryMap {
		go n.tryMapPort(tc)
	}
	return tc, nil
}

func (n *punchNet) setOnMapped(fn func(*natmap.Mapping, net.IP)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.onMapped = fn
	existing := append([]*natmap.Mapping(nil), n.mappings...)
	n.mu.Unlock()
	if fn != nil {
		for _, m := range existing {
			if m != nil {
				fn(m, nil)
			}
		}
	}
}

func (n *punchNet) tryMapPort(tc *trackedUDPConn) {
	defer func() {
		n.mu.Lock()
		if n.pendingMappings > 0 {
			n.pendingMappings--
		}
		n.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	mapping, err := n.mapper.MapUDPQuick(ctx, tc.ip, tc.port, 10*time.Minute)
	if err != nil {
		return
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		if mapping != nil && mapping.Release != nil {
			relCtx, relCancel := context.WithTimeout(context.Background(), 2*time.Second)
			mapping.Release(relCtx)
			relCancel()
		}
		return
	}
	n.mappings = append(n.mappings, mapping)
	cb := n.onMapped
	n.mu.Unlock()
	if n.log != nil {
		n.log.Info("natmap port mapped", "method", mapping.Method, "external_ip", mapping.ExternalIP.String(), "external_port", mapping.ExternalPort, "internal_port", mapping.InternalPort)
	}
	if cb != nil {
		cb(mapping, tc.ip)
	}
}

func (n *punchNet) untrackConn(tc *trackedUDPConn) {
	n.mu.Lock()
	if tc.ip != nil && tc.ip.To4() == nil {
		key := net.JoinHostPort(tc.ip.String(), strconv.Itoa(tc.port))
		if existing, ok := n.conns6[key]; ok && existing == tc {
			delete(n.conns6, key)
		}
	} else if existing, ok := n.conns[tc.port]; ok && existing == tc {
		delete(n.conns, tc.port)
	}
	n.mu.Unlock()
}

func (n *punchNet) punchSocketsForCandidates(preferredPort int, preferredPorts map[int]struct{}) []*trackedUDPConn {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(preferredPorts) > 0 {
		matched := make([]*trackedUDPConn, 0, len(preferredPorts))
		for _, tc := range n.conns {
			if _, ok := preferredPorts[tc.port]; ok {
				matched = append(matched, tc)
			}
		}
		if len(matched) > 0 {
			sort.Slice(matched, func(i, j int) bool {
				return matched[i].port < matched[j].port
			})
			return matched
		}
	}
	if preferredPort > 0 {
		if tc, ok := n.conns[preferredPort]; ok {
			return []*trackedUDPConn{tc}
		}
	}
	out := make([]*trackedUDPConn, 0, len(n.conns))
	for _, tc := range n.conns {
		out = append(out, tc)
	}
	return out
}

func (n *punchNet) punchSockets(preferredPort int) []*trackedUDPConn {
	return n.punchSocketsForCandidates(preferredPort, nil)
}

func preferredOutboundIPv4(remoteIP net.IP, remotePort int) net.IP {
	if remoteIP == nil {
		return nil
	}
	ip4 := remoteIP.To4()
	if ip4 == nil {
		return nil
	}
	if remotePort <= 0 {
		remotePort = 3478
	}
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: ip4, Port: remotePort})
	if err != nil {
		return nil
	}
	defer conn.Close()
	if ua, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return ua.IP.To4()
	}
	return nil
}

func (n *punchNet) selectPrimarySocket(preferredPort int, remoteIP net.IP, remotePort int) *trackedUDPConn {
	return n.selectPrimarySocketWithHint(preferredPort, preferredOutboundIPv4(remoteIP, remotePort))
}

func (n *punchNet) selectPrimarySocketForTarget(preferredPort int, preferredPorts map[int]struct{}, remoteIP net.IP, remotePort int) *trackedUDPConn {
	return n.selectPrimarySocketWithCandidates(preferredPort, preferredOutboundIPv4(remoteIP, remotePort), preferredPorts)
}

func (n *punchNet) selectPrimarySocketWithHint(preferredPort int, preferredIP net.IP) *trackedUDPConn {
	return n.selectPrimarySocketWithCandidates(preferredPort, preferredIP, nil)
}

func (n *punchNet) selectPrimarySocketWithCandidates(preferredPort int, preferredIP net.IP, preferredPorts map[int]struct{}) *trackedUDPConn {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.conns) == 0 {
		return nil
	}
	cands := make([]*trackedUDPConn, 0, len(n.conns))
	for _, tc := range n.conns {
		if tc != nil && tc.ip != nil {
			cands = append(cands, tc)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.Slice(cands, func(i, j int) bool {
		return cands[i].port < cands[j].port
	})
	if pref4 := preferredIP.To4(); pref4 != nil && len(preferredPorts) > 0 {
		for _, tc := range cands {
			if _, ok := preferredPorts[tc.port]; ok && tc.ip.Equal(pref4) {
				return tc
			}
		}
	}
	if preferredPort > 0 {
		if tc, ok := n.conns[preferredPort]; ok {
			return tc
		}
	}
	if pref4 := preferredIP.To4(); pref4 != nil {
		for _, tc := range cands {
			if tc.ip.Equal(pref4) {
				return tc
			}
		}
	}
	for _, tc := range cands {
		if !tc.ip.IsLoopback() {
			return tc
		}
	}
	return cands[0]
}

func (n *punchNet) closeMappings() {
	n.mu.Lock()
	n.closed = true
	n.onMapped = nil
	mappings := append([]*natmap.Mapping(nil), n.mappings...)
	n.mappings = nil
	n.mu.Unlock()

	if len(mappings) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, m := range mappings {
		if m != nil && m.Release != nil {
			m.Release(ctx)
		}
	}
}

// NATHint carries optional local and peer NAT topology metadata to prioritize punching targets.
type NATHint struct {
	LocalType    string
	PeerType     string
	PeerPortStep int
}

func normalizeNATHint(h NATHint) NATHint {
	return NATHint{
		LocalType:    protocol.NormalizeNATType(h.LocalType),
		PeerType:     protocol.NormalizeNATType(h.PeerType),
		PeerPortStep: protocol.ClampNATPortStep(h.PeerPortStep),
	}
}

type hardNATPuncher struct {
	net *punchNet
	cfg PunchConfig
	log *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu                      sync.Mutex
	stopped                 bool
	controlling             atomic.Bool
	tieBreaker              uint64
	hint                    NATHint
	localSrflxPort          int
	localSrflxPorts         map[int]struct{}
	localSrflxByIP          map[string]int
	localSrflxReady         chan struct{}
	localReadyOnce          sync.Once
	localUfrag              string
	localPwd                string
	remoteUfrag             string
	remotePwd               string
	credsReady              chan struct{}
	credsReadyOnce          sync.Once
	seenTargets             map[string]struct{}
	seenTargetIPCounts      map[string]int
	seenIPv6Targets         map[string]struct{}
	activeRandomScanIPs     map[string]bool
	birthdayTargetsLaunched int
	birthdayTargetIPs       map[string]int
	pendingTx               map[[12]byte]struct{}
	pendingTxOrder          [][12]byte
	discoveredRemotes       map[string]struct{}
	onDiscover              func(net.IP, int)
}

func newHardNATPuncher(pn *punchNet, cfg PunchConfig, hint NATHint, logger *slog.Logger) *hardNATPuncher {
	ctx, cancel := context.WithCancel(context.Background())
	h := &hardNATPuncher{
		net:                 pn,
		cfg:                 cfg.withDefaults(),
		hint:                normalizeNATHint(hint),
		log:                 logger,
		ctx:                 ctx,
		cancel:              cancel,
		tieBreaker:          rand.Uint64() | 1,
		localSrflxPorts:     make(map[int]struct{}),
		localSrflxByIP:      make(map[string]int),
		localSrflxReady:     make(chan struct{}),
		credsReady:          make(chan struct{}),
		seenTargets:         make(map[string]struct{}),
		seenTargetIPCounts:  make(map[string]int),
		activeRandomScanIPs: make(map[string]bool),
		birthdayTargetIPs:   make(map[string]int),
		pendingTx:           make(map[[12]byte]struct{}),
		discoveredRemotes:   make(map[string]struct{}),
	}
	if pn != nil {
		pn.setPacketHandler(h.handleInboundPacket)
	}
	return h
}

func (h *hardNATPuncher) SetOnDiscover(fn func(net.IP, int)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.onDiscover = fn
	h.mu.Unlock()
}

func (h *hardNATPuncher) SetControlling(v bool) {
	if h == nil {
		return
	}
	h.controlling.Store(v)
}

func (h *hardNATPuncher) recordTxID(txID [12]byte) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.pendingTx != nil {
		if _, exists := h.pendingTx[txID]; !exists {
			if len(h.pendingTxOrder) >= maxPunchPendingTx {
				oldest := h.pendingTxOrder[0]
				h.pendingTxOrder = h.pendingTxOrder[1:]
				delete(h.pendingTx, oldest)
			}
			h.pendingTx[txID] = struct{}{}
			h.pendingTxOrder = append(h.pendingTxOrder, txID)
		}
	}
	h.mu.Unlock()
}

func (h *hardNATPuncher) handleInboundPacket(pkt []byte, src net.Addr) bool {
	if h == nil || len(pkt) < 20 {
		return false
	}
	msgType := binary.BigEndian.Uint16(pkt[0:2])
	if (msgType != stunBindingSuccess && msgType != stunBindingError) || binary.BigEndian.Uint32(pkt[4:8]) != stunMagicCookie {
		return false
	}
	var txID [12]byte
	copy(txID[:], pkt[8:20])

	ua, ok := src.(*net.UDPAddr)
	var discoveredIP net.IP
	var discoveredPort int
	var onDiscover func(net.IP, int)

	h.mu.Lock()
	if _, matched := h.pendingTx[txID]; !matched {
		h.mu.Unlock()
		return false
	}
	delete(h.pendingTx, txID)
	if msgType == stunBindingSuccess && ok && ua != nil && isPublicUnicastIPv4(ua.IP) && ua.Port > 0 && ua.Port <= 65535 && len(h.discoveredRemotes) < maxPunchDiscovered {
		key := net.JoinHostPort(ua.IP.To4().String(), strconv.Itoa(ua.Port))
		if _, seen := h.discoveredRemotes[key]; !seen {
			h.discoveredRemotes[key] = struct{}{}
			discoveredIP = append(net.IP(nil), ua.IP.To4()...)
			discoveredPort = ua.Port
			onDiscover = h.onDiscover
		}
	}
	h.mu.Unlock()

	if discoveredIP != nil && onDiscover != nil {
		go onDiscover(discoveredIP, discoveredPort)
	}
	return true
}

func (h *hardNATPuncher) SetLocalICECredentials(ufrag, pwd string) {
	if h == nil || strings.TrimSpace(ufrag) == "" {
		return
	}
	h.mu.Lock()
	h.localUfrag = strings.TrimSpace(ufrag)
	if strings.TrimSpace(pwd) != "" {
		h.localPwd = strings.TrimSpace(pwd)
	}
	ready := h.hasICECredsLocked()
	h.mu.Unlock()
	if ready {
		h.credsReadyOnce.Do(func() {
			close(h.credsReady)
		})
	}
}

func (h *hardNATPuncher) SetRemoteICECredentials(ufrag, pwd string) {
	if h == nil || strings.TrimSpace(ufrag) == "" || strings.TrimSpace(pwd) == "" {
		return
	}
	h.mu.Lock()
	h.remoteUfrag = strings.TrimSpace(ufrag)
	h.remotePwd = strings.TrimSpace(pwd)
	ready := h.hasICECredsLocked()
	h.mu.Unlock()
	if ready {
		h.credsReadyOnce.Do(func() {
			close(h.credsReady)
		})
	}
}

func (h *hardNATPuncher) hasICECredsLocked() bool {
	return h.localUfrag != "" && h.localPwd != "" && h.remoteUfrag != "" && h.remotePwd != ""
}

func (h *hardNATPuncher) SetPeerNAT(natType string, portStep int) {
	if h == nil {
		return
	}
	peerType := protocol.NormalizeNATType(natType)
	peerStep := protocol.ClampNATPortStep(portStep)
	h.mu.Lock()
	if peerType != "" {
		h.hint.PeerType = peerType
	}
	if peerStep != 0 {
		h.hint.PeerPortStep = peerStep
	}
	h.mu.Unlock()
}

func (h *hardNATPuncher) RecordLocalSrflx(relatedPort int) {
	h.RecordLocalSrflxWithIP(nil, relatedPort)
}

func (h *hardNATPuncher) RecordLocalSrflxWithIP(publicIP net.IP, relatedPort int) {
	if h == nil || relatedPort <= 0 {
		return
	}
	ip4 := publicIP.To4()
	h.mu.Lock()
	if h.localSrflxPort == 0 {
		h.localSrflxPort = relatedPort
	}
	if h.localSrflxPorts == nil {
		h.localSrflxPorts = make(map[int]struct{})
	}
	h.localSrflxPorts[relatedPort] = struct{}{}
	if ip4 != nil && isPublicUnicastIPv4(ip4) {
		if h.localSrflxByIP == nil {
			h.localSrflxByIP = make(map[string]int)
		}
		ipKey := ip4.String()
		if _, exists := h.localSrflxByIP[ipKey]; !exists && len(h.localSrflxByIP) < maxLocalSrflxPublicIPs {
			h.localSrflxByIP[ipKey] = relatedPort
		}
	}
	h.mu.Unlock()
	h.localReadyOnce.Do(func() {
		close(h.localSrflxReady)
	})
}

func (h *hardNATPuncher) localSrflxPortsSnapshotLocked() map[int]struct{} {
	if len(h.localSrflxByIP) > 0 {
		out := make(map[int]struct{}, len(h.localSrflxByIP))
		for _, p := range h.localSrflxByIP {
			out[p] = struct{}{}
		}
		return out
	}
	if len(h.localSrflxPorts) == 0 {
		return nil
	}
	out := make(map[int]struct{}, len(h.localSrflxPorts))
	for p := range h.localSrflxPorts {
		out[p] = struct{}{}
	}
	return out
}

func (h *hardNATPuncher) localSrflxPortsSnapshot() map[int]struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.localSrflxPortsSnapshotLocked()
}

func (h *hardNATPuncher) ObserveRemoteSrflx(ip net.IP, port int) {
	if h == nil || h.net == nil || !isPublicUnicastIPv4(ip) || port <= 0 || port > 65535 {
		return
	}
	ip4 := ip.To4()
	ipStr := ip4.String()
	key := net.JoinHostPort(ipStr, strconv.Itoa(port))
	h.mu.Lock()
	if h.stopped || h.ctx.Err() != nil {
		h.mu.Unlock()
		return
	}
	if h.seenTargetIPCounts == nil {
		h.seenTargetIPCounts = make(map[string]int)
	}
	if _, exists := h.seenTargets[key]; exists || h.seenTargetIPCounts[ipStr] >= maxPunchTargetsPerIP || len(h.seenTargets) >= maxPunchTargets {
		h.mu.Unlock()
		return
	}
	h.seenTargets[key] = struct{}{}
	h.seenTargetIPCounts[ipStr]++
	h.wg.Add(1)
	h.mu.Unlock()

	go h.runTarget(append(net.IP(nil), ip4...), port)
}

func (h *hardNATPuncher) runTarget(remoteIP net.IP, basePort int) {
	targetStart := time.Now()
	remoteKey := remoteIP.String()
	claimedRandomScanner := false
	defer func() {
		if claimedRandomScanner {
			h.mu.Lock()
			delete(h.activeRandomScanIPs, remoteKey)
			h.mu.Unlock()
		}
		h.wg.Done()
	}()

	h.mu.Lock()
	hint := h.hint
	h.mu.Unlock()

	birthdayStarted := false
	if runBD, bdDelay, bdCount := h.reserveBirthdaySocketCountForIP(hint, remoteKey); runBD {
		birthdayStarted = true
		h.wg.Add(1)
		go h.runBirthdayPunch(append(net.IP(nil), remoteIP...), basePort, bdDelay, bdCount)
	}

	initialDelay := h.cfg.InitialDelay
	if hint.LocalType == protocol.NATTypeCone && hint.PeerType == protocol.NATTypeCone {
		// Standard Cone <-> Cone ICE typically converges quickly without speculative punches.
		initialDelay = maxDuration(initialDelay, 900*time.Millisecond)
	}
	if !sleepCtx(h.ctx, initialDelay) {
		return
	}
	// If local STUN reflection is slightly behind remote ICE, wait briefly so we
	// punch from the exact socket that owns our public srflx mapping.
	h.mu.Lock()
	preferred := h.localSrflxPort
	hasCreds := h.hasICECredsLocked()
	hint = h.hint
	h.mu.Unlock()
	if !birthdayStarted {
		if runBD, bdDelay, bdCount := h.reserveBirthdaySocketCountForIP(hint, remoteKey); runBD {
			birthdayStarted = true
			remDelay := maxDuration(0, bdDelay-initialDelay)
			h.wg.Add(1)
			go h.runBirthdayPunch(append(net.IP(nil), remoteIP...), basePort, remDelay, bdCount)
		}
	}
	if preferred == 0 {
		waitTimer := time.NewTimer(400 * time.Millisecond)
		select {
		case <-h.ctx.Done():
			waitTimer.Stop()
			return
		case <-h.localSrflxReady:
			waitTimer.Stop()
		case <-waitTimer.C:
		}
	}
	if !hasCreds {
		credsTimer := time.NewTimer(400 * time.Millisecond)
		select {
		case <-h.ctx.Done():
			credsTimer.Stop()
			return
		case <-h.credsReady:
			credsTimer.Stop()
		case <-credsTimer.C:
		}
	}

	waveTargets := []struct {
		num    int
		target time.Duration
	}{
		{num: 1, target: initialDelay},
		{num: 2, target: maxDuration(initialDelay, h.cfg.Wave2Delay)},
		{num: 3, target: maxDuration(initialDelay, h.cfg.Wave3Delay)},
		{num: 4, target: maxDuration(initialDelay, h.cfg.Wave4Delay)},
		{num: 5, target: maxDuration(initialDelay, h.cfg.Wave5Delay)},
		{num: 6, target: maxDuration(initialDelay, h.cfg.Wave6Delay)},
	}

	probedPorts := map[int]struct{}{basePort: {}}
	dpnpPayload := []byte(punchPayloadTag)
	for _, w := range waveTargets {
		if wait := time.Until(targetStart.Add(w.target)); wait > 0 && !sleepCtx(h.ctx, wait) {
			return
		}
		h.mu.Lock()
		preferred = h.localSrflxPort
		preferredPorts := h.localSrflxPortsSnapshotLocked()
		hint = h.hint
		if hint.PeerType == protocol.NATTypeSymmetricRandom && !claimedRandomScanner && !h.activeRandomScanIPs[remoteKey] {
			if h.activeRandomScanIPs == nil {
				h.activeRandomScanIPs = make(map[string]bool)
			}
			h.activeRandomScanIPs[remoteKey] = true
			claimedRandomScanner = true
		}
		localUfrag := h.localUfrag
		remoteUfrag := h.remoteUfrag
		remotePwd := h.remotePwd
		stunReady := h.hasICECredsLocked()
		h.mu.Unlock()

		sockets := h.net.punchSocketsForCandidates(preferred, preferredPorts)
		if len(sockets) == 0 {
			continue
		}
		var ports []int
		if hint.PeerType == protocol.NATTypeSymmetricRandom && !claimedRandomScanner {
			if stunReady {
				ports = []int{basePort}
			}
		} else {
			ports = buildPunchPortsForHintUniqueWithRand(basePort, w.num, hint, probedPorts, h.cfg.RandIntN)
			if stunReady {
				ports = append([]int{basePort}, ports...)
			}
		}
		if len(ports) == 0 {
			continue
		}
		pktInterval := h.cfg.PacketInterval
		if hint.PeerType == protocol.NATTypeSymmetricRandom && pktInterval > 3*time.Millisecond {
			pktInterval = 3 * time.Millisecond
		}
		if h.log != nil {
			h.log.Info("hard-nat punch wave", "wave", w.num, "remote_ip", remoteKey, "base_port", basePort, "ports", len(ports), "sockets", len(sockets), "stun", stunReady, "peer_nat", hint.PeerType, "peer_step", hint.PeerPortStep)
		}
		for _, port := range ports {
			select {
			case <-h.ctx.Done():
				return
			default:
			}
			payload := dpnpPayload
			if stunReady {
				if pkt, txID, ok := buildSTUNPunchPacketWithOptions(localUfrag, remoteUfrag, remotePwd, h.controlling.Load(), punchPrflxPriority, h.tieBreaker); ok {
					h.recordTxID(txID)
					payload = pkt
				}
			}
			dst := &net.UDPAddr{IP: remoteIP, Port: port}
			for _, sock := range sockets {
				_, _ = sock.WriteToUDP(payload, dst)
			}
			if !sleepCtx(h.ctx, pktInterval) {
				return
			}
		}
	}
}

func (h *hardNATPuncher) clearPendingTx() {
	if h == nil {
		return
	}
	if h.net != nil {
		h.net.setPacketHandler(nil)
	}
	h.mu.Lock()
	h.pendingTx = nil
	h.pendingTxOrder = nil
	h.mu.Unlock()
}

func (h *hardNATPuncher) Cancel() {
	if h == nil {
		return
	}
	h.cancel()
	h.clearPendingTx()
}

func (h *hardNATPuncher) Stop() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.stopped = true
	h.cancel()
	h.mu.Unlock()
	h.wg.Wait()
	h.clearPendingTx()
}

type portListBuilder struct {
	seen     map[int]struct{}
	out      []int
	cap      int
	randIntN func(int) int
}

func newPortListBuilder(basePort, maxPorts int) *portListBuilder {
	return newPortListBuilderWithSeenAndRand(basePort, maxPorts, nil, nil)
}

func newPortListBuilderWithSeen(basePort, maxPorts int, seen map[int]struct{}) *portListBuilder {
	return newPortListBuilderWithSeenAndRand(basePort, maxPorts, seen, nil)
}

func newPortListBuilderWithSeenAndRand(basePort, maxPorts int, seen map[int]struct{}, randIntN func(int) int) *portListBuilder {
	if seen == nil {
		seen = map[int]struct{}{basePort: {}}
	} else {
		seen[basePort] = struct{}{}
	}
	if randIntN == nil {
		randIntN = rand.IntN
	}
	return &portListBuilder{
		seen:     seen,
		out:      make([]int, 0, min(maxPorts, 288)),
		cap:      maxPorts,
		randIntN: randIntN,
	}
}

func (b *portListBuilder) add(p int) {
	if p < 1024 || p > 65535 || len(b.out) >= b.cap {
		return
	}
	if _, ok := b.seen[p]; ok {
		return
	}
	b.seen[p] = struct{}{}
	b.out = append(b.out, p)
}

func (b *portListBuilder) addRangeInterleaved(upStart, upCount, downStart, downCount int) {
	steps := max(upCount, downCount)
	for i := 0; i < steps && len(b.out) < b.cap; i++ {
		if i < upCount {
			b.add(upStart + i)
		}
		if i < downCount {
			b.add(downStart - i)
		}
	}
}

func (b *portListBuilder) addStride(basePort, step, startK, endK int) {
	if step == 0 || startK > endK {
		return
	}
	for k := startK; k <= endK && len(b.out) < b.cap; k++ {
		b.add(basePort + k*step)
	}
}

func (b *portListBuilder) addRandom(n int) {
	randFn := b.randIntN
	if randFn == nil {
		randFn = rand.IntN
	}
	for attempts := n * 2; attempts > 0 && n > 0 && len(b.out) < b.cap; attempts-- {
		before := len(b.out)
		b.add(1024 + randFn(65535-1024+1))
		if len(b.out) > before {
			n--
		}
	}
}

func extractICECredentialsFromSDP(sdp string) (ufrag, pwd string) {
	for _, line := range strings.Split(sdp, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if ufrag == "" && strings.HasPrefix(trimmed, "a=ice-ufrag:") {
			ufrag = strings.TrimSpace(trimmed[len("a=ice-ufrag:"):])
		} else if pwd == "" && strings.HasPrefix(trimmed, "a=ice-pwd:") {
			pwd = strings.TrimSpace(trimmed[len("a=ice-pwd:"):])
		}
		if ufrag != "" && pwd != "" {
			return ufrag, pwd
		}
	}
	return ufrag, pwd
}

func buildSTUNPunchPacket(localUfrag, remoteUfrag, remotePwd string, controlling bool) ([]byte, [12]byte, bool) {
	return buildSTUNPunchPacketWithPriority(localUfrag, remoteUfrag, remotePwd, controlling, punchPrflxPriority)
}

func buildSTUNPunchPacketWithPriority(localUfrag, remoteUfrag, remotePwd string, controlling bool, priority uint32) ([]byte, [12]byte, bool) {
	return buildSTUNPunchPacketWithOptions(localUfrag, remoteUfrag, remotePwd, controlling, priority, 0)
}

func buildSTUNPunchPacketWithOptions(localUfrag, remoteUfrag, remotePwd string, controlling bool, priority uint32, tieBreaker uint64) ([]byte, [12]byte, bool) {
	var empty [12]byte
	if localUfrag == "" || remoteUfrag == "" || remotePwd == "" {
		return nil, empty, false
	}
	if tieBreaker == 0 {
		tieBreaker = rand.Uint64() | 1
	}
	var priorityBuf [4]byte
	binary.BigEndian.PutUint32(priorityBuf[:], priority)
	var tieBreakerBuf [8]byte
	binary.BigEndian.PutUint64(tieBreakerBuf[:], tieBreaker)
	roleAttr := stun.AttrICEControlled
	if controlling {
		roleAttr = stun.AttrICEControlling
	}
	msg, err := stun.Build(
		stun.BindingRequest,
		stun.TransactionID,
		stun.NewUsername(remoteUfrag+":"+localUfrag),
		stun.RawAttribute{Type: stun.AttrPriority, Value: priorityBuf[:]},
		stun.RawAttribute{Type: roleAttr, Value: tieBreakerBuf[:]},
		stun.NewShortTermIntegrity(remotePwd),
		stun.Fingerprint,
	)
	if err != nil {
		return nil, empty, false
	}
	return msg.Raw, msg.TransactionID, true
}

func buildDiscoveredSRFLXCandidate(ip net.IP, port int) (webrtc.ICECandidateInit, bool) {
	ip4 := ip.To4()
	if ip4 == nil || !isPublicUnicastIPv4(ip4) || port <= 0 || port > 65535 {
		return webrtc.ICECandidateInit{}, false
	}
	attr := fmt.Sprintf("candidate:punch%d 1 udp 1686052608 %s %d typ srflx raddr 0.0.0.0 rport 0",
		port, ip4.String(), port)
	mid := "0"
	idx := uint16(0)
	return webrtc.ICECandidateInit{
		Candidate:     attr,
		SDPMid:        &mid,
		SDPMLineIndex: &idx,
	}, true
}

func buildPunchPorts(basePort, wave int) []int {
	return buildPunchPortsWithRand(basePort, wave, nil)
}

func buildPunchPortsWithRand(basePort, wave int, randIntN func(int) int) []int {
	return buildPunchPortsWithSeenAndRand(basePort, wave, nil, randIntN)
}

func buildPunchPortsWithSeenAndRand(basePort, wave int, seen map[int]struct{}, randIntN func(int) int) []int {
	if basePort <= 0 || basePort > 65535 {
		return nil
	}
	b := newPortListBuilderWithSeenAndRand(basePort, 256, seen, randIntN)
	switch wave {
	case 1:
		// Interleave upward and downward predictions around the STUN-mapped port.
		b.addRangeInterleaved(basePort+1, 64, basePort-1, 16)
	case 2:
		b.addRangeInterleaved(basePort+65, 128, basePort-17, 16)
	case 3:
		b.addRangeInterleaved(basePort+193, 192, basePort-33, 32)
		b.addRandom(32)
	case 4:
		b.addRangeInterleaved(basePort+1, 96, 0, 0)
		b.addRandom(128)
	case 5:
		b.addRangeInterleaved(basePort+385, 256, 0, 0)
	default:
		b.addRangeInterleaved(basePort+1, 96, 0, 0)
		b.addRandom(160)
	}
	return b.out
}

func buildPunchPortsForHint(basePort, wave int, hint NATHint) []int {
	return buildPunchPortsForHintUnique(basePort, wave, hint, nil)
}

func buildPunchPortsForHintUnique(basePort, wave int, hint NATHint, seen map[int]struct{}) []int {
	return buildPunchPortsForHintUniqueWithRand(basePort, wave, hint, seen, nil)
}

func buildPunchPortsForHintUniqueWithRand(basePort, wave int, hint NATHint, seen map[int]struct{}, randIntN func(int) int) []int {
	if basePort <= 0 || basePort > 65535 {
		return nil
	}
	h := normalizeNATHint(hint)
	if h.PeerType == protocol.NATTypeCone &&
		(h.LocalType == protocol.NATTypeSymmetricRandom || h.LocalType == protocol.NATTypeSymmetricSequential) {
		// Symmetric NAT side should not spray wrong destination ports at a Cone peer;
		// only the base srflx port (plus birthday sockets) can reach the Cone peer.
		return nil
	}

	maxPorts := 256
	if h.PeerType == protocol.NATTypeSymmetricRandom && wave >= 5 {
		maxPorts = 288
	}
	b := newPortListBuilderWithSeenAndRand(basePort, maxPorts, seen, randIntN)

	switch {
	case h.PeerType == protocol.NATTypeSymmetricSequential && h.PeerPortStep != 0:
		step := h.PeerPortStep
		switch wave {
		case 1:
			b.addStride(basePort, step, 1, 48)
			b.addStride(basePort, -step, 1, 8)
			b.addRangeInterleaved(basePort+1, 48, basePort-1, 12)
		case 2:
			b.addStride(basePort, step, 49, 128)
			b.addRangeInterleaved(basePort+49, 112, 0, 0)
		case 3:
			b.addStride(basePort, step, 129, 256)
			b.addStride(basePort, step, 1, 48)
			b.addRandom(64)
		case 4:
			b.addStride(basePort, step, 1, 64)
			b.addRangeInterleaved(basePort+1, 64, 0, 0)
			b.addRandom(96)
		case 5:
			b.addStride(basePort, step, 257, 384)
			b.addRandom(128)
		default:
			b.addStride(basePort, step, 1, 64)
			b.addRandom(160)
		}
		return b.out

	case h.PeerType == protocol.NATTypeSymmetricRandom:
		switch wave {
		case 1:
			b.addRangeInterleaved(basePort+1, 48, basePort-1, 16)
			b.addRandom(192)
		case 2, 3, 4:
			b.addRandom(256)
		default:
			b.addRandom(288)
		}
		return b.out

	default:
		return buildPunchPortsWithSeenAndRand(basePort, wave, seen, randIntN)
	}
}

func parseCandidateEndpoint(raw string) (typ, proto string, ip net.IP, port int, ok bool) {
	fields := strings.Fields(raw)
	if len(fields) < 8 {
		return "", "", nil, 0, false
	}
	proto = strings.ToLower(fields[2])
	ip = parseCandidateIP(fields[4])
	p, err := strconv.Atoi(fields[5])
	if ip == nil || err != nil || p <= 0 || p > 65535 {
		return "", "", nil, 0, false
	}
	for i := 6; i+1 < len(fields); i++ {
		if strings.EqualFold(fields[i], "typ") {
			typ = strings.ToLower(fields[i+1])
			break
		}
	}
	if typ == "" {
		return "", "", nil, 0, false
	}
	return typ, proto, ip, p, true
}

func isPublicUnicastIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if !ip4.IsGlobalUnicast() || ip4.IsPrivate() || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.IsUnspecified() {
		return false
	}
	// Reject CGNAT 100.64.0.0/10.
	if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return false
	}
	// Reject Fake-IP 198.18.0.0/15.
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return false
	}
	if ip4[0] == 0 || ip4[0] >= 240 {
		return false
	}
	return true
}

func isFakeIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19)
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func buildMappedSRFLXCandidate(mapping *natmap.Mapping, internalIP net.IP) (webrtc.ICECandidateInit, bool) {
	if mapping == nil || mapping.ExternalIP == nil || mapping.ExternalIP.To4() == nil || mapping.ExternalPort <= 0 {
		return webrtc.ICECandidateInit{}, false
	}
	relIP := "0.0.0.0"
	if internalIP != nil && internalIP.To4() != nil {
		relIP = internalIP.To4().String()
	}
	attr := fmt.Sprintf("candidate:natmap%d 1 udp 1686052608 %s %d typ srflx raddr %s rport %d",
		mapping.ExternalPort, mapping.ExternalIP.To4().String(), mapping.ExternalPort, relIP, mapping.InternalPort)
	mid := "0"
	idx := uint16(0)
	return webrtc.ICECandidateInit{
		Candidate:     attr,
		SDPMid:        &mid,
		SDPMLineIndex: &idx,
	}, true
}
