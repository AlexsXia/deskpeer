package wol

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// WakeOptions configures a Wake-on-LAN dispatch.
type WakeOptions struct {
	MACAddress    string
	BroadcastAddr string
	Interface     string
}

// WakeResult summarizes how a Wake-on-LAN packet was dispatched.
type WakeResult struct {
	MACAddress string
	Method     string // "l2+udp", "udp", or "l2"
	SentUDP    int
	SentL2     int
}

// NormalizeMAC validates a 6-byte Ethernet MAC address and returns canonical
// uppercase colon-separated form (AA:BB:CC:DD:EE:FF).
func NormalizeMAC(macAddr string) (string, error) {
	cleaned := strings.TrimSpace(macAddr)
	if cleaned == "" {
		return "", errors.New("MAC address is required")
	}
	hw, err := net.ParseMAC(cleaned)
	if err != nil {
		return "", fmt.Errorf("invalid MAC address %q: %w", macAddr, err)
	}
	if len(hw) != 6 {
		return "", fmt.Errorf("unsupported MAC length %d for Wake-on-LAN", len(hw))
	}
	return strings.ToUpper(hw.String()), nil
}

// BuildMagicPacket constructs a standard 102-byte Wake-on-LAN magic packet.
func BuildMagicPacket(macAddr string) ([]byte, error) {
	cleaned := strings.TrimSpace(macAddr)
	if cleaned == "" {
		return nil, errors.New("MAC address is required")
	}
	hw, err := net.ParseMAC(cleaned)
	if err != nil {
		return nil, fmt.Errorf("invalid MAC address %q: %w", macAddr, err)
	}
	if len(hw) != 6 {
		return nil, fmt.Errorf("unsupported MAC length %d for Wake-on-LAN", len(hw))
	}
	pkt := make([]byte, 102)
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], hw)
	}
	return pkt, nil
}

// BuildEthernetMagicFrame wraps a 102-byte Wake-on-LAN magic packet in a
// 116-byte Layer-2 Ethernet frame (dst ff:ff:ff:ff:ff:ff, EtherType 0x0842).
func BuildEthernetMagicFrame(srcMAC net.HardwareAddr, magicPacket []byte) ([]byte, error) {
	if len(srcMAC) != 6 {
		return nil, fmt.Errorf("invalid source MAC length %d", len(srcMAC))
	}
	if len(magicPacket) != 102 {
		return nil, fmt.Errorf("invalid magic packet length %d", len(magicPacket))
	}
	frame := make([]byte, 14+len(magicPacket))
	for i := 0; i < 6; i++ {
		frame[i] = 0xFF
	}
	copy(frame[6:12], srcMAC)
	frame[12] = 0x08
	frame[13] = 0x42
	copy(frame[14:], magicPacket)
	return frame, nil
}

// Wake broadcasts a Wake-on-LAN magic packet. When broadcastAddr is empty, it
// sends directed IPv4 subnet broadcasts on all active broadcast-capable interfaces
// (avoiding VPN/TUN default-route blackholes) plus best-effort Layer-2 EtherType
// 0x0842 frames on Linux, with a fallback to 255.255.255.255:9.
func Wake(macAddr, broadcastAddr string) error {
	_, err := WakeWithOptions(WakeOptions{
		MACAddress:    macAddr,
		BroadcastAddr: broadcastAddr,
	})
	return err
}

