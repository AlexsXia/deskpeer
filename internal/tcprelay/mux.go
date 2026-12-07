package tcprelay

import (
	"errors"
	"net"
	"sync"
	"time"
)

const (
	DefaultMuxMaxConcurrentPeeks = 128
	DefaultMuxPeekTimeout        = 5 * time.Second
	muxAcceptQueueSize           = 128
)

// MuxOptions customizes MuxListener slowloris protection bounds.
type MuxOptions struct {
	MaxConcurrentPeeks int
	PeekTimeout        time.Duration
}

// MuxListener demultiplexes HTTP/WebSocket traffic and STUN/TURN traffic on a
// single TCP or TLS net.Listener without requiring an extra port.
type MuxListener struct {
	base        net.Listener
	peekSem     chan struct{}
	peekTimeout time.Duration

	httpSub *muxSubListener
	turnSub *muxSubListener

	closedCh  chan struct{}
	doneCh    chan struct{}
	closeOnce sync.Once
	peekWG    sync.WaitGroup

	activeMu     sync.Mutex
	activeClosed bool
	activePeeks  map[net.Conn]struct{}
}

// NewMuxListener wraps base (plain TCP or tls.NewListener) with default
// slowloris protection (128 concurrent peeks, 5s peek read deadline).
func NewMuxListener(base net.Listener) *MuxListener {
	return NewMuxListenerWithOptions(base, MuxOptions{})
}

// NewMuxListenerWithOptions wraps base with explicit peek concurrency and timeout.
func NewMuxListenerWithOptions(base net.Listener, opts MuxOptions) *MuxListener {
	maxPeeks := opts.MaxConcurrentPeeks
	if maxPeeks <= 0 {
		maxPeeks = DefaultMuxMaxConcurrentPeeks
	}
	timeout := opts.PeekTimeout
	if timeout <= 0 {
		timeout = DefaultMuxPeekTimeout
	}
	m := &MuxListener{
		base:        base,
		peekSem:     make(chan struct{}, maxPeeks),
		peekTimeout: timeout,
		closedCh:    make(chan struct{}),
		doneCh:      make(chan struct{}),
		activePeeks: make(map[net.Conn]struct{}),
	}
	m.httpSub = newMuxSubListener(base.Addr(), m.doneCh)
	m.turnSub = newMuxSubListener(base.Addr(), m.doneCh)
	go m.acceptLoop()
	return m
}

// HTTPListener returns the sub-listener receiving HTTP and WebSocket connections.
func (m *MuxListener) HTTPListener() net.Listener {
	return m.httpSub
}

// TURNListener returns the sub-listener receiving STUN/TURN connections.
func (m *MuxListener) TURNListener() net.Listener {
	return m.turnSub
}

// Addr returns the underlying listener's network address.
func (m *MuxListener) Addr() net.Addr {
	return m.base.Addr()
}

// Close closes the underlying listener, cancels any in-flight peeks, and shuts
// down both sub-listeners cleanly.
func (m *MuxListener) Close() error {
	var closeErr error
	m.closeOnce.Do(func() {
		close(m.closedCh)
		closeErr = m.base.Close()
		m.abortActivePeeks()
		_ = m.httpSub.Close()
		_ = m.turnSub.Close()
		<-m.doneCh
		m.peekWG.Wait()
	})
	return closeErr
}

func (m *MuxListener) abortActivePeeks() {
	m.activeMu.Lock()
	m.activeClosed = true
	conns := make([]net.Conn, 0, len(m.activePeeks))
	for c := range m.activePeeks {
		conns = append(conns, c)
	}
	clear(m.activePeeks)
	m.activeMu.Unlock()
	for _, c := range conns {
		_ = c.SetReadDeadline(time.Now())
		_ = c.Close()
	}
}

func (m *MuxListener) trackPeek(c net.Conn) bool {
	m.activeMu.Lock()
	defer m.activeMu.Unlock()
	if m.activeClosed {
		return false
	}
	m.activePeeks[c] = struct{}{}
	return true
}

func (m *MuxListener) untrackPeek(c net.Conn) {
	m.activeMu.Lock()
	delete(m.activePeeks, c)
	m.activeMu.Unlock()
}

