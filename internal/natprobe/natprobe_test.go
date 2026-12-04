package natprobe

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type mockSTUNServer struct {
	conn *net.UDPConn
	addr string
	stop chan struct{}
}

func startMockSTUNServer(t *testing.T, mapper func(src *net.UDPAddr, call int) (net.IP, int), useMappedAttr bool) *mockSTUNServer {
	t.Helper()
	return startMockSTUNServerOnAddr(t, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}, mapper, useMappedAttr)
}

func startMockSTUNServerOnAddr(t *testing.T, listenAddr *net.UDPAddr, mapper func(src *net.UDPAddr, call int) (net.IP, int), useMappedAttr bool) *mockSTUNServer {
	t.Helper()
	conn, err := net.ListenUDP("udp4", listenAddr)
	if err != nil {
		t.Fatal(err)
	}
	s := &mockSTUNServer{
		conn: conn,
		addr: conn.LocalAddr().String(),
		stop: make(chan struct{}),
	}
	var calls atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			select {
			case <-s.stop:
				return
			default:
			}
			_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}
			if n < stunHeaderSize || binary.BigEndian.Uint16(buf[0:2]) != stunBindingRequest {
				continue
			}
			call := int(calls.Add(1))
			ip, port := mapper(src, call)
			if ip == nil || port <= 0 {
				continue
			}
			resp := encodeMockBindingResponse(buf[8:20], ip.To4(), port, useMappedAttr)
			_, _ = conn.WriteToUDP(resp, src)
		}
	}()
	t.Cleanup(func() {
		close(s.stop)
		_ = conn.Close()
	})
	return s
}

func findDistinctLocalIPv4(t *testing.T) net.IP {
	t.Helper()
	if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: 0}); err == nil {
		_ = c.Close()
		return net.IPv4(127, 0, 0, 2)
	}
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok || ipNet.IP == nil {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
					continue
				}
				if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip4, Port: 0}); err == nil {
					_ = c.Close()
					return append(net.IP(nil), ip4...)
				}
			}
		}
	}
	return nil
}

func listenConsecutiveLoopbackPorts(t *testing.T) (*net.UDPConn, *net.UDPConn) {
	t.Helper()
	for i := 0; i < 64; i++ {
		c1, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
		if err != nil {
			t.Fatal(err)
		}
		p1 := c1.LocalAddr().(*net.UDPAddr).Port
		if p1 >= 65535 {
			_ = c1.Close()
			continue
		}
		c2, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p1 + 1})
		if err != nil {
			_ = c1.Close()
			continue
		}
		return c1, c2
	}
	t.Fatal("failed to allocate consecutive loopback UDP ports")
	return nil, nil
}

func encodeMockBindingResponse(txID []byte, ip4 net.IP, port int, useMappedAttr bool) []byte {
	pkt := make([]byte, stunHeaderSize+12)
	binary.BigEndian.PutUint16(pkt[0:2], stunBindingSuccess)
	binary.BigEndian.PutUint16(pkt[2:4], 12)
	binary.BigEndian.PutUint32(pkt[4:8], stunMagicCookie)
	copy(pkt[8:20], txID)
	pkt[24] = 0x00
	pkt[25] = 0x01
	if useMappedAttr {
		binary.BigEndian.PutUint16(pkt[20:22], attrMappedAddress)
		binary.BigEndian.PutUint16(pkt[22:24], 8)
		binary.BigEndian.PutUint16(pkt[26:28], uint16(port))
		copy(pkt[28:32], ip4)
	} else {
		binary.BigEndian.PutUint16(pkt[20:22], attrXORMappedAddress)
		binary.BigEndian.PutUint16(pkt[22:24], 8)
		binary.BigEndian.PutUint16(pkt[26:28], uint16(port)^uint16(stunMagicCookie>>16))
		pkt[28] = ip4[0] ^ 0x21
		pkt[29] = ip4[1] ^ 0x12
		pkt[30] = ip4[2] ^ 0xa4
		pkt[31] = ip4[3] ^ 0x42
	}
	return pkt
}

