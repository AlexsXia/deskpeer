package wol

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestNormalizeMAC(t *testing.T) {
	got, err := NormalizeMAC(" 10-20-30-40-50-ab ")
	if err != nil {
		t.Fatalf("NormalizeMAC: %v", err)
	}
	if got != "10:20:30:40:50:AB" {
		t.Fatalf("NormalizeMAC = %q, want %q", got, "10:20:30:40:50:AB")
	}
	for _, bad := range []string{"", "not-a-mac", "00:11:22:33:44:55:66:77"} {
		if _, err := NormalizeMAC(bad); err == nil {
			t.Fatalf("NormalizeMAC(%q) expected error", bad)
		}
	}
}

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

func TestBuildEthernetMagicFrame(t *testing.T) {
	pkt, err := BuildMagicPacket("10:20:30:40:50:60")
	if err != nil {
		t.Fatal(err)
	}
	src := net.HardwareAddr{0xDE, 0xAD, 0xBE, 0xEF, 0x01, 0x02}
	frame, err := BuildEthernetMagicFrame(src, pkt)
	if err != nil {
		t.Fatalf("BuildEthernetMagicFrame: %v", err)
	}
	if len(frame) != 116 {
		t.Fatalf("frame len = %d, want 116", len(frame))
	}
	if !bytes.Equal(frame[0:6], []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}) {
		t.Fatalf("dst MAC = %x", frame[0:6])
	}
	if !bytes.Equal(frame[6:12], src) {
		t.Fatalf("src MAC = %x, want %x", frame[6:12], src)
	}
	if frame[12] != 0x08 || frame[13] != 0x42 {
		t.Fatalf("ethertype = %02x%02x, want 0842", frame[12], frame[13])
	}
	if !bytes.Equal(frame[14:], pkt) {
		t.Fatal("frame payload mismatch")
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

	// WakeWithOptions must reject loopback / non-WoL-port addresses to prevent SSRF.
	if _, err := WakeWithOptions(WakeOptions{
		MACAddress:    "10-20-30-40-50-60",
		BroadcastAddr: pc.LocalAddr().String(),
	}); err == nil {
		t.Fatal("WakeWithOptions accepted loopback/ephemeral broadcast_addr; expected SSRF rejection")
	}

	pkt, err := BuildMagicPacket("10-20-30-40-50-60")
	if err != nil {
		t.Fatal(err)
	}
	if err := sendWoLPacket(nil, pc.LocalAddr().String(), pkt); err != nil {
		t.Fatalf("sendWoLPacket: %v", err)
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

func TestWakeMissingInterfaceErrors(t *testing.T) {
	if _, err := WakeWithOptions(WakeOptions{
		MACAddress: "10:20:30:40:50:60",
		Interface:  "deskpeer-nonexistent-iface0",
	}); err == nil {
		t.Fatal("expected error for nonexistent interface")
	}
}

func TestExcludedWakeInterfacesKeepOpenWrtBridge(t *testing.T) {
	for _, keep := range []string{"br-lan", "br0", "eth0", "en0", "enp3s0", "Ethernet", "以太网"} {
		if isExcludedWakeInterface(keep) {
			t.Errorf("interface %q should NOT be excluded from WoL broadcast", keep)
		}
	}
	for _, skip := range []string{"lo", "utun0", "tun0", "wg0", "tailscale0", "docker0", "br-0123456789ab", "veth1234", "virbr0", "mihomo"} {
		if !isExcludedWakeInterface(skip) {
			t.Errorf("interface %q SHOULD be excluded from WoL broadcast", skip)
		}
	}
}

func TestSelectPrimaryMACPrefersPhysicalWiredAndSkipsVirtualVPN(t *testing.T) {
	up := net.FlagUp | net.FlagBroadcast
	candidates := []interfaceCandidate{
		{
			Name:         "vEthernet (WSL)",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x00, 0x15, 0x5D, 0xAA, 0xBB, 0xCC},
			IPv4s:        []net.IP{net.ParseIP("172.25.0.1")},
		},
		{
			Name:         "Clash Meta",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x02, 0x11, 0x22, 0x33, 0x44, 0x55},
			IPv4s:        []net.IP{net.ParseIP("198.18.0.1")},
		},
		{
			Name:         "WLAN",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0xAC, 0xDE, 0x48, 0x11, 0x22, 0x33},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.150")},
		},
		{
			Name:         "以太网",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x70, 0x85, 0xC2, 0xAA, 0xBB, 0xCC},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.100")},
		},
		{
			Name:         "VMware Network Adapter VMnet8",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x00, 0x50, 0x56, 0xC0, 0x00, 0x08},
			IPv4s:        []net.IP{net.ParseIP("192.168.182.1")},
		},
	}

	// Even when VPN TUN took default route (preferredIP == nil because 198.18.0.1 is ignored),
	// wired Ethernet beats Wi-Fi and skips all virtual adapters.
	if got := selectPrimaryMAC(candidates, nil); got != "70:85:C2:AA:BB:CC" {
		t.Fatalf("selectPrimaryMAC(nil) = %q, want %q", got, "70:85:C2:AA:BB:CC")
	}

	// When Wi-Fi is the active default route and Ethernet is unplugged (no IPv4), Wi-Fi wins.
	candidates[3].IPv4s = nil
	if got := selectPrimaryMAC(candidates, net.ParseIP("192.168.1.150")); got != "AC:DE:48:11:22:33" {
		t.Fatalf("selectPrimaryMAC(wifi active) = %q, want %q", got, "AC:DE:48:11:22:33")
	}

	// English Windows "Local Area Connection" must NOT be excluded by loopback check.
	winNIC := []interfaceCandidate{
		{
			Name:         "Local Area Connection",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x70, 0x85, 0xC2, 0x11, 0x22, 0x33},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.10")},
		},
	}
	if got := selectPrimaryMAC(winNIC, nil); got != "70:85:C2:11:22:33" {
		t.Fatalf("selectPrimaryMAC(Local Area Connection) = %q, want %q", got, "70:85:C2:11:22:33")
	}
	if isExcludedWakeInterface("Local Area Connection") {
		t.Fatal("Local Area Connection must not be excluded by loopback name check")
	}
}

