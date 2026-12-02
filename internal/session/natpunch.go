package session

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/natmap"
	"syngnat.top/deskpeer/internal/protocol"
)

const (
	punchPayloadTag      = "DPNP"
	maxPunchTargets      = 2
	maxNATMappingsPerNet = 4
)

// PunchConfig controls timing for multi-wave hard-NAT UDP hole punching.
type PunchConfig struct {
	InitialDelay   time.Duration
	Wave2Delay     time.Duration
	Wave3Delay     time.Duration
	Wave4Delay     time.Duration
	PacketInterval time.Duration
}

func defaultPunchConfig() PunchConfig {
	return PunchConfig{
		InitialDelay:   350 * time.Millisecond,
		Wave2Delay:     1200 * time.Millisecond,
		Wave3Delay:     2200 * time.Millisecond,
		Wave4Delay:     4000 * time.Millisecond,
		PacketInterval: 3 * time.Millisecond,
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
	if c.PacketInterval <= 0 {
		c.PacketInterval = d.PacketInterval
	}
	return c
}

type trackedUDPConn struct {
	transport.UDPConn
	port    int
	ip      net.IP
	onClose func(*trackedUDPConn)
	once    sync.Once
}

func (c *trackedUDPConn) Close() error {
	c.once.Do(func() {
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

	mu       sync.Mutex
	conns    map[int]*trackedUDPConn
	mappings []*natmap.Mapping
	mapped   map[int]bool
}

func newPunchNet(base transport.Net, mapper *natmap.Mapper, relayOnly bool, logger *slog.Logger, onMapped func(*natmap.Mapping, net.IP)) *punchNet {
	return &punchNet{
		Net:       base,
		mapper:    mapper,
		relayOnly: relayOnly,
		log:       logger,
		onMapped:  onMapped,
		conns:     make(map[int]*trackedUDPConn),
		mapped:    make(map[int]bool),
	}
}

func (n *punchNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, locAddr)
	if err != nil {
		return nil, err
	}
	ua, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || ua.Port <= 0 || ua.IP.To4() == nil {
		return c, nil
	}
	ip4 := ua.IP.To4()
	if ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || isFakeIPv4(ip4) {
		return c, nil
	}

	tc := &trackedUDPConn{
		UDPConn: c,
		port:    ua.Port,
		ip:      append(net.IP(nil), ip4...),
		onClose: n.untrackConn,
	}
	shouldTryMap := false
	n.mu.Lock()
	n.conns[ua.Port] = tc
	if !n.relayOnly && n.mapper != nil && !n.mapped[ua.Port] && len(n.mappings) < maxNATMappingsPerNet {
		n.mapped[ua.Port] = true
		shouldTryMap = true
	}
	n.mu.Unlock()

	if shouldTryMap {
		n.tryMapPort(tc)
	}
	return tc, nil
}

func (n *punchNet) tryMapPort(tc *trackedUDPConn) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	mapping, err := n.mapper.MapUDPQuick(ctx, tc.ip, tc.port, 10*time.Minute)
	if err != nil {
		return
	}
	n.mu.Lock()
	n.mappings = append(n.mappings, mapping)
	n.mu.Unlock()
	if n.log != nil {
		n.log.Info("natmap port mapped", "method", mapping.Method, "external_ip", mapping.ExternalIP.String(), "external_port", mapping.ExternalPort, "internal_port", mapping.InternalPort)
	}
	if n.onMapped != nil {
		n.onMapped(mapping, tc.ip)
	}
}

func (n *punchNet) untrackConn(tc *trackedUDPConn) {
	n.mu.Lock()
	if existing, ok := n.conns[tc.port]; ok && existing == tc {
		delete(n.conns, tc.port)
	}
	n.mu.Unlock()
}

func (n *punchNet) punchSockets(preferredPort int) []*trackedUDPConn {
	n.mu.Lock()
	defer n.mu.Unlock()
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

func (n *punchNet) closeMappings() {
	n.mu.Lock()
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

	mu              sync.Mutex
	hint            NATHint
	localSrflxPort  int
	localSrflxReady chan struct{}
	localReadyOnce  sync.Once
	seenTargets     map[string]struct{}
}

func newHardNATPuncher(pn *punchNet, cfg PunchConfig, hint NATHint, logger *slog.Logger) *hardNATPuncher {
	ctx, cancel := context.WithCancel(context.Background())
	return &hardNATPuncher{
		net:             pn,
		cfg:             cfg.withDefaults(),
		hint:            normalizeNATHint(hint),
		log:             logger,
		ctx:             ctx,
		cancel:          cancel,
		localSrflxReady: make(chan struct{}),
		seenTargets:     make(map[string]struct{}),
	}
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
	if h == nil || relatedPort <= 0 {
		return
	}
	h.mu.Lock()
	if h.localSrflxPort == 0 {
		h.localSrflxPort = relatedPort
	}
	h.mu.Unlock()
	h.localReadyOnce.Do(func() {
		close(h.localSrflxReady)
	})
}

func (h *hardNATPuncher) ObserveRemoteSrflx(ip net.IP, port int) {
	if h == nil || h.net == nil || !isPublicUnicastIPv4(ip) || port <= 0 || port > 65535 {
		return
	}
	select {
	case <-h.ctx.Done():
		return
	default:
	}

	key := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	h.mu.Lock()
	if _, exists := h.seenTargets[key]; exists || len(h.seenTargets) >= maxPunchTargets {
		h.mu.Unlock()
		return
	}
	h.seenTargets[key] = struct{}{}
	h.mu.Unlock()

	h.wg.Add(1)
	go h.runTarget(append(net.IP(nil), ip.To4()...), port)
}

func (h *hardNATPuncher) runTarget(remoteIP net.IP, basePort int) {
	defer h.wg.Done()

	h.mu.Lock()
	hint := h.hint
	h.mu.Unlock()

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
	h.mu.Unlock()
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

	waves := []struct {
		num   int
		delay time.Duration
	}{
		{num: 1, delay: 0},
		{num: 2, delay: maxDuration(0, h.cfg.Wave2Delay-initialDelay)},
		{num: 3, delay: maxDuration(0, h.cfg.Wave3Delay-maxDuration(initialDelay, h.cfg.Wave2Delay))},
		{num: 4, delay: maxDuration(0, h.cfg.Wave4Delay-maxDuration(initialDelay, h.cfg.Wave3Delay))},
	}

	payload := []byte(punchPayloadTag)
	for _, w := range waves {
		if w.delay > 0 && !sleepCtx(h.ctx, w.delay) {
			return
		}
		h.mu.Lock()
		preferred = h.localSrflxPort
		hint = h.hint
		h.mu.Unlock()

		sockets := h.net.punchSockets(preferred)
		if len(sockets) == 0 {
			return
		}
		ports := buildPunchPortsForHint(basePort, w.num, hint)
		if h.log != nil {
			h.log.Info("hard-nat punch wave", "wave", w.num, "remote_ip", remoteIP.String(), "base_port", basePort, "ports", len(ports), "sockets", len(sockets), "peer_nat", hint.PeerType, "peer_step", hint.PeerPortStep)
		}
		for _, port := range ports {
			select {
			case <-h.ctx.Done():
				return
			default:
			}
			dst := &net.UDPAddr{IP: remoteIP, Port: port}
			for _, sock := range sockets {
				_, _ = sock.WriteToUDP(payload, dst)
			}
			if !sleepCtx(h.ctx, h.cfg.PacketInterval) {
				return
			}
		}
	}
}

func (h *hardNATPuncher) Cancel() {
	if h == nil {
		return
	}
	h.cancel()
}

func (h *hardNATPuncher) Stop() {
	if h == nil {
		return
	}
	h.cancel()
	h.wg.Wait()
}

type portListBuilder struct {
	seen map[int]struct{}
	out  []int
	cap  int
}

func newPortListBuilder(basePort, maxPorts int) *portListBuilder {
	return &portListBuilder{
		seen: map[int]struct{}{basePort: {}},
		out:  make([]int, 0, min(maxPorts, 160)),
		cap:  maxPorts,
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
	for attempts := n * 2; attempts > 0 && n > 0 && len(b.out) < b.cap; attempts-- {
		before := len(b.out)
		b.add(1024 + rand.IntN(65535-1024+1))
		if len(b.out) > before {
			n--
		}
	}
}

func buildPunchPorts(basePort, wave int) []int {
	if basePort <= 0 || basePort > 65535 {
		return nil
	}
	b := newPortListBuilder(basePort, 256)
	switch wave {
	case 1:
		// Interleave upward and downward predictions around the STUN-mapped port.
		b.addRangeInterleaved(basePort+1, 64, basePort-1, 16)
	case 2:
		b.addRangeInterleaved(basePort+65, 128, basePort-17, 16)
	case 3:
		b.addRangeInterleaved(basePort+1, 64, 0, 0)
		b.addRandom(64)
	default:
		b.addRangeInterleaved(basePort+1, 96, 0, 0)
		b.addRandom(64)
	}
	return b.out
}

func buildPunchPortsForHint(basePort, wave int, hint NATHint) []int {
	if basePort <= 0 || basePort > 65535 {
		return nil
	}
	h := normalizeNATHint(hint)
	b := newPortListBuilder(basePort, 256)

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
			b.addStride(basePort, step, 1, 48)
			b.addRandom(64)
		default:
			b.addStride(basePort, step, 1, 64)
			b.addRandom(64)
		}
		return b.out

	case h.PeerType == protocol.NATTypeSymmetricRandom:
		switch wave {
		case 1:
			b.addRangeInterleaved(basePort+1, 16, basePort-1, 8)
			b.addRandom(80)
		default:
			b.addRandom(128)
		}
		return b.out

	default:
		return buildPunchPorts(basePort, wave)
	}
}

func parseCandidateEndpoint(raw string) (typ, proto string, ip net.IP, port int, ok bool) {
	fields := strings.Fields(raw)
	if len(fields) < 8 {
		return "", "", nil, 0, false
	}
	proto = strings.ToLower(fields[2])
	ip = net.ParseIP(strings.Trim(fields[4], "[]"))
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