func TestProbeCone(t *testing.T) {
	pub := net.IPv4(198, 51, 100, 10)
	s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 40001 }, false)
	s2 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 40001 }, true)

	res := Probe(context.Background(), s1.addr, s2.addr)
	if res.Type != TypeCone || res.PortStep != 0 || res.PublicIP != pub.String() || res.PrimaryPort != 40001 || res.SecondaryPort != 40001 {
		t.Fatalf("got %+v, want cone 40001", res)
	}
}

func TestProbeSymmetricSequential(t *testing.T) {
	cases := []struct {
		name     string
		p1       int
		p2       int
		p3       int
		wantStep int
	}{
		{name: "plus1", p1: 35000, p2: 35001, p3: 35002, wantStep: 1},
		{name: "plus4", p1: 35000, p2: 35004, p3: 35008, wantStep: 4},
		{name: "minus2", p1: 35010, p2: 35008, p3: 35006, wantStep: -2},
		{name: "noisy_plus2_plus1", p1: 35000, p2: 35002, p3: 35003, wantStep: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pub := net.IPv4(198, 51, 100, 20)
			s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, call int) (net.IP, int) {
				if call == 1 {
					return pub, tc.p1
				}
				return pub, tc.p3
			}, false)
			s2 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, tc.p2 }, false)

			res := Probe(context.Background(), s1.addr, s2.addr)
			if res.Type != TypeSymmetricSequential || res.PortStep != tc.wantStep {
				t.Fatalf("got %+v, want sequential step %d", res, tc.wantStep)
			}
		})
	}
}

func TestProbeSymmetricRandom(t *testing.T) {
	t.Run("large_jumps", func(t *testing.T) {
		pub := net.IPv4(198, 51, 100, 30)
		s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, call int) (net.IP, int) {
			if call == 1 {
				return pub, 15000
			}
			return pub, 49123
		}, false)
		s2 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 28765 }, false)

		res := Probe(context.Background(), s1.addr, s2.addr)
		if res.Type != TypeSymmetricRandom || res.PortStep != 0 || res.IsMultiIP() {
			t.Fatalf("got %+v, want symmetric-random without multi-IP", res)
		}
	})

	t.Run("different_public_ips", func(t *testing.T) {
		s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return net.IPv4(198, 51, 100, 31), 30001 }, false)
		s2 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return net.IPv4(198, 51, 100, 32), 30002 }, false)

		res := Probe(context.Background(), s1.addr, s2.addr)
		if res.Type != TypeSymmetricRandom || res.PortStep != 0 || !res.IsMultiIP() {
			t.Fatalf("got %+v, want symmetric-random with IsMultiIP=true", res)
		}
	})
}

func TestProbeSecondaryTimeoutReturnsUnknown(t *testing.T) {
	pub := net.IPv4(198, 51, 100, 40)
	s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 41000 }, false)
	silentConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer silentConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	res := Probe(ctx, s1.addr, silentConn.LocalAddr().String())
	if res.Type != TypeUnknown {
		t.Fatalf("got %+v, want unknown on secondary timeout", res)
	}
}

func TestResolveSTUNPair(t *testing.T) {
	t.Setenv("DESKPEER_STUN_ALT_ADDR", "")
	p, s, ok := ResolveSTUNPair([]string{"stun:stun.syngnat.top:3478?transport=udp", "turn:turn.syngnat.top:3478"})
	if !ok || p != "stun.syngnat.top:3478" || s != "stun.syngnat.top:3479" {
		t.Fatalf("stun URL pair = %q, %q, %v", p, s, ok)
	}

	p, s, ok = ResolveSTUNPair([]string{"turn:turn.syngnat.top:3478?transport=tcp"})
	if !ok || p != "stun.syngnat.top:3478" || s != "stun.syngnat.top:3479" {
		t.Fatalf("derived turn URL pair = %q, %q, %v", p, s, ok)
	}

	p, s, ok = ResolveSTUNPair([]string{"stun:43.139.148.5:3478", "stun:43.139.148.5:3479", "stun:23.132.252.108:3478"})
	if !ok || p != "43.139.148.5:3478" || s != "23.132.252.108:3478" {
		t.Fatalf("dual-host stun URL pair = %q, %q, %v", p, s, ok)
	}

	t.Setenv("DESKPEER_STUN_ALT_ADDR", "127.0.0.1:9999")
	p, s, ok = ResolveSTUNPair([]string{"stun:example.com"})
	if !ok || p != "example.com:3478" || s != "127.0.0.1:9999" {
		t.Fatalf("override alt pair = %q, %q, %v", p, s, ok)
	}

	if _, _, ok := ResolveSTUNPair(nil); ok {
		t.Fatal("expected false for empty ICE URLs")
	}
}

