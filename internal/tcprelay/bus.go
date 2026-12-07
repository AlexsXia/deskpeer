package tcprelay

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/pion/turn/v5"
)

const (
	DefaultMaxAllocations        = 256
	DefaultMaxAllocationsPerUser = 16
	DefaultPortMin               = 49000
	DefaultPortMax               = 65535

	virtualConnQueueSize = 512
	minRateBurstBytes    = 128 * 1024
)

var (
	ErrInvalidRelayIP        = errors.New("tcprelay: invalid virtual relay IP")
	ErrMaxAllocationsReached = errors.New("tcprelay: max allocations reached")
	ErrUserQuotaReached      = errors.New("tcprelay: per-user allocation quota reached")
	ErrNoAvailablePort       = errors.New("tcprelay: no available virtual relay port")
	ErrTCPAllocUnsupported   = errors.New("tcprelay: RFC 6062 TCP relay allocations are unsupported")
	ErrAddressFamilyMismatch = errors.New("tcprelay: requested address family does not match virtual relay IP")
	ErrDisallowedPeer        = errors.New("tcprelay: peer address is outside virtual relay bus")
)

// ValidateVirtualRelayIP verifies that ip is a valid unicast IPv4 or IPv6
// address suitable for a virtual TURN relay endpoint. Unspecified, loopback,
// multicast, link-local, limited broadcast, and RFC 2544 benchmark
// (198.18.0.0/15, rejected by allowICEIP) addresses are rejected.
func ValidateVirtualRelayIP(ip net.IP) error {
	if ip == nil {
		return fmt.Errorf("%w: nil IP", ErrInvalidRelayIP)
	}
	if ip.IsUnspecified() ||
		ip.IsLoopback() ||
		ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("%w: %s is not a valid unicast relay IP", ErrInvalidRelayIP, ip.String())
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return fmt.Errorf("%w: %s is in reserved benchmark range 198.18.0.0/15", ErrInvalidRelayIP, ip4.String())
		}
		if ip4[0] == 255 && ip4[1] == 255 && ip4[2] == 255 && ip4[3] == 255 {
			return fmt.Errorf("%w: broadcast address is not allowed", ErrInvalidRelayIP)
		}
		return nil
	}
	if ip.To16() == nil {
		return fmt.Errorf("%w: unsupported IP length", ErrInvalidRelayIP)
	}
	return nil
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if ip4 := ip.To4(); ip4 != nil {
		out := make(net.IP, net.IPv4len)
		copy(out, ip4)
		return out
	}
	out := make(net.IP, len(ip))
	copy(out, ip)
	return out
}

// BusConfig configures an in-memory VirtualRelayBus.
type BusConfig struct {
	RelayIP        net.IP
	MaxAllocations int
	MaxPerUser     int
	MaxKbps        int
	PortMin        int
	PortMax        int
	Now            func() time.Time
}

// VirtualRelayBus switches TURN relay datagrams entirely in memory between
// virtual PacketConns sharing a single virtual relay IP, without opening any
// OS UDP sockets.
type VirtualRelayBus struct {
	relayIP        net.IP
	maxAllocations int
	maxPerUser     int
	maxKbps        int
	portMin        int
	portMax        int
	now            func() time.Time

	mu         sync.RWMutex
	closed     bool
	conns      map[int]*virtualPacketConn
	userCounts map[string]int
}

