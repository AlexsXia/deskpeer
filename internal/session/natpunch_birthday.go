package session

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"

	"syngnat.top/deskpeer/internal/protocol"
)

const (
	defaultBirthdaySockets = 512
	bridgedPacketBufSize   = 8192
	bridgeRxQueueSize      = 512
	stunBindingRequest     = uint16(0x0001)
)

var bridgedBufPool = sync.Pool{
	New: func() any {
		return make([]byte, bridgedPacketBufSize)
	},
}

type bridgedRoute struct {
	remoteIP   [4]byte
	remotePort int
	conn       transport.UDPConn
}

func (r *bridgedRoute) matchesUDPAddr(addr *net.UDPAddr) bool {
	if r == nil || addr == nil || addr.Port != r.remotePort {
		return false
	}
	ip4 := addr.IP.To4()
	if ip4 == nil {
		return false
	}
	return ip4[0] == r.remoteIP[0] && ip4[1] == r.remoteIP[1] && ip4[2] == r.remoteIP[2] && ip4[3] == r.remoteIP[3]
}

func (r *bridgedRoute) matchesAddr(addr net.Addr) bool {
	ua, ok := addr.(*net.UDPAddr)
	return ok && r.matchesUDPAddr(ua)
}

type bridgedPacket struct {
	buf  []byte
	n    int
	addr *net.UDPAddr
}

func isTimeoutErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func cloneUDPAddr(addr *net.UDPAddr) *net.UDPAddr {
	if addr == nil {
		return nil
	}
	ipCopy := append(net.IP(nil), addr.IP...)
	return &net.UDPAddr{
		IP:   ipCopy,
		Port: addr.Port,
		Zone: addr.Zone,
	}
}

func (c *trackedUDPConn) adoptBridge(remoteIP net.IP, remotePort int, winConn transport.UDPConn, firstPkt []byte, firstAddr *net.UDPAddr) bool {
	if c == nil || winConn == nil || remotePort <= 0 || remotePort > 65535 {
		return false
	}
	ip4 := remoteIP.To4()
	if ip4 == nil {
		return false
	}

	c.bridgeMu.Lock()
	if c.closed.Load() || c.bridge.Load() != nil {
		c.bridgeMu.Unlock()
		return false
	}
	configureUDPConnBuffers(winConn)
	rx := make(chan bridgedPacket, bridgeRxQueueSize)
	c.bridgeRx = rx
	route := &bridgedRoute{
		remoteIP:   [4]byte{ip4[0], ip4[1], ip4[2], ip4[3]},
		remotePort: remotePort,
		conn:       winConn,
	}
	c.bridge.Store(route)
	c.bridgeReady.Store(true)

	if len(firstPkt) > 0 && firstAddr != nil {
		buf := bridgedBufPool.Get().([]byte)
		if len(firstPkt) > len(buf) {
			buf = make([]byte, len(firstPkt))
		}
		n := copy(buf, firstPkt)
		select {
		case rx <- bridgedPacket{buf: buf, n: n, addr: cloneUDPAddr(firstAddr)}:
		default:
			bridgedBufPool.Put(buf)
		}
	}
	c.bridgeMu.Unlock()

	go c.pumpConnIntoBridge(winConn, rx)
	_ = c.UDPConn.SetReadDeadline(time.Now())
	return true
}

func (c *trackedUDPConn) startOrigPumpOnce() {
	if c == nil || c.closed.Load() || c.activeDirect.Load() != 0 {
		return
	}
	c.origPumpOnce.Do(func() {
		c.bridgeMu.Lock()
		closed := c.closed.Load()
		rx := c.bridgeRx
		c.bridgeMu.Unlock()
		if closed || rx == nil {
			return
		}
		// readBridged enforces userReadDeadline on the channel read, so keep the
		// underlying socket clear of stale wake deadlines.
		_ = c.UDPConn.SetReadDeadline(time.Time{})
		go c.pumpConnIntoBridge(c.UDPConn, rx)
	})
}

