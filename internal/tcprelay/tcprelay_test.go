package tcprelay

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/pion/turn/v5"

	"syngnat.top/deskpeer/internal/auth"
)

func TestValidateVirtualRelayIPAndResolve(t *testing.T) {
	invalid := []net.IP{
		nil,
		net.IPv4zero,
		net.IPv6unspecified,
		net.ParseIP("127.0.0.1"),
		net.ParseIP("::1"),
		net.ParseIP("224.0.0.1"),
		net.ParseIP("ff02::1"),
		net.ParseIP("169.254.10.20"),
		net.ParseIP("fe80::1"),
		net.ParseIP("198.18.0.1"),
		net.ParseIP("198.19.255.254"),
		net.ParseIP("255.255.255.255"),
	}
	for _, ip := range invalid {
		if err := ValidateVirtualRelayIP(ip); err == nil {
			t.Fatalf("ValidateVirtualRelayIP(%v) = nil, want error", ip)
		}
	}

	valid := []string{"192.0.2.1", "203.0.113.5", "43.139.148.5", "2001:db8::1"}
	for _, raw := range valid {
		if err := ValidateVirtualRelayIP(net.ParseIP(raw)); err != nil {
			t.Fatalf("ValidateVirtualRelayIP(%s) = %v, want nil", raw, err)
		}
	}

	cases := []struct {
		name       string
		explicitIP string
		publicURL  string
		want       string
	}{
		{
			name:       "explicit valid IPv4 wins",
			explicitIP: "203.0.113.9",
			publicURL:  "https://43.139.148.5:8443",
			want:       "203.0.113.9",
		},
		{
			name:       "explicit valid IPv6 wins",
			explicitIP: "[2001:db8::42]",
			publicURL:  "https://43.139.148.5:8443",
			want:       "2001:db8::42",
		},
		{
			name:       "invalid explicit IP falls through to publicURL IPv4",
			explicitIP: "127.0.0.1",
			publicURL:  "https://43.139.148.5:443",
			want:       "43.139.148.5",
		},
		{
			name:       "domain publicURL falls back to 192.0.2.1",
			explicitIP: "",
			publicURL:  "https://signal.example.com:443",
			want:       "192.0.2.1",
		},
		{
			name:       "loopback publicURL falls back to 192.0.2.1",
			explicitIP: "",
			publicURL:  "http://127.0.0.1:8080",
			want:       "192.0.2.1",
		},
		{
			name:       "empty falls back to 192.0.2.1",
			explicitIP: "",
			publicURL:  "",
			want:       "192.0.2.1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveVirtualRelayIP(tc.explicitIP, tc.publicURL)
			if got.String() != tc.want {
				t.Fatalf("ResolveVirtualRelayIP(%q, %q) = %s, want %s", tc.explicitIP, tc.publicURL, got, tc.want)
			}
		})
	}
}