// NewVirtualRelayBus constructs a validated in-memory VirtualRelayBus.
func NewVirtualRelayBus(cfg BusConfig) (*VirtualRelayBus, error) {
	if err := ValidateVirtualRelayIP(cfg.RelayIP); err != nil {
		return nil, err
	}
	maxAlloc := cfg.MaxAllocations
	if maxAlloc <= 0 {
		maxAlloc = DefaultMaxAllocations
	}
	maxPerUser := cfg.MaxPerUser
	if maxPerUser <= 0 {
		maxPerUser = DefaultMaxAllocationsPerUser
	}
	portMin := cfg.PortMin
	if portMin <= 0 {
		portMin = DefaultPortMin
	}
	portMax := cfg.PortMax
	if portMax <= 0 {
		portMax = DefaultPortMax
	}
	if portMin < 1 || portMax > 65535 || portMin > portMax {
		return nil, fmt.Errorf("tcprelay: invalid virtual port range [%d..%d]", portMin, portMax)
	}
	if cfg.MaxKbps < 0 {
		return nil, errors.New("tcprelay: max kbps must be >= 0")
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &VirtualRelayBus{
		relayIP:        normalizeIP(cfg.RelayIP),
		maxAllocations: maxAlloc,
		maxPerUser:     maxPerUser,
		maxKbps:        cfg.MaxKbps,
		portMin:        portMin,
		portMax:        portMax,
		now:            nowFn,
		conns:          make(map[int]*virtualPacketConn),
		userCounts:     make(map[string]int),
	}, nil
}

// RelayIP returns a copy of the bus's virtual relay IP.
func (b *VirtualRelayBus) RelayIP() net.IP {
	return normalizeIP(b.relayIP)
}

// AllocationCount returns the number of currently active virtual allocations.
func (b *VirtualRelayBus) AllocationCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.conns)
}

// UserAllocationCount returns the number of active virtual allocations for userID.
func (b *VirtualRelayBus) UserAllocationCount(userID string) int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.userCounts[userID]
}

// AllowAllocation reports whether a new allocation is within global and per-user quotas.
func (b *VirtualRelayBus) AllowAllocation(userID string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return false
	}
	if len(b.conns) >= b.maxAllocations {
		return false
	}
	if userID != "" && b.maxPerUser > 0 && b.userCounts[userID] >= b.maxPerUser {
		return false
	}
	return true
}

// PermissionHandler returns a strict TURN PermissionHandler that ONLY allows
// peers matching the virtual relay IP, preventing SSRF and open-relay abuse.
func (b *VirtualRelayBus) PermissionHandler() turn.PermissionHandler {
	return func(_ net.Addr, peerIP net.IP) bool {
		return peerIP != nil && b.relayIP != nil && peerIP.Equal(b.relayIP)
	}
}

// QuotaHandler returns a TURN QuotaHandler enforcing per-user and global limits.
func (b *VirtualRelayBus) QuotaHandler() turn.QuotaHandler {
	return func(username, _ string, _ net.Addr) bool {
		return b.AllowAllocation(username)
	}
}

// RelayGenerator returns a turn.RelayAddressGenerator backed by this bus.
func (b *VirtualRelayBus) RelayGenerator() *RelayGenerator {
	return &RelayGenerator{bus: b}
}

// Close closes all active virtual packet connections on the bus.
func (b *VirtualRelayBus) Close() error {
	b.mu.Lock()
	b.closed = true
	conns := make([]*virtualPacketConn, 0, len(b.conns))
	for _, c := range b.conns {
		conns = append(conns, c)
	}
	b.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
	return nil
}

func (b *VirtualRelayBus) lookup(port int) *virtualPacketConn {
	b.mu.RLock()
	c := b.conns[port]
	b.mu.RUnlock()
	return c
}

func (b *VirtualRelayBus) unregister(c *virtualPacketConn) {
	b.mu.Lock()
	if cur, ok := b.conns[c.port]; ok && cur == c {
		delete(b.conns, c.port)
		if c.userID != "" {
			if n := b.userCounts[c.userID]; n <= 1 {
				delete(b.userCounts, c.userID)
			} else {
				b.userCounts[c.userID] = n - 1
			}
		}
	}
	b.mu.Unlock()
}