func TestSelectDetectedMACsReturnsMultipleRankedAndFiltersDummy(t *testing.T) {
	up := net.FlagUp | net.FlagBroadcast
	candidates := []interfaceCandidate{
		{
			Name:         "en8",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x00},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.2")},
		},
		{
			Name:         "vmenet0",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x70, 0x85, 0xC2, 0x00, 0x00, 0x01},
			IPv4s:        []net.IP{net.ParseIP("192.168.64.1")},
		},
		{
			Name:         "WLAN",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0xAC, 0xDE, 0x48, 0x11, 0x22, 0x33},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.150")},
		},
		{
			Name:         "以太网",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x70, 0x85, 0xC2, 0xAA, 0xBB, 0xCC},
			IPv4s:        []net.IP{net.ParseIP("192.168.1.100")},
		},
		{
			Name:         "以太网 2",
			Flags:        up,
			HardwareAddr: net.HardwareAddr{0x70, 0x85, 0xC2, 0xAA, 0xBB, 0xCC}, // duplicate MAC
			IPv4s:        []net.IP{net.ParseIP("192.168.1.101")},
		},
	}

	got := selectDetectedMACs(candidates, net.ParseIP("192.168.1.100"))
	if len(got) != 2 {
		t.Fatalf("selectDetectedMACs len = %d (%+v), want 2", len(got), got)
	}
	if got[0].MAC != "70:85:C2:AA:BB:CC" || !got[0].Primary || !got[0].Wired || got[0].Interface != "以太网" || got[0].IPv4 != "192.168.1.100" {
		t.Fatalf("unexpected primary candidate: %+v", got[0])
	}
	if got[1].MAC != "AC:DE:48:11:22:33" || got[1].Primary || got[1].Wired || got[1].Interface != "WLAN" {
		t.Fatalf("unexpected secondary candidate: %+v", got[1])
	}
	if !IsDummyMAC("02:00:00:00:00:00") || !IsDummyMAC("00:00:00:00:00:00") || !IsDummyMAC("FF:FF:FF:FF:FF:FF") {
		t.Fatal("expected dummy/zero/broadcast MACs to be flagged by IsDummyMAC")
	}
	if IsDummyMAC("70:85:C2:AA:BB:CC") {
		t.Fatal("valid physical MAC must not be flagged as dummy")
	}
}

func TestValidateBroadcastAddrSSRFProtection(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"255.255.255.255", "255.255.255.255:9"},
		{"255.255.255.255:7", "255.255.255.255:7"},
		{"192.168.1.255", "192.168.1.255:9"},
		{"10.0.0.255:9", "10.0.0.255:9"},
		{"172.16.5.255:7", "172.16.5.255:7"},
	}
	for _, tc := range valid {
		got, err := ValidateBroadcastAddr(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ValidateBroadcastAddr(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	invalid := []string{
		"127.0.0.1:9",
		"127.0.0.1:5353",
		"0.0.0.0:9",
		"169.254.169.254:9",
		"239.255.255.250:9",
		"8.8.8.8:9",
		"198.18.0.255:9",
		"192.168.1.1:53",
		"192.168.1.1:161",
		"evil.example.com:9",
		"[::1]:9",
	}
	for _, in := range invalid {
		if got, err := ValidateBroadcastAddr(in); err == nil {
			t.Fatalf("ValidateBroadcastAddr(%q) = %q, expected rejection", in, got)
		}
	}
}
