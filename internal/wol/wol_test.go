package wol

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestBuildMagicPacket(t *testing.T) {
	pkt, err := BuildMagicPacket("aa:bb:cc:dd:ee:ff")
	if err != nil {
		t.Fatalf("BuildMagicPacket: %v", err)
	}
	if len(pkt) != 102 {
		t.Fatalf("packet len = %d, want 102", len(pkt))
	}
	for i := 0; i < 6; i++ {
		if pkt[i] != 0xFF {
			t.Fatalf("header byte %d = %#x, want 0xff", i, pkt[i])
		}
	}
	wantMAC := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}
	for i := 0; i < 16; i++ {
		off := 6 + i*6
		if !bytes.Equal(pkt[off:off+6], wantMAC) {
			t.Fatalf("repetition %d = %x, want %x", i, pkt[off:off+6], wantMAC)
		}
	}
	if _, err := BuildMagicPacket("not-a-mac"); err == nil {
		t.Fatal("expected invalid MAC error")
	}
}

func TestWakeSendsUDP(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	done := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 256)
		_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := pc.ReadFrom(buf)
		if err == nil {
			done <- buf[:n]
		}
	}()

	if err := Wake("10-20-30-40-50-60", pc.LocalAddr().String()); err != nil {
		t.Fatalf("Wake: %v", err)
	}
	select {
	case got := <-done:
		if len(got) != 102 {
			t.Fatalf("received len = %d, want 102", len(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for WoL packet")
	}
}