func (b *VirtualRelayBus) allocate(cfg turn.AllocateListenerConfig) (*virtualPacketConn, net.Addr, error) {
	isIPv4 := b.relayIP.To4() != nil
	switch cfg.Network {
	case "", "udp", "udp4":
		if cfg.Network == "udp4" && !isIPv4 {
			return nil, nil, ErrAddressFamilyMismatch
		}
	case "udp6":
		if isIPv4 {
			return nil, nil, ErrAddressFamilyMismatch
		}
	default:
		return nil, nil, fmt.Errorf("%w: network %q", ErrAddressFamilyMismatch, cfg.Network)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil, nil, net.ErrClosed
	}
	if len(b.conns) >= b.maxAllocations {
		return nil, nil, ErrMaxAllocationsReached
	}
	if cfg.UserID != "" && b.maxPerUser > 0 && b.userCounts[cfg.UserID] >= b.maxPerUser {
		return nil, nil, ErrUserQuotaReached
	}

	port, err := b.pickPortLocked(cfg.RequestedPort)
	if err != nil {
		return nil, nil, err
	}

	addr := &net.UDPAddr{
		IP:   normalizeIP(b.relayIP),
		Port: port,
	}
	var limiter *tokenBucket
	if b.maxKbps > 0 {
		limiter = newTokenBucket(b.maxKbps, b.now)
	}
	conn := &virtualPacketConn{
		bus:          b,
		port:         port,
		userID:       cfg.UserID,
		localAddr:    addr,
		rxCh:         make(chan virtualPacket, virtualConnQueueSize),
		closedCh:     make(chan struct{}),
		deadlineWake: make(chan struct{}, 1),
		limiter:      limiter,
	}
	b.conns[port] = conn
	if cfg.UserID != "" {
		b.userCounts[cfg.UserID]++
	}
	return conn, &net.UDPAddr{IP: normalizeIP(b.relayIP), Port: port}, nil
}

func (b *VirtualRelayBus) pickPortLocked(requested int) (int, error) {
	if requested != 0 {
		if requested < b.portMin || requested > b.portMax {
			return 0, ErrNoAvailablePort
		}
		if _, used := b.conns[requested]; used {
			return 0, ErrNoAvailablePort
		}
		return requested, nil
	}
	span := b.portMax - b.portMin + 1
	start := randomOffset(span)
	for i := 0; i < span; i++ {
		port := b.portMin + ((start + i) % span)
		if _, used := b.conns[port]; !used {
			return port, nil
		}
	}
	return 0, ErrNoAvailablePort
}

func randomOffset(span int) int {
	if span <= 1 {
		return 0
	}
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return 0
	}
	return int(binary.BigEndian.Uint32(raw[:]) % uint32(span))
}

// RelayGenerator adapts VirtualRelayBus to pion/turn's RelayAddressGenerator interface.
type RelayGenerator struct {
	bus *VirtualRelayBus
}

// Validate checks that the generator's bus and virtual relay IP are valid.
func (g *RelayGenerator) Validate() error {
	if g == nil || g.bus == nil {
		return errors.New("tcprelay: relay bus is nil")
	}
	return ValidateVirtualRelayIP(g.bus.relayIP)
}

// AllocatePacketConn allocates an in-memory virtualPacketConn without opening any OS UDP socket.
func (g *RelayGenerator) AllocatePacketConn(cfg turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	if err := g.Validate(); err != nil {
		return nil, nil, err
	}
	return g.bus.allocate(cfg)
}

// AllocateListener rejects RFC 6062 TCP relay listener allocations.
func (g *RelayGenerator) AllocateListener(turn.AllocateListenerConfig) (net.Listener, net.Addr, error) {
	return nil, nil, ErrTCPAllocUnsupported
}

// AllocateConn rejects RFC 6062 outbound TCP relay connection allocations.
func (g *RelayGenerator) AllocateConn(turn.AllocateConnConfig) (net.Conn, error) {
	return nil, ErrTCPAllocUnsupported
}

type virtualPacket struct {
	from *net.UDPAddr
	data []byte
}

type virtualPacketConn struct {
	bus       *VirtualRelayBus
	port      int
	userID    string
	localAddr *net.UDPAddr

	rxCh      chan virtualPacket
	closedCh  chan struct{}
	closeOnce sync.Once

	deadlineMu   sync.Mutex
	readDeadline time.Time
	deadlineWake chan struct{}

	limiter *tokenBucket
}

