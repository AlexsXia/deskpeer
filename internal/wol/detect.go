package wol

import (
	"net"
	"sort"
	"strings"
)

type interfaceCandidate struct {
	Name         string
	Flags        net.Flags
	HardwareAddr net.HardwareAddr
	IPv4s        []net.IP
}

// DetectPrimaryMAC inspects local network interfaces and returns the best
// physical unicast Ethernet/NIC MAC address in uppercase AA:BB:CC:DD:EE:FF
// format, suitable for automatic Wake-on-LAN registration. Returns "" when no
// reliable physical interface can be identified.
func DetectPrimaryMAC() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	candidates := make([]interfaceCandidate, 0, len(ifaces))
	for _, iface := range ifaces {
		cand := interfaceCandidate{
			Name:         iface.Name,
			Flags:        iface.Flags,
			HardwareAddr: iface.HardwareAddr,
		}
		if addrs, err := iface.Addrs(); err == nil {
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				if ip4 := ipNet.IP.To4(); ip4 != nil {
					cand.IPv4s = append(cand.IPv4s, ip4)
				}
			}
		}
		candidates = append(candidates, cand)
	}
	return selectPrimaryMAC(candidates, detectPreferredOutboundIPv4())
}

func detectPreferredOutboundIPv4() net.IP {
	// UDP dial does not transmit any network packet; it queries the OS routing table.
	conn, err := net.Dial("udp4", "1.1.1.1:80")
	if err != nil {
		return nil
	}
	defer conn.Close()
	udpAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || udpAddr.IP == nil {
		return nil
	}
	ip4 := udpAddr.IP.To4()
	if ip4 == nil || ip4.IsLoopback() || isVPNFakeIP(ip4) || isLinkLocalIPv4(ip4) {
		return nil
	}
	return ip4
}

func selectPrimaryMAC(candidates []interfaceCandidate, preferredIP net.IP) string {
	type scored struct {
		mac   string
		name  string
		score int
	}
	var ranked []scored
	for _, c := range candidates {
		if c.Flags&net.FlagUp == 0 || c.Flags&net.FlagLoopback != 0 || c.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		hw := c.HardwareAddr
		if len(hw) != 6 || isZeroMAC(hw) || hw[0]&0x01 != 0 {
			continue
		}
		if isVirtualDetectInterface(c.Name) || isKnownVirtualOUI(hw) {
			continue
		}

		score := 0
		if hw[0]&0x02 == 0 {
			// Globally unique OUI burned into physical hardware.
			score += 50
		} else {
			// Locally administered MAC (often virtual/randomized).
			score -= 40
		}

		hasActiveIPv4 := false
		matchesPreferred := false
		for _, ip := range c.IPv4s {
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || isVPNFakeIP(ip4) || isLinkLocalIPv4(ip4) {
				continue
			}
			hasActiveIPv4 = true
			if preferredIP != nil && ip4.Equal(preferredIP) {
				matchesPreferred = true
			}
		}
		if hasActiveIPv4 {
			score += 100
		}
		if matchesPreferred {
			score += 60
		}
		score += interfaceTypeScore(c.Name)

		if !hasActiveIPv4 && hw[0]&0x02 != 0 {
			continue
		}
		ranked = append(ranked, scored{
			mac:   strings.ToUpper(hw.String()),
			name:  c.Name,
			score: score,
		})
	}
	if len(ranked) == 0 {
		return ""
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].name < ranked[j].name
	})
	return ranked[0].mac
}

func isZeroMAC(hw net.HardwareAddr) bool {
	for _, b := range hw {
		if b != 0 {
			return false
		}
	}
	return true
}

func isLinkLocalIPv4(ip4 net.IP) bool {
	return len(ip4) >= 2 && ip4[0] == 169 && ip4[1] == 254
}

func isDockerHashBridge(lower string) bool {
	if !strings.HasPrefix(lower, "br-") {
		return false
	}
	suffix := strings.TrimPrefix(lower, "br-")
	if len(suffix) != 12 {
		return false
	}
	for _, r := range suffix {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func isVirtualDetectInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" || isDockerHashBridge(lower) {
		return true
	}
	for _, token := range []string{
		"loopback", "utun", "tailscale", "zerotier", "docker", "veth",
		"virbr", "vmnet", "vboxnet", "vethernet", "hyper-v", "wsl",
		"clash", "mihomo", "sing-box", "singbox", "awdl", "llw", "anpi",
		"podman", "flannel", "kube", "teredo", "isatap", "hamachi",
		"radmin", "npcap", "bridge", "ap0",
	} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	if lower == "lo" || lower == "lo0" {
		return true
	}
	for _, prefix := range []string{"tun", "tap", "wg", "zt", "cni", "meta"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func isKnownVirtualOUI(hw net.HardwareAddr) bool {
	if len(hw) != 6 {
		return false
	}
	switch {
	case hw[0] == 0x00 && hw[1] == 0x50 && hw[2] == 0x56: // VMware
		return true
	case hw[0] == 0x00 && hw[1] == 0x0C && hw[2] == 0x29: // VMware
		return true
	case hw[0] == 0x00 && hw[1] == 0x15 && hw[2] == 0x5D: // Hyper-V / WSL
		return true
	case hw[0] == 0x08 && hw[1] == 0x00 && hw[2] == 0x27: // VirtualBox
		return true
	case hw[0] == 0x52 && hw[1] == 0x54 && hw[2] == 0x00: // QEMU / KVM
		return true
	case hw[0] == 0x02 && hw[1] == 0x42 && hw[2] == 0xAC: // Docker
		return true
	default:
		return false
	}
}

func interfaceTypeScore(name string) int {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, wifi := range []string{"wi-fi", "wifi", "wlan", "wlp", "wlx", "wireless", "无线"} {
		if strings.HasPrefix(lower, wifi) || strings.Contains(lower, wifi) {
			return -25
		}
	}
	for _, wired := range []string{"eth", "enp", "eno", "ens", "ethernet", "以太网", "本地连接", "local area connection"} {
		if strings.HasPrefix(lower, wired) || strings.Contains(lower, wired) {
			return 40
		}
	}
	return 0
}
