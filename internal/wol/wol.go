package wol

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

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

// Wake broadcasts a Wake-on-LAN magic packet. When broadcastAddr is empty, it
// sends directed IPv4 subnet broadcasts on all active broadcast-capable interfaces
// (avoiding VPN/TUN default-route blackholes) with a fallback to 255.255.255.255:9.
func Wake(macAddr, broadcastAddr string) error {
	pkt, err := BuildMagicPacket(macAddr)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(broadcastAddr)
	if addr != "" {
		if !strings.Contains(addr, ":") {
			addr += ":9"
		}
		return sendWoLPacket(nil, addr, pkt)
	}
	targets := directedBroadcastTargets()
	sent := 0
	var errs []error
	for _, t := range targets {
		if err := sendWoLPacket(t.localIP, t.broadcast, pkt); err != nil {
			errs = append(errs, err)
			continue
		}
		sent++
	}
	if sent > 0 {
		return nil
	}
	if err := sendWoLPacket(nil, "255.255.255.255:9", pkt); err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	return nil
}

type broadcastTarget struct {
	localIP   net.IP
	broadcast string
}

func directedBroadcastTargets() []broadcastTarget {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := map[string]struct{}{}
	var out []broadcastTarget
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || len(ipNet.Mask) != 4 {
				continue
			}
			// Skip CGNAT benchmark / VPN fake-IP pools (e.g. 198.18.0.0/15).
			if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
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
	}
	return out
}

func sendWoLPacket(localIP net.IP, remoteAddr string, pkt []byte) error {
	udpAddr, err := net.ResolveUDPAddr("udp4", remoteAddr)
	if err != nil {
		return fmt.Errorf("resolve broadcast address %s: %w", remoteAddr, err)
	}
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