func (c *virtualPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		select {
		case <-c.closedCh:
			return 0, nil, net.ErrClosed
		default:
		}

		c.deadlineMu.Lock()
		deadline := c.readDeadline
		c.deadlineMu.Unlock()

		if !deadline.IsZero() {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer := time.NewTimer(remaining)
			select {
			case <-c.closedCh:
				timer.Stop()
				return 0, nil, net.ErrClosed
			case pkt := <-c.rxCh:
				timer.Stop()
				n := copy(p, pkt.data)
				return n, pkt.from, nil
			case <-c.deadlineWake:
				timer.Stop()
				continue
			case <-timer.C:
				return 0, nil, os.ErrDeadlineExceeded
			}
		}

		select {
		case <-c.closedCh:
			return 0, nil, net.ErrClosed
		case pkt := <-c.rxCh:
			n := copy(p, pkt.data)
			return n, pkt.from, nil
		case <-c.deadlineWake:
			continue
		}
	}
}

func (c *virtualPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	select {
	case <-c.closedCh:
		return 0, net.ErrClosed
	default:
	}
	udpAddr, ok := addr.(*net.UDPAddr)
	if !ok || udpAddr == nil {
		return 0, fmt.Errorf("%w: non-UDP peer address %T", ErrDisallowedPeer, addr)
	}
	if udpAddr.IP == nil || !udpAddr.IP.Equal(c.bus.relayIP) {
		return 0, fmt.Errorf("%w: %s", ErrDisallowedPeer, udpAddr.IP)
	}
	if c.limiter != nil && !c.limiter.Allow(len(p)) {
		// Drop over-budget datagrams cleanly without blocking or failing the allocation.
		return len(p), nil
	}
	dst := c.bus.lookup(udpAddr.Port)
	if dst == nil {
		return len(p), nil
	}
	select {
	case <-dst.closedCh:
		return len(p), nil
	default:
	}
	buf := make([]byte, len(p))
	copy(buf, p)
	select {
	case dst.rxCh <- virtualPacket{from: c.localAddr, data: buf}:
	default:
		// Receiver queue full; drop datagram so slow peers never block senders.
	}
	return len(p), nil
}

func (c *virtualPacketConn) Close() error {
	c.closeOnce.Do(func() {
		c.bus.unregister(c)
		close(c.closedCh)
	})
	return nil
}

func (c *virtualPacketConn) LocalAddr() net.Addr {
	return c.localAddr
}

func (c *virtualPacketConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *virtualPacketConn) SetReadDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	c.deadlineMu.Unlock()
	select {
	case c.deadlineWake <- struct{}{}:
	default:
	}
	return nil
}

func (c *virtualPacketConn) SetWriteDeadline(time.Time) error {
	return nil
}

type tokenBucket struct {
	mu          sync.Mutex
	now         func() time.Time
	bytesPerSec float64
	burst       float64
	tokens      float64
	last        time.Time
}

func newTokenBucket(maxKbps int, nowFn func() time.Time) *tokenBucket {
	if nowFn == nil {
		nowFn = time.Now
	}
	bytesPerSec := float64(maxKbps) * 1000.0 / 8.0
	burst := bytesPerSec * 0.25
	if burst < minRateBurstBytes {
		burst = minRateBurstBytes
	}
	return &tokenBucket{
		now:         nowFn,
		bytesPerSec: bytesPerSec,
		burst:       burst,
		tokens:      burst,
		last:        nowFn(),
	}
}

func (tb *tokenBucket) Allow(n int) bool {
	if n <= 0 {
		return true
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	now := tb.now()
	if elapsed := now.Sub(tb.last).Seconds(); elapsed > 0 {
		tb.tokens += elapsed * tb.bytesPerSec
		if tb.tokens > tb.burst {
			tb.tokens = tb.burst
		}
		tb.last = now
	}
	cost := float64(n)
	if tb.tokens < cost {
		return false
	}
	tb.tokens -= cost
	return true
}