func TestHMACAuthHandler(t *testing.T) {
	now := time.Unix(1_750_000_000, 0).UTC()
	secret := "super-secret-turn-key"
	realm := "deskpeer"
	handler := NewHMACAuthHandler(secret, realm, func() time.Time { return now })

	t.Run("valid DeskPeer credential", func(t *testing.T) {
		username, password := auth.TURNCredentialsWithNonce(secret, "user-42", "abcdef0123456789", 10*time.Minute, now)
		userID, key, ok := handler(&turn.RequestAttributes{
			Username: username,
			Realm:    realm,
		})
		if !ok {
			t.Fatal("expected valid credential to succeed")
		}
		if userID != "user-42" {
			t.Fatalf("userID = %q, want user-42", userID)
		}
		wantKey := turn.GenerateAuthKey(username, realm, password)
		if !bytes.Equal(key, wantKey) {
			t.Fatalf("derived auth key mismatch")
		}
	})

	t.Run("exact expiry boundary still valid", func(t *testing.T) {
		username, password := auth.TURNCredentialsWithNonce(secret, "user-edge", "nonce1", 0, now)
		userID, key, ok := handler(&turn.RequestAttributes{Username: username, Realm: realm})
		if !ok || userID != "user-edge" || !bytes.Equal(key, turn.GenerateAuthKey(username, realm, password)) {
			t.Fatalf("expected credential at exact expiry boundary to succeed")
		}
	})

	t.Run("expired credential rejected", func(t *testing.T) {
		username, _ := auth.TURNCredentialsWithNonce(secret, "user-old", "nonce1", -1*time.Second, now)
		if _, _, ok := handler(&turn.RequestAttributes{Username: username, Realm: realm}); ok {
			t.Fatal("expected expired credential to be rejected")
		}
	})

	t.Run("wrong secret produces non-matching key", func(t *testing.T) {
		username, wrongPass := auth.TURNCredentialsWithNonce("wrong-secret", "user-42", "nonce1", 10*time.Minute, now)
		_, serverKey, ok := handler(&turn.RequestAttributes{Username: username, Realm: realm})
		if !ok {
			t.Fatal("handler derives server-side key for syntax-valid username")
		}
		clientKey := turn.GenerateAuthKey(username, realm, wrongPass)
		if bytes.Equal(serverKey, clientKey) {
			t.Fatal("wrong secret must not match server auth key")
		}
	})

	t.Run("malformed usernames and bad realm rejected", func(t *testing.T) {
		malformed := []string{
			"",
			"1750000600",
			"notanumber:user:nonce",
			":user:nonce",
			"1750000600::nonce",
			"1750000600:user:",
			"0:user:nonce",
			"-100:user:nonce",
			"+1750000600:user:nonce",
			"1750000600:user name:nonce",
			"1750000600:user:bad\nnonce",
		}
		for _, u := range malformed {
			if _, _, ok := handler(&turn.RequestAttributes{Username: u, Realm: realm}); ok {
				t.Fatalf("expected malformed username %q to be rejected", u)
			}
		}
		validUser, _ := auth.TURNCredentialsWithNonce(secret, "user-1", "nonce1", 10*time.Minute, now)
		if _, _, ok := handler(&turn.RequestAttributes{Username: validUser, Realm: "other-realm"}); ok {
			t.Fatal("expected mismatched realm to be rejected")
		}
		if _, _, ok := handler(nil); ok {
			t.Fatal("expected nil attributes to be rejected")
		}
		emptySecretHandler := NewHMACAuthHandler("", realm, func() time.Time { return now })
		if _, _, ok := emptySecretHandler(&turn.RequestAttributes{Username: validUser, Realm: realm}); ok {
			t.Fatal("expected empty secret handler to reject")
		}
	})
}