func (c *trackedUDPConn) pumpConnIntoBridge(conn transport.UDPConn, rx chan bridgedPacket) {
	for {
		buf := bridgedBufPool.Get().([]byte)
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			bridgedBufPool.Put(buf)
			if isTimeoutErr(err) && !c.closed.Load() {
				_ = conn.SetReadDeadline(time.Time{})
				continue
			}
			return
		}
		if n <= 0 || addr == nil {
			bridgedBufPool.Put(buf)
			continue
		}
		pkt := bridgedPacket{
			buf:  buf,
			n:    n,
			addr: cloneUDPAddr(addr),
		}
		select {
		case <-c.closedCh:
			bridgedBufPool.Put(buf)
			return
		case rx <- pkt:
		default:
			bridgedBufPool.Put(buf)
		}
	}
}

func (c *trackedUDPConn) readBridged(b []byte) (int, *net.UDPAddr, error) {
	c.startOrigPumpOnce()
	c.bridgeMu.Lock()
	rx := c.bridgeRx
	c.bridgeMu.Unlock()
	if rx == nil {
		return 0, nil, net.ErrClosed
	}

	for {
		c.bridgeMu.Lock()
		dl := c.userReadDeadline
		notifyCh := c.deadlineNotify
		c.bridgeMu.Unlock()

		var timer *time.Timer
		var deadlineCh <-chan time.Time
		if !dl.IsZero() {
			wait := time.Until(dl)
			if wait <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(wait)
			deadlineCh = timer.C
		}

		select {
		case <-c.closedCh:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, net.ErrClosed
		case <-notifyCh:
			if timer != nil {
				timer.Stop()
			}
			continue
		case <-deadlineCh:
			return 0, nil, os.ErrDeadlineExceeded
		case pkt := <-rx:
			if timer != nil {
				timer.Stop()
			}
			n := copy(b, pkt.buf[:pkt.n])
			bridgedBufPool.Put(pkt.buf)
			if c.net != nil && c.net.handleInboundPacket(b[:n], pkt.addr) {
				continue
			}
			return n, pkt.addr, nil
		}
	}
}

func (h *hardNATPuncher) shouldRunBirthdayPunch(hint NATHint) (bool, time.Duration, int) {
	if h == nil {
		return false, 0, 0
	}
	count := h.cfg.BirthdaySockets
	if count < 0 {
		return false, 0, 0
	}
	if count == 0 {
		count = defaultBirthdaySockets
	}
	switch hint.LocalType {
	case protocol.NATTypeSymmetricRandom:
		if hint.PeerType == protocol.NATTypeCone || hint.PeerType == "" || hint.PeerType == protocol.NATTypeUnknown {
			return true, h.cfg.InitialDelay, count
		}
	case protocol.NATTypeSymmetricSequential:
		if hint.PeerType == protocol.NATTypeCone || hint.PeerType == "" || hint.PeerType == protocol.NATTypeUnknown {
			return true, h.cfg.Wave2Delay, min(count, 128)
		}
	}
	return false, 0, 0
}

func (h *hardNATPuncher) reserveBirthdaySocketCount(hint NATHint) (bool, time.Duration, int) {
	return h.reserveBirthdaySocketCountForIP(hint, "")
}