// ValidateBroadcastAddr validates an explicit Wake-on-LAN target address.
// Only IPv4 literals (no hostnames/DNS) on standard WoL ports (7 or 9) targeting
// 255.255.255.255 or RFC1918/CGNAT private LAN addresses are accepted.
func ValidateBroadcastAddr(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 64 {
		return "", errors.New("broadcast_addr exceeds maximum length")
	}
	host := trimmed
	port := 9
	if strings.Contains(trimmed, ":") {
		h, p, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", errors.New("invalid broadcast_addr format")
		}
		parsedPort, err := strconv.Atoi(p)
		if err != nil || (parsedPort != 7 && parsedPort != 9) {
			return "", errors.New("broadcast_addr port must be 7 or 9")
		}
		host = h
		port = parsedPort
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is4() {
		return "", errors.New("broadcast_addr must be an IPv4 address")
	}
	b := addr.As4()
	isLimitedBroadcast := b == [4]byte{255, 255, 255, 255}
	if !isLimitedBroadcast {
		if addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
			return "", errors.New("broadcast_addr must be a private LAN broadcast address")
		}
		if isVPNFakeIP(net.IP(b[:])) {
			return "", errors.New("broadcast_addr cannot target VPN fake-IP ranges")
		}
		if !isPrivateLANIPv4(b) {
			return "", errors.New("broadcast_addr must be 255.255.255.255 or a private LAN IPv4 address")
		}
	}
	return fmt.Sprintf("%s:%d", addr.String(), port), nil
}

func isPrivateLANIPv4(b [4]byte) bool {
	switch {
	case b[0] == 10:
		return true
	case b[0] == 172 && b[1] >= 16 && b[1] <= 31:
		return true
	case b[0] == 192 && b[1] == 168:
		return true
	case b[0] == 100 && b[1] >= 64 && b[1] <= 127:
		return true
	default:
		return false
	}
}

// WakeWithOptions dispatches Wake-on-LAN packets using the provided options and
// reports which transport(s) succeeded.
func WakeWithOptions(opts WakeOptions) (WakeResult, error) {
	normMAC, err := NormalizeMAC(opts.MACAddress)
	if err != nil {
		return WakeResult{}, err
	}
	pkt, err := BuildMagicPacket(normMAC)
	if err != nil {
		return WakeResult{}, err
	}
	res := WakeResult{MACAddress: normMAC}

	ifaceName := strings.TrimSpace(opts.Interface)
	addr, err := ValidateBroadcastAddr(opts.BroadcastAddr)
	if err != nil {
		return res, err
	}
	if addr != "" {
		var localIP net.IP
		if ifaceName != "" {
			ifaces, ierr := wakeTargetInterfaces(ifaceName)
			if ierr != nil {
				return res, ierr
			}
			host, _, _ := net.SplitHostPort(addr)
			targets := directedBroadcastTargetsForInterface(ifaces[0], map[string]struct{}{})
			matched := false
			for _, t := range targets {
				thost, _, _ := net.SplitHostPort(t.broadcast)
				if host == "255.255.255.255" || host == thost {
					localIP = t.localIP
					matched = true
					break
				}
			}
			if !matched {
				return res, fmt.Errorf("broadcast_addr %s is not on interface %q", addr, ifaceName)
			}
		}
		if err := sendWoLPacket(localIP, addr, pkt); err != nil {
			return res, err
		}
		res.SentUDP = 1
		res.Method = "udp"
		return res, nil
	}

	ifaces, err := wakeTargetInterfaces(ifaceName)
	if err != nil {
		return res, err
	}

	var errs []error
	seenUDP := map[string]struct{}{}
	for _, iface := range ifaces {
		for _, t := range directedBroadcastTargetsForInterface(iface, seenUDP) {
			if err := sendWoLPacketBurst(t.localIP, t.broadcast, pkt, 2); err != nil {
				errs = append(errs, err)
				continue
			}
			res.SentUDP++
		}
		if len(iface.HardwareAddr) == 6 {
			if err := sendL2MagicPacket(iface, pkt); err == nil {
				res.SentL2++
			} else if !errors.Is(err, errL2Unsupported) {
				errs = append(errs, err)
			}
		}
	}

	if res.SentUDP == 0 && strings.TrimSpace(opts.Interface) == "" {
		if err := sendWoLPacketBurst(nil, "255.255.255.255:9", pkt, 2); err != nil {
			errs = append(errs, err)
		} else {
			res.SentUDP++
		}
	}

	switch {
	case res.SentL2 > 0 && res.SentUDP > 0:
		res.Method = "l2+udp"
		return res, nil
	case res.SentUDP > 0:
		res.Method = "udp"
		return res, nil
	case res.SentL2 > 0:
		res.Method = "l2"
		return res, nil
	default:
		if len(errs) == 0 {
			return res, errors.New("no active broadcast-capable network interface found")
		}
		return res, errors.Join(errs...)
	}
}