func TestVirtualRelayBusQuotasSSRFAndPacketConn(t *testing.T) {
	relayIP := net.ParseIP("192.0.2.1")
	bus, err := NewVirtualRelayBus(BusConfig{
		RelayIP:        relayIP,
		MaxAllocations: 3,
		MaxPerUser:     2,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()

	// Strict SSRF PermissionHandler.
	perm := bus.PermissionHandler()
	if !perm(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345}, relayIP) {
		t.Fatal("PermissionHandler must allow bus RelayIP")
	}
	for _, blocked := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "8.8.8.8", "::1", "192.0.2.2"} {
		if perm(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345}, net.ParseIP(blocked)) {
			t.Fatalf("PermissionHandler must block SSRF target %s", blocked)
		}
	}

	gen := bus.RelayGenerator()
	if err := gen.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if _, _, err := gen.AllocateListener(turn.AllocateListenerConfig{Network: "tcp4"}); !errors.Is(err, ErrTCPAllocUnsupported) {
		t.Fatalf("AllocateListener err = %v, want ErrTCPAllocUnsupported", err)
	}
	if _, err := gen.AllocateConn(turn.AllocateConnConfig{Network: "tcp4"}); !errors.Is(err, ErrTCPAllocUnsupported) {
		t.Fatalf("AllocateConn err = %v, want ErrTCPAllocUnsupported", err)
	}
	if _, _, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp6", UserID: "u1"}); !errors.Is(err, ErrAddressFamilyMismatch) {
		t.Fatalf("AllocatePacketConn(udp6) err = %v, want ErrAddressFamilyMismatch", err)
	}

	quota := bus.QuotaHandler()
	c1, addr1, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	c2, addr2, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	// Per-user quota (2) reached for alice.
	if quota("alice", "deskpeer", nil) {
		t.Fatal("QuotaHandler must deny alice once MaxPerUser=2 reached")
	}
	if _, _, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "alice"}); !errors.Is(err, ErrUserQuotaReached) {
		t.Fatalf("3rd allocation for alice err = %v, want ErrUserQuotaReached", err)
	}
	// Bob can still allocate slot 3 (global max = 3).
	if !quota("bob", "deskpeer", nil) {
		t.Fatal("QuotaHandler must allow bob while global slots remain")
	}
	c3, _, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	// Global cap (3) reached even for charlie.
	if quota("charlie", "deskpeer", nil) {
		t.Fatal("QuotaHandler must deny charlie once MaxAllocations=3 reached")
	}
	if _, _, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "charlie"}); !errors.Is(err, ErrMaxAllocationsReached) {
		t.Fatalf("4th global allocation err = %v, want ErrMaxAllocationsReached", err)
	}

	// Defense-in-depth WriteTo SSRF check.
	if _, err := c1.WriteTo([]byte("ssrf"), &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 80}); !errors.Is(err, ErrDisallowedPeer) {
		t.Fatalf("WriteTo(127.0.0.1) err = %v, want ErrDisallowedPeer", err)
	}
	if _, err := c1.WriteTo([]byte("ssrf"), &net.UDPAddr{IP: net.ParseIP("8.8.8.8"), Port: 53}); !errors.Is(err, ErrDisallowedPeer) {
		t.Fatalf("WriteTo(8.8.8.8) err = %v, want ErrDisallowedPeer", err)
	}

	// Valid in-memory datagram switch c1 -> c2.
	payload := []byte("hello-virtual-relay")
	if n, err := c1.WriteTo(payload, addr2); err != nil || n != len(payload) {
		t.Fatalf("WriteTo(addr2) = (%d, %v)", n, err)
	}
	buf := make([]byte, 64)
	n, from, err := c2.ReadFrom(buf)
	if err != nil {
		t.Fatalf("ReadFrom: %v", err)
	}
	if string(buf[:n]) != string(payload) || from.String() != addr1.String() {
		t.Fatalf("ReadFrom got (%q, %s), want (%q, %s)", string(buf[:n]), from, string(payload), addr1)
	}

	// Read deadline works cleanly.
	_ = c2.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	if _, _, err := c2.ReadFrom(buf); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("ReadFrom after deadline err = %v, want os.ErrDeadlineExceeded", err)
	}
	_ = c2.SetReadDeadline(time.Time{})

	// Non-blocking queue overflow drop.
	for i := 0; i < virtualConnQueueSize+64; i++ {
		if _, err := c1.WriteTo([]byte("burst"), addr2); err != nil {
			t.Fatalf("WriteTo overflow #%d: %v", i, err)
		}
	}

	// Close unblocks concurrent ReadFrom with net.ErrClosed and frees quota.
	readErrCh := make(chan error, 1)
	go func() {
		_, _, err := c3.ReadFrom(make([]byte, 16))
		readErrCh <- err
	}()
	time.Sleep(15 * time.Millisecond)
	_ = c3.Close()
	if err := <-readErrCh; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("ReadFrom after Close err = %v, want net.ErrClosed", err)
	}
	if bus.AllocationCount() != 2 || bus.UserAllocationCount("bob") != 0 {
		t.Fatalf("counts after Close: total=%d bob=%d", bus.AllocationCount(), bus.UserAllocationCount("bob"))
	}
	_ = c1.Close()
	_ = c2.Close()
	if bus.AllocationCount() != 0 || bus.UserAllocationCount("alice") != 0 {
		t.Fatalf("counts after closing all: total=%d alice=%d", bus.AllocationCount(), bus.UserAllocationCount("alice"))
	}
}