func TestProberCachingAndConcurrency(t *testing.T) {
	var calls atomic.Int32
	prober := NewProber(func(_ context.Context, _, _ string) Result {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)
		return Result{
			Type:     TypeSymmetricSequential,
			PortStep: 2,
			PublicIP: "198.51.100.55",
			ProbedAt: time.Now(),
		}
	})

	if got := prober.Cached(); got.Type != TypeUnknown {
		t.Fatalf("initial Cached() = %+v, want unknown", got)
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := prober.WarmUp(context.Background(), []string{"stun:stun.syngnat.top:3478"})
			if res.Type != TypeSymmetricSequential || res.PortStep != 2 {
				t.Errorf("unexpected result %+v", res)
			}
		}()
	}
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("probe calls = %d, want 1 deduplicated call", calls.Load())
	}
	if got := prober.Cached(); got.Type != TypeSymmetricSequential || got.PortStep != 2 {
		t.Fatalf("Cached() = %+v", got)
	}
}

func TestDefaultSTUNURLFromServer(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "https://signal.syngnat.top:8443", want: "stun:stun.syngnat.top:3478"},
		{in: "https://43.139.148.5", want: "stun:43.139.148.5:3478"},
		{in: "http://SIGNAL.example.org/ws", want: "stun:stun.example.org:3478"},
		{in: "https://stun.syngnat.top:8443", want: "stun:stun.syngnat.top:3478"},
		{in: "https://example.com:8443", want: "stun:stun.example.com:3478"},
		{in: "https://23.132.252.108:8443", want: "stun:23.132.252.108:3478"},
		{in: "", want: ""},
		{in: "https://:8443", want: ""},
	}
	for _, tc := range cases {
		if got := DefaultSTUNURLFromServer(tc.in); got != tc.want {
			t.Fatalf("DefaultSTUNURLFromServer(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWaitOrCachedBehavior(t *testing.T) {
	t.Run("fresh_cache_returns_immediately", func(t *testing.T) {
		var calls atomic.Int32
		prober := NewProber(func(_ context.Context, _, _ string) Result {
			calls.Add(1)
			return Result{Type: TypeCone, PublicIP: "198.51.100.1", ProbedAt: time.Now()}
		})
		prober.WarmUp(context.Background(), []string{"stun:stun.syngnat.top:3478"})
		res := prober.WaitOrCached(context.Background(), []string{"stun:stun.syngnat.top:3478"}, 20*time.Millisecond)
		if res.Type != TypeCone || calls.Load() != 1 {
			t.Fatalf("got %+v calls=%d, want cone/1", res, calls.Load())
		}
	})

	t.Run("cold_cache_awaits_fast_probe", func(t *testing.T) {
		prober := NewProber(func(_ context.Context, _, _ string) Result {
			time.Sleep(25 * time.Millisecond)
			return Result{Type: TypeSymmetricSequential, PortStep: 3, ProbedAt: time.Now()}
		})
		res := prober.WaitOrCached(context.Background(), []string{"stun:stun.syngnat.top:3478"}, 300*time.Millisecond)
		if res.Type != TypeSymmetricSequential || res.PortStep != 3 {
			t.Fatalf("got %+v, want symmetric-sequential step 3", res)
		}
	})

	t.Run("timeout_falls_back_to_stale_and_populates_bg", func(t *testing.T) {
		doneCh := make(chan struct{})
		prober := NewProber(func(_ context.Context, _, _ string) Result {
			time.Sleep(120 * time.Millisecond)
			defer close(doneCh)
			return Result{Type: TypeSymmetricRandom, PublicIP: "198.51.100.99", ProbedAt: time.Now()}
		})
		prober.mu.Lock()
		prober.hasCache = true
		prober.cached = Result{
			Type:     TypeCone,
			PublicIP: "198.51.100.1",
			ProbedAt: time.Now().Add(-15 * time.Minute),
		}
		prober.mu.Unlock()

		res := prober.WaitOrCached(context.Background(), []string{"stun:stun.syngnat.top:3478"}, 20*time.Millisecond)
		if res.Type != TypeCone {
			t.Fatalf("stale fallback = %+v, want cone", res)
		}
		<-doneCh
		time.Sleep(10 * time.Millisecond)
		if fresh := prober.Cached(); fresh.Type != TypeSymmetricRandom {
			t.Fatalf("background probe did not refresh cache: %+v", fresh)
		}
	})
}

func TestProbeFallsBackWhenSecondaryUnresponsive(t *testing.T) {
	origFallbacks := defaultFallbackSTUNAddrs
	t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })

	silentConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer silentConn.Close()

	t.Run("cone_via_fallback", func(t *testing.T) {
		pub := net.IPv4(198, 51, 100, 77)
		s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 42001 }, false)
		sFallback := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 42001 }, false)
		defaultFallbackSTUNAddrs = []string{sFallback.addr}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		res := Probe(ctx, s1.addr, silentConn.LocalAddr().String())
		if res.Type != TypeCone || res.PublicIP != pub.String() || res.PrimaryPort != 42001 || res.SecondaryPort != 42001 {
			t.Fatalf("got %+v, want cone 42001 via fallback", res)
		}
	})

	t.Run("symmetric_via_fallback", func(t *testing.T) {
		pub := net.IPv4(198, 51, 100, 78)
		s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, call int) (net.IP, int) {
			if call == 1 {
				return pub, 43001
			}
			return pub, 43003
		}, false)
		sFallback := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 43002 }, false)
		defaultFallbackSTUNAddrs = []string{sFallback.addr}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		start := time.Now()
		res := Probe(ctx, s1.addr, silentConn.LocalAddr().String())
		elapsed := time.Since(start)
		if res.Type != TypeSymmetricSequential || res.PortStep != 1 {
			t.Fatalf("got %+v, want symmetric-sequential step 1 via fallback", res)
		}
		if elapsed > 1800*time.Millisecond {
			t.Fatalf("sequential fallback took %s, expected < 1800ms", elapsed)
		}
	})
}