type broadcastTarget struct {
	localIP   net.IP
	broadcast string
}

func wakeTargetInterfaces(ifaceName string) ([]net.Interface, error) {
	if ifaceName != "" {
		iface, err := net.InterfaceByName(ifaceName)
		if err != nil {
			return nil, fmt.Errorf("interface %q: %w", ifaceName, err)
		}
		if iface.Flags&net.FlagUp == 0 {
			return nil, fmt.Errorf("interface %q is down", ifaceName)
		}
		return []net.Interface{*iface}, nil
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	out := make([]net.Interface, 0, len(ifaces))
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		if isExcludedWakeInterface(iface.Name) {
			continue
		}
		out = append(out, iface)
	}
	return out, nil
}

func isExcludedWakeInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return true
	}
	if isDockerHashBridge(lower) {
		return true
	}
	if lower == "lo" || lower == "lo0" {
		return true
	}
	for _, prefix := range []string{
		"utun", "tun", "tap", "wg", "tailscale", "zt",
		"docker", "veth", "virbr", "podman", "cni", "flannel", "kube",
		"awdl", "llw", "anpi", "clash", "mihomo", "sing", "meta",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func directedBroadcastTargetsForInterface(iface net.Interface, seen map[string]struct{}) []broadcastTarget {
	addrs, err := iface.Addrs()
	if err != nil {
		return nil
	}
	var out []broadcastTarget
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip4 := ipNet.IP.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() || len(ipNet.Mask) != 4 {
			continue
		}
		ones, bits := ipNet.Mask.Size()
		if bits != 32 || ones >= 31 {
			continue
		}
		// Skip CGNAT benchmark / VPN fake-IP pools (e.g. 198.18.0.0/15).
		if isVPNFakeIP(ip4) {
			continue
		}
		bcast := make(net.IP, 4)
		for i := 0; i < 4; i++ {
			bcast[i] = ip4[i] | ^ipNet.Mask[i]
		}
		key := ip4.String() + "->" + bcast.String()
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, broadcastTarget{
			localIP:   ip4,
			broadcast: bcast.String() + ":9",
		})
	}
	return out
}

func isVPNFakeIP(ip4 net.IP) bool {
	return len(ip4) >= 2 && ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19)
}

func sendWoLPacketBurst(localIP net.IP, remoteAddr string, pkt []byte, count int) error {
	if count < 1 {
		count = 1
	}
	var lastErr error
	sent := 0
	for i := 0; i < count; i++ {
		if err := sendWoLPacket(localIP, remoteAddr, pkt); err != nil {
			lastErr = err
			continue
		}
		sent++
	}
	if sent > 0 {
		return nil
	}
	return lastErr
}

func sendWoLPacket(localIP net.IP, remoteAddr string, pkt []byte) error {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil || !ap.Addr().Is4() {
		return fmt.Errorf("invalid IPv4 broadcast address %s", remoteAddr)
	}
	udpAddr := net.UDPAddrFromAddrPort(ap)
	var laddr *net.UDPAddr
	if localIP != nil {
		laddr = &net.UDPAddr{IP: localIP}
	}
	conn, err := net.DialUDP("udp4", laddr, udpAddr)
	if err != nil {
		return fmt.Errorf("dial WoL socket (%s): %w", remoteAddr, err)
	}
	defer conn.Close()
	if _, err := conn.Write(pkt); err != nil {
		return fmt.Errorf("send WoL packet (%s): %w", remoteAddr, err)
	}
	return nil
}
