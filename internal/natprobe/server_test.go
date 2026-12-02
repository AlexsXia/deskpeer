package natprobe

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestSTUNServerDualPortProbeEndToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s1, err := StartSTUNServer(ctx, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.Close()

	s2, err := StartSTUNServer(ctx, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	res := Probe(ctx, s1.Addr().String(), s2.Addr().String())
	if res.Type != TypeCone || res.PublicIP != "127.0.0.1" || res.PrimaryPort <= 0 || res.PrimaryPort != res.SecondaryPort {
		t.Fatalf("dual STUNServer probe = %+v, want cone 127.0.0.1 with matching ports", res)
	}
}

func TestSTUNServerIgnoresMalformedPacketsAndClosesCleanly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv, err := StartSTUNServer(ctx, "127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}

	c, err := net.Dial("udp4", srv.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// Send non-STUN junk and truncated STUN header; server must ignore without replying.
	_, _ = c.Write([]byte("not-a-stun-packet"))
	_, _ = c.Write([]byte{0x00, 0x01, 0x00, 0x10, 0x21, 0x12, 0xa4, 0x42})
	_ = c.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	buf := make([]byte, 64)
	if n, err := c.Read(buf); err == nil {
		t.Fatalf("expected no response to malformed packets, got %d bytes", n)
	}

	cancel()
	if err := srv.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
}