func TestResolveSTUNPairAvoidsDoubleStunAndSupportsPortlessTurn(t *testing.T) {
	t.Setenv("DESKPEER_STUN_ALT_ADDR", "")
	p, s, ok := ResolveSTUNPair([]string{"turn:stun.example.com:3478"})
	if !ok || p != "stun.example.com:3478" || s != "stun.example.com:3479" {
		t.Fatalf("got (%q, %q, %v), want stun.example.com:3478/3479", p, s, ok)
	}
	p, s, ok = ResolveSTUNPair([]string{"turn:turn.example.com?transport=udp"})
	if !ok || p != "stun.example.com:3478" || s != "stun.example.com:3479" {
		t.Fatalf("portless TURN got (%q, %q, %v), want stun.example.com:3478/3479", p, s, ok)
	}
}

func TestProberPreservesLastGoodAndInvalidateForcesReprobe(t *testing.T) {
	var calls atomic.Int32
	var returnUnknown atomic.Bool
	prober := NewProber(func(_ context.Context, _, _ string) Result {
		calls.Add(1)
		if returnUnknown.Load() {
			return Result{Type: TypeUnknown, ProbedAt: time.Now()}
		}
		return Result{Type: TypeCone, PublicIP: "198.51.100.88", ProbedAt: time.Now()}
	})

	urls := []string{"stun:stun.syngnat.top:3478"}
	first := prober.WarmUp(context.Background(), urls)
	if first.Type != TypeCone || calls.Load() != 1 {
		t.Fatalf("first = %+v, calls = %d", first, calls.Load())
	}

	// Simulate expired cache + transient failure: lastGood should still be kept across repeated calls.
	prober.mu.Lock()
	prober.cached.ProbedAt = time.Now().Add(-positiveCacheTTL - time.Minute)
	prober.mu.Unlock()
	returnUnknown.Store(true)
	res := prober.WaitOrCached(context.Background(), urls, 200*time.Millisecond)
	if res.Type != TypeCone || calls.Load() != 2 {
		t.Fatalf("expected stale lastGood fallback Cone after failed refresh, got %+v calls=%d", res, calls.Load())
	}
	resRepeat := prober.WaitOrCached(context.Background(), urls, 200*time.Millisecond)
	if resRepeat.Type != TypeCone || calls.Load() != 2 {
		t.Fatalf("expected repeated stale lastGood fallback during negative cache window, got %+v calls=%d", resRepeat, calls.Load())
	}

	returnUnknown.Store(false)
	prober.Invalidate()
	afterInvalidate := prober.WaitOrCached(context.Background(), urls, 200*time.Millisecond)
	if afterInvalidate.Type != TypeCone || calls.Load() != 3 {
		t.Fatalf("expected fresh probe after Invalidate, got %+v calls=%d", afterInvalidate, calls.Load())
	}
}