func TestVirtualRelayBusMaxKbpsRateLimit(t *testing.T) {
	now := time.Unix(1_750_000_000, 0)
	var mu sync.Mutex
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	// 800 kbps = 100,000 bytes/sec, burst = max(128 KiB, 25 KiB) = 131,072 bytes.
	bus, err := NewVirtualRelayBus(BusConfig{
		RelayIP: net.ParseIP("192.0.2.1"),
		MaxKbps: 800,
		Now:     clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()

	gen := bus.RelayGenerator()
	sender, _, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	receiver, dstAddr, err := gen.AllocatePacketConn(turn.AllocateListenerConfig{Network: "udp4", UserID: "u2"})
	if err != nil {
		t.Fatal(err)
	}

	// Send 128 KiB burst (128 * 1024B packets) -> all must pass for keyframe headroom.
	pkt := bytes.Repeat([]byte("k"), 1024)
	for i := 0; i < 128; i++ {
		if n, err := sender.WriteTo(pkt, dstAddr); err != nil || n != len(pkt) {
			t.Fatalf("burst write #%d = (%d, %v)", i, n, err)
		}
	}
	// Next 10 packets at the same timestamp exceed burst -> dropped cleanly without error.
	for i := 0; i < 10; i++ {
		if n, err := sender.WriteTo(pkt, dstAddr); err != nil || n != len(pkt) {
			t.Fatalf("over-budget write #%d = (%d, %v)", i, n, err)
		}
	}

	recvCount := 0
	buf := make([]byte, 2048)
	_ = receiver.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	for {
		_, _, err := receiver.ReadFrom(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			break
		}
		if err != nil {
			t.Fatalf("ReadFrom: %v", err)
		}
		recvCount++
	}
	if recvCount != 128 {
		t.Fatalf("received %d packets during initial burst, want exactly 128 (128 KiB)", recvCount)
	}

	// Advance clock by 50ms -> refills 5,000 bytes -> 4 x 1024B packets pass, 5th drops.
	advance(50 * time.Millisecond)
	for i := 0; i < 6; i++ {
		_, _ = sender.WriteTo(pkt, dstAddr)
	}
	refilledCount := 0
	_ = receiver.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	for {
		_, _, err := receiver.ReadFrom(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			break
		}
		if err != nil {
			t.Fatalf("ReadFrom refilled: %v", err)
		}
		refilledCount++
	}
	if refilledCount != 4 {
		t.Fatalf("received %d packets after 50ms refill, want 4", refilledCount)
	}
}

func TestMuxListenerRoutingAndSlowlorisProtection(t *testing.T) {
	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := NewMuxListenerWithOptions(base, MuxOptions{
		MaxConcurrentPeeks: 8,
		PeekTimeout:        200 * time.Millisecond,
	})
	defer mux.Close()
	addr := mux.Addr().String()

	// 1. Open 4 slowloris connections that send 0 bytes (never write anything).
	slowConns := make([]net.Conn, 4)
	for i := range slowConns {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatalf("dial slowloris %d: %v", i, err)
		}
		slowConns[i] = c
		defer c.Close()
	}

	// 2. While slowloris connections are stuck, byte-1 HTTP routing must succeed immediately
	// even if client only sends the first byte 'G' initially!
	httpAccepted := make(chan net.Conn, 1)
	go func() {
		c, err := mux.HTTPListener().Accept()
		if err == nil {
			httpAccepted <- c
		}
	}()

	httpClient, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer httpClient.Close()
	if _, err := httpClient.Write([]byte("G")); err != nil {
		t.Fatal(err)
	}
	var srvHTTP net.Conn
	select {
	case srvHTTP = <-httpAccepted:
		defer srvHTTP.Close()
	case <-time.After(100 * time.Millisecond):
		t.Fatal("HTTP connection was blocked by slowloris or waited beyond byte 1")
	}
	if _, err := httpClient.Write([]byte("ET /healthz HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = httpClient.Close()
	gotHTTP, err := io.ReadAll(srvHTTP)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotHTTP) != "GET /healthz HTTP/1.1\r\n\r\n" {
		t.Fatalf("HTTP prefixed bytes = %q", string(gotHTTP))
	}

	// 3. STUN/TURN magic cookie packet routes to TURNListener with all bytes intact.
	turnAccepted := make(chan net.Conn, 1)
	go func() {
		c, err := mux.TURNListener().Accept()
		if err == nil {
			turnAccepted <- c
		}
	}()

	stunPacket := []byte{
		0x00, 0x03, 0x00, 0x00, // Allocate Request, length 0
		0x21, 0x12, 0xA4, 0x42, // RFC 5389 magic cookie
		1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12,
	}
	turnClient, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := turnClient.Write(stunPacket); err != nil {
		t.Fatal(err)
	}
	_ = turnClient.Close()

	var srvTURN net.Conn
	select {
	case srvTURN = <-turnAccepted:
		defer srvTURN.Close()
	case <-time.After(500 * time.Millisecond):
		t.Fatal("STUN/TURN connection did not route to TURNListener")
	}
	gotSTUN, err := io.ReadAll(srvTURN)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotSTUN, stunPacket) {
		t.Fatalf("TURN prefixed bytes mismatch: got %x, want %x", gotSTUN, stunPacket)
	}

	// 4. Non-STUN binary starting with 0x00 but wrong cookie routes to HTTPListener.
	binAccepted := make(chan net.Conn, 1)
	go func() {
		c, err := mux.HTTPListener().Accept()
		if err == nil {
			binAccepted <- c
		}
	}()
	badCookie := []byte{0x00, 0x01, 0x02, 0x03, 0xDE, 0xAD, 0xBE, 0xEF, 0x99}
	binClient, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = binClient.Write(badCookie)
	_ = binClient.Close()
	select {
	case srvBin := <-binAccepted:
		defer srvBin.Close()
		gotBin, _ := io.ReadAll(srvBin)
		if !bytes.Equal(gotBin, badCookie) {
			t.Fatalf("non-STUN binary bytes mismatch: got %x, want %x", gotBin, badCookie)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("non-STUN 0x00 connection did not fall back to HTTPListener")
	}

	// 5. Verify slowloris connections are closed by server after PeekTimeout (200ms).
	for i, c := range slowConns {
		_ = c.SetReadDeadline(time.Now().Add(1 * time.Second))
		one := make([]byte, 1)
		_, err := c.Read(one)
		if err == nil {
			t.Fatalf("slowloris conn %d unexpectedly received data", i)
		}
	}
}

func TestMuxListenerCloseDuringConcurrentSlowlorisReturnsPromptly(t *testing.T) {
	for iter := 0; iter < 5; iter++ {
		base, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		mux := NewMuxListenerWithOptions(base, MuxOptions{
			MaxConcurrentPeeks: 32,
			PeekTimeout:        10 * time.Second,
		})
		addr := mux.Addr().String()

		var wg sync.WaitGroup
		var connsMu sync.Mutex
		var dialed []net.Conn
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, dialErr := net.DialTimeout("tcp", addr, time.Second)
				if dialErr == nil {
					connsMu.Lock()
					dialed = append(dialed, c)
					connsMu.Unlock()
				}
			}()
		}

		// Close concurrently while slowloris connections are being accepted and spawned.
		time.Sleep(5 * time.Millisecond)
		start := time.Now()
		_ = mux.Close()
		elapsed := time.Since(start)
		wg.Wait()
		for _, c := range dialed {
			_ = c.Close()
		}
		if elapsed > time.Second {
			t.Fatalf("iter %d: mux.Close() stalled %s waiting on slowloris peeks (want < 1s)", iter, elapsed)
		}
	}
}