func (m *MuxListener) acceptLoop() {
	defer close(m.doneCh)
	for {
		conn, err := m.base.Accept()
		if err != nil {
			select {
			case <-m.closedCh:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			return
		}

		select {
		case <-m.closedCh:
			_ = conn.Close()
			return
		case m.peekSem <- struct{}{}:
			m.peekWG.Add(1)
			go m.peekAndRoute(conn)
		}
	}
}

func (m *MuxListener) peekAndRoute(conn net.Conn) {
	defer func() {
		<-m.peekSem
		m.peekWG.Done()
	}()

	if !m.trackPeek(conn) {
		_ = conn.Close()
		return
	}
	tracked := true
	untrack := func() {
		if tracked {
			tracked = false
			m.untrackPeek(conn)
		}
	}
	defer untrack()

	_ = conn.SetReadDeadline(time.Now().Add(m.peekTimeout))

	var buf [8]byte
	n, err := conn.Read(buf[:1])
	if n == 0 {
		_ = conn.Close()
		return
	}

	// RFC 5389 Section 6: STUN/TURN messages ALWAYS start with top two bits 00.
	// HTTP/1.1 methods ('G','P','H','D','O','C','T' = 0x43..0x54) and HTTP/2
	// preface ('P' = 0x50) all have (b0 & 0xC0) != 0x00 and route immediately
	// on byte 1 with zero extra read wait.
	if (buf[0] & 0xC0) != 0x00 {
		_ = conn.SetReadDeadline(time.Time{})
		untrack()
		m.dispatch(m.httpSub, newPrefixedConn(conn, buf[:1]))
		return
	}

	total := n
	for total < len(buf) && err == nil {
		var k int
		k, err = conn.Read(buf[total:])
		total += k
	}
	if total == 0 {
		_ = conn.Close()
		return
	}
	if total < len(buf) && err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			_ = conn.Close()
			return
		}
	}

	_ = conn.SetReadDeadline(time.Time{})
	untrack()
	wrapped := newPrefixedConn(conn, buf[:total])
	if total == 8 &&
		buf[4] == 0x21 &&
		buf[5] == 0x12 &&
		buf[6] == 0xA4 &&
		buf[7] == 0x42 {
		m.dispatch(m.turnSub, wrapped)
		return
	}
	m.dispatch(m.httpSub, wrapped)
}

func (m *MuxListener) dispatch(sub *muxSubListener, conn net.Conn) {
	select {
	case <-m.closedCh:
		_ = conn.Close()
	case <-sub.closedCh:
		_ = conn.Close()
	case sub.ch <- conn:
		// Guard against race with sub.Close() draining the channel.
		select {
		case <-sub.closedCh:
			sub.drain()
		default:
		}
	}
}

type muxSubListener struct {
	addr       net.Addr
	parentDone <-chan struct{}
	ch         chan net.Conn
	closedCh   chan struct{}
	closeOnce  sync.Once
}

func newMuxSubListener(addr net.Addr, parentDone <-chan struct{}) *muxSubListener {
	return &muxSubListener{
		addr:       addr,
		parentDone: parentDone,
		ch:         make(chan net.Conn, muxAcceptQueueSize),
		closedCh:   make(chan struct{}),
	}
}

func (l *muxSubListener) Accept() (net.Conn, error) {
	select {
	case <-l.closedCh:
		return nil, net.ErrClosed
	case <-l.parentDone:
		select {
		case conn := <-l.ch:
			return conn, nil
		default:
			return nil, net.ErrClosed
		}
	case conn := <-l.ch:
		return conn, nil
	}
}

func (l *muxSubListener) Close() error {
	l.closeOnce.Do(func() {
		close(l.closedCh)
		l.drain()
	})
	return nil
}

func (l *muxSubListener) drain() {
	for {
		select {
		case c := <-l.ch:
			_ = c.Close()
		default:
			return
		}
	}
}

func (l *muxSubListener) Addr() net.Addr {
	return l.addr
}

type prefixedConn struct {
	net.Conn
	mu     sync.Mutex
	prefix []byte
}

func newPrefixedConn(conn net.Conn, prefix []byte) *prefixedConn {
	buf := make([]byte, len(prefix))
	copy(buf, prefix)
	return &prefixedConn{
		Conn:   conn,
		prefix: buf,
	}
}

func (c *prefixedConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		if len(c.prefix) == 0 {
			c.prefix = nil
		}
		c.mu.Unlock()
		return n, nil
	}
	c.mu.Unlock()
	return c.Conn.Read(p)
}

func (c *prefixedConn) Unwrap() net.Conn {
	return c.Conn
}