func TestProberInvalidatePreventsInflightOverwrite(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var callNum atomic.Int32
	prober := NewProber(func(_ context.Context, _, _ string) Result {
		if callNum.Add(1) == 1 {
			close(started)
			<-release
			return Result{Type: TypeSymmetricRandom, PublicIP: "198.51.100.10", ProbedAt: time.Now()}
		}
		return Result{Type: TypeCone, PublicIP: "198.51.100.20", ProbedAt: time.Now()}
	})

	urls := []string{"stun:stun.syngnat.top:3478"}
	doneFirst := make(chan Result, 1)
	go func() {
		doneFirst <- prober.WarmUp(context.Background(), urls)
	}()
	<-started
	prober.Invalidate()

	fresh := prober.WarmUp(context.Background(), urls)
	if fresh.Type != TypeCone {
		t.Fatalf("fresh WarmUp = %+v, want cone", fresh)
	}
	close(release)
	<-doneFirst

	if cached := prober.Cached(); cached.Type != TypeCone || cached.PublicIP != "198.51.100.20" {
		t.Fatalf("stale inflight overwrote cache after Invalidate: %+v", cached)
	}
}

func TestProbeSecondaryWithRealisticRTT(t *testing.T) {
	origFallbacks := defaultFallbackSTUNAddrs
	t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })

	var fallbackHits atomic.Int32
	sFallback := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) {
		fallbackHits.Add(1)
		return net.IPv4(198, 51, 100, 99), 49999
	}, false)
	defaultFallbackSTUNAddrs = []string{sFallback.addr}

	pub := net.IPv4(198, 51, 100, 60)
	s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return pub, 44001 }, false)
	s2 := startMockSTUNServer(t, func(_ *net.UDPAddr, call int) (net.IP, int) {
		if call == 1 {
			time.Sleep(200 * time.Millisecond)
		}
		return pub, 44001
	}, false)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res := Probe(ctx, s1.addr, s2.addr)
	if res.Type != TypeCone || res.PublicIP != pub.String() || res.PrimaryPort != 44001 || res.SecondaryPort != 44001 {
		t.Fatalf("got %+v, want cone 44001 at 200ms RTT", res)
	}
	if fallbackHits.Load() != 0 {
		t.Fatalf("fallback STUN was called %d times, expected secondary STUN to succeed within budget", fallbackHits.Load())
	}
}

func TestProbeFallbackPrefersMatchingPublicIPOverSplitRoute(t *testing.T) {
	origFallbacks := defaultFallbackSTUNAddrs
	t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })

	silentConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer silentConn.Close()

	directPub := net.IPv4(198, 51, 100, 71)
	proxiedPub := net.IPv4(203, 0, 113, 88)
	s1 := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 45001 }, false)
	sSplitProxy := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return proxiedPub, 55001 }, false)
	sMatching := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 45001 }, false)
	defaultFallbackSTUNAddrs = []string{sSplitProxy.addr, sMatching.addr}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res := Probe(ctx, s1.addr, silentConn.LocalAddr().String())
	if res.Type != TypeCone || res.PublicIP != directPub.String() || res.PrimaryPort != 45001 || res.SecondaryPort != 45001 {
		t.Fatalf("got %+v, want cone %s:45001 (should ignore split-route mismatch when later fallback matches)", res, directPub.String())
	}
}