func (h *hardNATPuncher) reserveBirthdaySocketCountForIP(hint NATHint, remoteIP string) (bool, time.Duration, int) {
	run, delay, count := h.shouldRunBirthdayPunch(hint)
	if !run {
		return false, 0, 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if remoteIP == "" {
		if h.birthdayTargetsLaunched >= 2 {
			return false, 0, 0
		}
		h.birthdayTargetsLaunched++
		if h.birthdayTargetsLaunched == 2 && count > 128 {
			count = 128
		}
		return true, delay, count
	}
	if h.birthdayTargetIPs == nil {
		h.birthdayTargetIPs = make(map[string]int)
	}
	ipCount := h.birthdayTargetIPs[remoteIP]
	if ipCount >= 2 || h.birthdayTargetsLaunched >= 3 {
		return false, 0, 0
	}
	// Reserve the 3rd launch exclusively for a distinct remote WAN IP so a
	// multi-WAN peer advertising 2+ ports on IP1 cannot starve IP2.
	if h.birthdayTargetsLaunched == 2 && ipCount > 0 {
		return false, 0, 0
	}
	h.birthdayTargetIPs[remoteIP] = ipCount + 1
	h.birthdayTargetsLaunched++
	switch h.birthdayTargetsLaunched {
	case 2:
		if ipCount == 0 && count > 192 {
			count = 192
		} else if ipCount > 0 && count > 128 {
			count = 128
		}
	case 3:
		if count > 192 {
			count = 192
		}
	}
	return true, delay, count
}

type birthdaySocketState struct {
	sock transport.UDPConn
	mu   sync.Mutex
	txs  [][12]byte
}

func (s *birthdaySocketState) recordTx(txID [12]byte) {
	s.mu.Lock()
	if len(s.txs) >= 8 {
		s.txs = s.txs[1:]
	}
	s.txs = append(s.txs, txID)
	s.mu.Unlock()
}

func (s *birthdaySocketState) hasTx(txID [12]byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, candidate := range s.txs {
		if candidate == txID {
			return true
		}
	}
	return false
}

func classifyBirthdayInbound(pkt []byte, localPwd string, state *birthdaySocketState) (matched bool, injectFirstPkt bool) {
	if len(pkt) < 20 {
		return false, false
	}
	if binary.BigEndian.Uint32(pkt[4:8]) != stunMagicCookie {
		return false, false
	}
	msgType := binary.BigEndian.Uint16(pkt[0:2])
	switch msgType {
	case stunBindingRequest:
		if localPwd == "" {
			return false, false
		}
		msg := &stun.Message{Raw: append([]byte(nil), pkt...)}
		if err := msg.Decode(); err != nil {
			return false, false
		}
		if err := stun.NewShortTermIntegrity(localPwd).Check(msg); err != nil {
			return false, false
		}
		return true, true
	case stunBindingSuccess:
		if state == nil {
			return false, false
		}
		var txID [12]byte
		copy(txID[:], pkt[8:20])
		if state.hasTx(txID) {
			return true, false
		}
	}
	return false, false
}

func (h *hardNATPuncher) runBirthdayPunch(remoteIP net.IP, basePort int, startDelay time.Duration, socketCount int) {
	defer h.wg.Done()

	if startDelay > 0 && !sleepCtx(h.ctx, startDelay) {
		return
	}

	h.mu.Lock()
	preferred := h.localSrflxPort
	hasCreds := h.hasICECredsLocked()
	h.mu.Unlock()

	if preferred == 0 {
		waitTimer := time.NewTimer(900 * time.Millisecond)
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

	h.mu.Lock()
	preferred = h.localSrflxPort
	localUfrag := h.localUfrag
	localPwd := h.localPwd
	remoteUfrag := h.remoteUfrag
	remotePwd := h.remotePwd
	stunReady := h.hasICECredsLocked()
	h.mu.Unlock()
	if !stunReady || h.ctx.Err() != nil {
		return
	}

	primary := h.net.selectPrimarySocketForTarget(preferred, h.localSrflxPortsSnapshot(), remoteIP, basePort)
	if primary == nil || primary.ip == nil {
		return
	}

	states := make([]*birthdaySocketState, 0, socketCount)
	bindAddr := &net.UDPAddr{IP: append(net.IP(nil), primary.ip...), Port: 0}
	for i := 0; i < socketCount; i++ {
		if h.ctx.Err() != nil {
			break
		}
		// Call base Net.ListenUDP directly so birthday sockets skip 4 MiB buffers,
		// NAT-PMP/UPnP port mapping, and Pion tracked socket registration.
		sock, err := h.net.Net.ListenUDP("udp4", bindAddr)
		if err != nil {
			break
		}
		states = append(states, &birthdaySocketState{sock: sock})
	}
	if len(states) == 0 {
		return
	}

	if h.log != nil {
		h.log.Info("hard-nat birthday punch started", "remote_ip", remoteIP.String(), "remote_port", basePort, "sockets", len(states))
	}

	birthdayCtx, birthdayCancel := context.WithCancel(h.ctx)
	var winOnce sync.Once
	var closeMu sync.Mutex
	winnerIdx := -1
	losersClosed := false
	closeLosers := func() {
		closeMu.Lock()
		if losersClosed {
			closeMu.Unlock()
			return
		}
		losersClosed = true
		winner := winnerIdx
		closeMu.Unlock()
		for i, st := range states {
			if i == winner || st == nil || st.sock == nil {
				continue
			}
			_ = st.sock.Close()
		}
	}

	var readWG sync.WaitGroup
	var watcherWG sync.WaitGroup
	watcherWG.Add(1)
	go func() {
		defer watcherWG.Done()
		<-birthdayCtx.Done()
		closeLosers()
	}()

	defer func() {
		birthdayCancel()
		closeLosers()
		readWG.Wait()
		watcherWG.Wait()
	}()

	for idx, st := range states {
		readWG.Add(1)
		go func(i int, state *birthdaySocketState) {
			defer readWG.Done()
			buf := make([]byte, 2048)
			for {
				n, src, err := state.sock.ReadFromUDP(buf)
				if err != nil {
					return
				}
				if src == nil || !src.IP.Equal(remoteIP) || src.Port != basePort {
					continue
				}
				matched, injectFirst := classifyBirthdayInbound(buf[:n], localPwd, state)
				if !matched {
					continue
				}
				wonHere := false
				winOnce.Do(func() {
					closeMu.Lock()
					if losersClosed || birthdayCtx.Err() != nil {
						closeMu.Unlock()
						return
					}
					var firstPkt []byte
					if injectFirst {
						firstPkt = append([]byte(nil), buf[:n]...)
					}
					if primary.adoptBridge(remoteIP, basePort, state.sock, firstPkt, src) {
						winnerIdx = i
						wonHere = true
						if h.log != nil {
							h.log.Info("hard-nat birthday socket bridged", "remote_ip", remoteIP.String(), "remote_port", basePort, "socket_index", i, "inbound_request", injectFirst)
						}
					}
					closeMu.Unlock()
					birthdayCancel()
				})
				if wonHere {
					return
				}
				if birthdayCtx.Err() != nil {
					return
				}
			}
		}(idx, st)
	}

	birthdayStart := time.Now()
	dst := &net.UDPAddr{IP: append(net.IP(nil), remoteIP...), Port: basePort}
	sendInterval := h.cfg.PacketInterval
	if sendInterval > 2*time.Millisecond {
		sendInterval = 2 * time.Millisecond
	}
	controlling := h.controlling.Load()
	sendBurst := func() bool {
		for _, st := range states {
			if birthdayCtx.Err() != nil {
				return false
			}
			pkt, txID, ok := buildSTUNPunchPacketWithOptions(localUfrag, remoteUfrag, remotePwd, controlling, punchPrflxPriority, h.tieBreaker)
			if !ok {
				continue
			}
			st.recordTx(txID)
			_, _ = st.sock.WriteToUDP(pkt, dst)
			if !sleepCtx(birthdayCtx, sendInterval) {
				return false
			}
		}
		return true
	}

	if !sendBurst() {
		return
	}

	// Keep short-TTL Symmetric NAT mappings alive across later scanner waves.
	for _, targetDelay := range []time.Duration{h.cfg.Wave3Delay, h.cfg.Wave5Delay} {
		relTarget := maxDuration(0, targetDelay-startDelay)
		if wait := time.Until(birthdayStart.Add(relTarget)); wait > 0 && !sleepCtx(birthdayCtx, wait) {
			return
		}
		if !sendBurst() {
			return
		}
	}
	<-birthdayCtx.Done()
}