func TestWarmUpCallerCancellationDoesNotPoisonCache(t *testing.T) {
	prober := NewProber(func(ctx context.Context, _, _ string) Result {
		select {
		case <-time.After(60 * time.Millisecond):
			return Result{Type: TypeCone, PublicIP: "198.51.100.42", ProbedAt: time.Now()}
		case <-ctx.Done():
			return Result{Type: TypeUnknown, ProbedAt: time.Now()}
		}
	})

	ctxCanceled, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	first := prober.WarmUp(ctxCanceled, []string{"stun:stun.example.com:3478"})
	if first.Type != TypeUnknown {
		t.Fatalf("canceled WarmUp returned %+v, want TypeUnknown", first)
	}

	ctxSecond, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	second := prober.WarmUp(ctxSecond, []string{"stun:stun.example.com:3478"})
	if second.Type != TypeCone || second.PublicIP != "198.51.100.42" {
		t.Fatalf("subsequent WarmUp returned %+v, want TypeCone (cache must not be poisoned)", second)
	}
}

func TestProbeSplitTunnelRecoversViaSameHostAltPort(t *testing.T) {
	directPub := net.IPv4(198, 51, 100, 10)
	overseasProxyPub := net.IPv4(203, 0, 113, 99)

	t.Run("adm_same_host_alt_same_port_stays_multi_ip_symmetric", func(t *testing.T) {
		p := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 41000 }, false)
		s := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return overseasProxyPub, 52000 }, false)
		alt := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 41000 }, false)

		pAddr, _ := net.ResolveUDPAddr("udp4", p.addr)
		sAddr, _ := net.ResolveUDPAddr("udp4", s.addr)
		altAddr, _ := net.ResolveUDPAddr("udp4", alt.addr)
		res := probePair(context.Background(), pAddr, sAddr, altAddr, time.Now())
		if res.Type != TypeSymmetricRandom || !res.IsMultiIP() {
			t.Fatalf("got %+v, want TypeSymmetricRandom (same-host alt same port must not misclassify ADM/multi-IP as cone)", res)
		}
	})

	t.Run("split_tunnel_recovers_cone_via_distinct_fallback_host", func(t *testing.T) {
		distinctIP := findDistinctLocalIPv4(t)
		if distinctIP == nil {
			t.Skip("no second local IPv4 address available")
		}
		origFallbacks := defaultFallbackSTUNAddrs
		t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })

		p := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 41000 }, false)
		s := startMockSTUNServerOnAddr(t, &net.UDPAddr{IP: distinctIP, Port: 0}, func(_ *net.UDPAddr, _ int) (net.IP, int) { return overseasProxyPub, 52000 }, false)
		domesticFallback := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 41000 }, false)
		defaultFallbackSTUNAddrs = []string{domesticFallback.addr}

		res := Probe(context.Background(), p.addr, s.addr)
		if res.Type != TypeCone || res.PortStep != 0 || res.IsMultiIP() {
			t.Fatalf("got %+v, want TypeCone via distinct domestic fallback host", res)
		}
	})

	t.Run("multi_ip_cgnat_same_host_alt_port_not_erased_by_fallback", func(t *testing.T) {
		origFallbacks := defaultFallbackSTUNAddrs
		t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })

		var fallbackHits atomic.Int32
		p := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 41000 }, false)
		s := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return overseasProxyPub, 52000 }, false)
		fallback := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) {
			fallbackHits.Add(1)
			return directPub, 41000
		}, false)
		defaultFallbackSTUNAddrs = []string{fallback.addr}

		res := Probe(context.Background(), p.addr, s.addr)
		if res.Type != TypeSymmetricRandom || !res.IsMultiIP() {
			t.Fatalf("got %+v, want TypeSymmetricRandom with IsMultiIP=true when same-IP :3478/:3479 observe different public IPs", res)
		}
		if fallbackHits.Load() != 0 {
			t.Fatalf("fallback STUN was queried %d times for same-IP primary/secondary multi-IP CGNAT", fallbackHits.Load())
		}
	})

	t.Run("split_tunnel_recovers_sequential_symmetric", func(t *testing.T) {
		var reqCount atomic.Int32
		p := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) {
			if reqCount.Add(1) == 1 {
				return directPub, 42000
			}
			return directPub, 42004
		}, false)
		s := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return overseasProxyPub, 52000 }, false)
		alt := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 42002 }, false)

		pAddr, _ := net.ResolveUDPAddr("udp4", p.addr)
		sAddr, _ := net.ResolveUDPAddr("udp4", s.addr)
		altAddr, _ := net.ResolveUDPAddr("udp4", alt.addr)
		res := probePair(context.Background(), pAddr, sAddr, altAddr, time.Now())
		if res.Type != TypeSymmetricSequential || res.PortStep != 2 || res.IsMultiIP() {
			t.Fatalf("got %+v, want TypeSymmetricSequential step 2", res)
		}
	})

	t.Run("genuine_multi_ip_cgnat_remains_symmetric_random", func(t *testing.T) {
		p := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return directPub, 43000 }, false)
		s := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return overseasProxyPub, 53000 }, false)
		alt := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) { return net.IPv4(192, 0, 2, 77), 43001 }, false)

		pAddr, _ := net.ResolveUDPAddr("udp4", p.addr)
		sAddr, _ := net.ResolveUDPAddr("udp4", s.addr)
		altAddr, _ := net.ResolveUDPAddr("udp4", alt.addr)
		res := probePair(context.Background(), pAddr, sAddr, altAddr, time.Now())
		if res.Type != TypeSymmetricRandom || !res.IsMultiIP() {
			t.Fatalf("got %+v, want TypeSymmetricRandom with IsMultiIP=true", res)
		}
	})
}

func TestWaitOrCachedReusesPrimaryHostFallbackAcrossSecondaryChange(t *testing.T) {
	prober := NewProber(func(_ context.Context, primary, secondary string) Result {
		if secondary == "127.0.0.1:9999" {
			return Result{Type: TypeUnknown, ProbedAt: time.Now()}
		}
		return Result{Type: TypeCone, PublicIP: "198.51.100.70", ProbedAt: time.Now()}
	})

	if got := prober.WarmUp(context.Background(), []string{"stun:43.139.148.5:3478", "stun:stun.chat.bilibili.com:3478"}); got.Type != TypeCone {
		t.Fatalf("warm-up = %+v, want TypeCone", got)
	}
	res := prober.WaitOrCached(context.Background(), []string{"stun:43.139.148.5:3478", "stun:127.0.0.1:9999"}, 200*time.Millisecond)
	if res.Type != TypeCone {
		t.Fatalf("WaitOrCached with dead secondary failed to reuse primary host warm result: %+v", res)
	}
}

func TestProbePrimaryAltPortFallbackUpdatesPrimaryAddrForSymmetricNAT(t *testing.T) {
	origFallbackPort := primarySTUNFallbackPort
	origFallbacks := defaultFallbackSTUNAddrs
	t.Cleanup(func() {
		primarySTUNFallbackPort = origFallbackPort
		defaultFallbackSTUNAddrs = origFallbacks
	})

	silentPrimary, altConn := listenConsecutiveLoopbackPorts(t)
	defer silentPrimary.Close()
	primaryPort := silentPrimary.LocalAddr().(*net.UDPAddr).Port
	altPort := altConn.LocalAddr().(*net.UDPAddr).Port
	_ = altConn.Close()

	pub := net.IPv4(198, 51, 100, 81)
	var firstSrcPort atomic.Int32
	altServer := startMockSTUNServerOnAddr(t, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: altPort}, func(src *net.UDPAddr, _ int) (net.IP, int) {
		firstSrcPort.CompareAndSwap(0, int32(src.Port))
		if int32(src.Port) == firstSrcPort.Load() {
			// Same socket hitting altPrimary always maps to 45000 under Symmetric NAT;
			// before the fix, pAddr was not updated so sAddr (= altPrimary) was queried a second
			// time from conn1 and falsely returned Cone.
			return pub, 45000
		}
		// Second local socket (conn2) querying updated pAddr (= altPrimary) gets stride +2.
		return pub, 45004
	}, false)

	fallbackServer := startMockSTUNServer(t, func(_ *net.UDPAddr, _ int) (net.IP, int) {
		return pub, 45002
	}, false)

	primarySTUNFallbackPort = primaryPort
	defaultFallbackSTUNAddrs = []string{fallbackServer.addr}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	res := Probe(ctx, silentPrimary.LocalAddr().String(), altServer.addr)
	if res.Type != TypeSymmetricSequential || res.PortStep != 2 {
		t.Fatalf("got %+v, want TypeSymmetricSequential step 2 (must not misclassify as Cone when primary falls back to port+1)", res)
	}
}

func TestProbeUnresolvableSecondaryUsesSameHostAltPort(t *testing.T) {
	origFallbacks := defaultFallbackSTUNAddrs
	t.Cleanup(func() { defaultFallbackSTUNAddrs = origFallbacks })
	defaultFallbackSTUNAddrs = nil

	c1, c2 := listenConsecutiveLoopbackPorts(t)
	p1 := c1.LocalAddr().(*net.UDPAddr).Port
	p2 := c2.LocalAddr().(*net.UDPAddr).Port
	_ = c1.Close()
	_ = c2.Close()

	pub := net.IPv4(198, 51, 100, 82)
	var p1Calls atomic.Int32
	s1 := startMockSTUNServerOnAddr(t, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p1}, func(_ *net.UDPAddr, _ int) (net.IP, int) {
		if p1Calls.Add(1) == 1 {
			return pub, 46000
		}
		return pub, 46004
	}, false)
	_ = startMockSTUNServerOnAddr(t, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p2}, func(_ *net.UDPAddr, _ int) (net.IP, int) {
		return pub, 46002
	}, false)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Invalid port forces sAddr == nil so Probe must populate sameHostAlt (p1+1).
	res := Probe(ctx, s1.addr, "bad-secondary-no-port")
	if res.Type != TypeSymmetricSequential || res.PortStep != 2 {
		t.Fatalf("got %+v, want TypeSymmetricSequential step 2 via sameHostAlt when sAddr is nil", res)
	}
}

func TestWaitOrCachedFreshLastGoodReturnsImmediatelyOnSecondaryChange(t *testing.T) {
	bgStarted := make(chan string, 1)
	bgDone := make(chan struct{})
	prober := NewProber(func(_ context.Context, primary, secondary string) Result {
		if secondary == "23.132.252.108:3478" {
			select {
			case bgStarted <- secondary:
			default:
			}
			time.Sleep(150 * time.Millisecond)
			close(bgDone)
			return Result{Type: TypeSymmetricSequential, PortStep: 1, PublicIP: "198.51.100.70", ProbedAt: time.Now()}
		}
		return Result{Type: TypeCone, PublicIP: "198.51.100.70", ProbedAt: time.Now()}
	})

	if got := prober.WarmUp(context.Background(), []string{"stun:43.139.148.5:3478", "stun:stun.chat.bilibili.com:3478"}); got.Type != TypeCone {
		t.Fatalf("warm-up = %+v, want TypeCone", got)
	}

	start := time.Now()
	res := prober.WaitOrCached(context.Background(), []string{"stun:43.139.148.5:3478", "stun:23.132.252.108:3478"}, 400*time.Millisecond)
	elapsed := time.Since(start)
	if res.Type != TypeCone {
		t.Fatalf("WaitOrCached = %+v, want immediate TypeCone from fresh lastGood", res)
	}
	if elapsed >= 100*time.Millisecond {
		t.Fatalf("WaitOrCached blocked for %s on secondary URL change, want immediate return", elapsed)
	}
	select {
	case sec := <-bgStarted:
		if sec != "23.132.252.108:3478" {
			t.Fatalf("unexpected bg refresh secondary %q", sec)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected background refresh to start for new secondary URL")
	}
	<-bgDone
}
