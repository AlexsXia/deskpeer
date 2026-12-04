package session

import (
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pion/transport/v5"
	"github.com/pion/webrtc/v4"
)

const (
	maxPunchIPv6Targets    = 8
	ipv6HostTypePref       = uint32(126)
	ipv6PunchPrflxPriority = (uint32(114) << 24) | (65535 << 8) | 255
	ipv6SrflxTypePref      = uint32(112)
	ipv4HostTypePrefCap    = uint32(108)
)

// isGlobalUnicastIPv6 reports whether ip is a routable global unicast IPv6
// address suitable for direct P2P connections. It rejects ULA (fc00::/7,
// including TUN Fake-IPv6 fdfe::), link-local (fe80::/10), Teredo
// (2001:0000::/32), 6to4 (2002::/16), loopback, unspecified, and multicast.
func isGlobalUnicastIPv6(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	ip16 := ip.To16()
	if len(ip16) != net.IPv6len {
		return false
	}
	// Global Unicast space 2000::/3.
	if (ip16[0] & 0xe0) != 0x20 {
		return false
	}
	// Reject Teredo 2001:0000::/32.
	if ip16[0] == 0x20 && ip16[1] == 0x01 && ip16[2] == 0x00 && ip16[3] == 0x00 {
		return false
	}
	// Reject deprecated 6to4 2002::/16.
	if ip16[0] == 0x20 && ip16[1] == 0x02 {
		return false
	}
	return true
}

func parseCandidateIP(rawHost string) net.IP {
	host := strings.TrimSpace(strings.Trim(rawHost, "[]"))
	if base, _, hasZone := strings.Cut(host, "%"); hasZone {
		host = base
	}
	return net.ParseIP(host)
}

func iceCandidatePriority(typePref, localPref uint32, component int) uint32 {
	if component < 1 {
		component = 1
	} else if component > 256 {
		component = 256
	}
	compPref := uint32(256 - component)
	return (typePref << 24) | (localPref << 8) | compPref
}

// PrioritizeICECandidateSDP adjusts RFC 8445 priority fields on UDP direct
// candidates so Global Unicast IPv6 host/srflx candidates take strict precedence
// over IPv4 equivalents while preserving non-UDP and relay priorities.
func PrioritizeICECandidateSDP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	hasAttrPrefix := false
	body := trimmed
	if strings.HasPrefix(body, "a=") {
		hasAttrPrefix = true
		body = body[2:]
	}
	fields := strings.Fields(body)
	if len(fields) < 8 || !strings.EqualFold(fields[2], "udp") {
		return raw
	}
	comp, compErr := strconv.Atoi(fields[1])
	prio64, prioErr := strconv.ParseUint(fields[3], 10, 32)
	if compErr != nil || prioErr != nil {
		return raw
	}
	ip := parseCandidateIP(fields[4])
	if ip == nil {
		return raw
	}
	candType := ""
	for i := 6; i+1 < len(fields); i++ {
		if strings.EqualFold(fields[i], "typ") {
			candType = strings.ToLower(fields[i+1])
			break
		}
	}
	if candType == "" {
		return raw
	}

	origPrio := uint32(prio64)
	newPrio := origPrio
	switch {
	case isGlobalUnicastIPv6(ip) && candType == "host":
		desired := iceCandidatePriority(ipv6HostTypePref, 65535, comp)
		if origPrio < desired {
			newPrio = desired
		}
	case isGlobalUnicastIPv6(ip) && candType == "srflx":
		desired := iceCandidatePriority(ipv6SrflxTypePref, 65535, comp)
		if origPrio < desired {
			newPrio = desired
		}
	case ip.To4() != nil && candType == "host":
		capped := iceCandidatePriority(ipv4HostTypePrefCap, 65535, comp)
		if origPrio > capped {
			newPrio = capped
		}
	default:
		return raw
	}

	if newPrio == origPrio {
		return raw
	}
	fields[3] = strconv.FormatUint(uint64(newPrio), 10)
	rebuilt := strings.Join(fields, " ")
	if hasAttrPrefix {
		return "a=" + rebuilt
	}
	return rebuilt
}

// PrioritizeICECandidateInit returns a copy of init with IPv6-first priority applied.
func PrioritizeICECandidateInit(init webrtc.ICECandidateInit) webrtc.ICECandidateInit {
	init.Candidate = PrioritizeICECandidateSDP(init.Candidate)
	return init
}

// IsGlobalIPv6CandidateSDP reports whether raw describes a candidate whose address is global unicast IPv6.
func IsGlobalIPv6CandidateSDP(raw string) bool {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "a="))
	fields := strings.Fields(trimmed)
	if len(fields) < 6 {
		return false
	}
	return isGlobalUnicastIPv6(parseCandidateIP(fields[4]))
}

// SortICECandidatesIPv6First stably orders buffered ICE candidates so global IPv6 candidates flush first.
func SortICECandidatesIPv6First(cands []webrtc.ICECandidateInit) {
	sort.SliceStable(cands, func(i, j int) bool {
		return IsGlobalIPv6CandidateSDP(cands[i].Candidate) && !IsGlobalIPv6CandidateSDP(cands[j].Candidate)
	})
}

func hasLocalGlobalIPv6(baseNet transport.Net) bool {
	if baseNet != nil {
		if ifaces, err := baseNet.Interfaces(); err == nil {
			for _, iface := range ifaces {
				if iface == nil || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || !allowICEInterface(iface.Name) {
					continue
				}
				addrs, err := iface.Addrs()
				if err != nil {
					continue
				}
				for _, addr := range addrs {
					if ip := addrIP(addr); isGlobalUnicastIPv6(ip) {
						return true
					}
				}
			}
			return false
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || !allowICEInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ip := addrIP(addr); isGlobalUnicastIPv6(ip) {
				return true
			}
		}
	}
	return false
}

func addrIP(addr net.Addr) net.IP {
	switch v := addr.(type) {
	case *net.IPNet:
		return v.IP
	case *net.IPAddr:
		return v.IP
	default:
		return nil
	}
}

func reorderInterfaceIPv6First(ifc *transport.Interface) *transport.Interface {
	if ifc == nil {
		return nil
	}
	addrs, err := ifc.Addrs()
	if err != nil || len(addrs) <= 1 {
		return ifc
	}
	var v6First, rest []net.Addr
	for _, addr := range addrs {
		if isGlobalUnicastIPv6(addrIP(addr)) {
			v6First = append(v6First, addr)
		} else {
			rest = append(rest, addr)
		}
	}
	if len(v6First) == 0 || len(rest) == 0 {
		return ifc
	}
	cloned := transport.NewInterface(ifc.Interface)
	for _, addr := range v6First {
		cloned.AddAddress(addr)
	}
	for _, addr := range rest {
		cloned.AddAddress(addr)
	}
	return cloned
}

func reorderInterfacesIPv6First(ifaces []*transport.Interface) []*transport.Interface {
	if len(ifaces) == 0 {
		return ifaces
	}
	out := make([]*transport.Interface, len(ifaces))
	for i, ifc := range ifaces {
		out[i] = reorderInterfaceIPv6First(ifc)
	}
	return out
}

func (n *punchNet) Interfaces() ([]*transport.Interface, error) {
	ifaces, err := n.Net.Interfaces()
	if err != nil {
		return nil, err
	}
	return reorderInterfacesIPv6First(ifaces), nil
}

func (n *punchNet) InterfaceByIndex(idx int) (*transport.Interface, error) {
	ifc, err := n.Net.InterfaceByIndex(idx)
	if err != nil {
		return nil, err
	}
	return reorderInterfaceIPv6First(ifc), nil
}

func (n *punchNet) InterfaceByName(name string) (*transport.Interface, error) {
	ifc, err := n.Net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	return reorderInterfaceIPv6First(ifc), nil
}

func (n *punchNet) ipv6Sockets() []*trackedUDPConn {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.conns6) == 0 {
		return nil
	}
	out := make([]*trackedUDPConn, 0, len(n.conns6))
	for _, tc := range n.conns6 {
		if tc != nil {
			out = append(out, tc)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].port < out[j].port
	})
	return out
}

// ObserveRemoteIPv6 proactively sends outbound ICE STUN binding probes from all
// local IPv6 host sockets toward remote global-unicast IPv6 candidates so home
// router SPI firewalls open immediately instead of waiting for periodic ICE retries.
func (h *hardNATPuncher) ObserveRemoteIPv6(ip net.IP, port int) {
	if h == nil || h.net == nil || !isGlobalUnicastIPv6(ip) || port <= 0 || port > 65535 {
		return
	}
	ip16 := ip.To16()
	key := net.JoinHostPort(ip16.String(), strconv.Itoa(port))
	h.mu.Lock()
	if h.stopped || h.ctx.Err() != nil {
		h.mu.Unlock()
		return
	}
	if h.seenIPv6Targets == nil {
		h.seenIPv6Targets = make(map[string]struct{})
	}
	if _, exists := h.seenIPv6Targets[key]; exists || len(h.seenIPv6Targets) >= maxPunchIPv6Targets {
		h.mu.Unlock()
		return
	}
	h.seenIPv6Targets[key] = struct{}{}
	h.wg.Add(1)
	h.mu.Unlock()

	go h.runIPv6Target(append(net.IP(nil), ip16...), port)
}

func (h *hardNATPuncher) runIPv6Target(remoteIP net.IP, port int) {
	defer h.wg.Done()

	h.mu.Lock()
	hasCreds := h.hasICECredsLocked()
	h.mu.Unlock()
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

	if len(h.net.ipv6Sockets()) == 0 {
		if !sleepCtx(h.ctx, 120*time.Millisecond) {
			return
		}
	}

	dst := &net.UDPAddr{IP: remoteIP, Port: port}
	offsets := []time.Duration{0, 35 * time.Millisecond, 100 * time.Millisecond, 260 * time.Millisecond, 600 * time.Millisecond}
	var prev time.Duration
	dpnpPayload := []byte(punchPayloadTag)
	for _, off := range offsets {
		if wait := off - prev; wait > 0 && !sleepCtx(h.ctx, wait) {
			return
		}
		prev = off
		sockets := h.net.ipv6Sockets()
		if len(sockets) == 0 {
			continue
		}
		h.mu.Lock()
		localUfrag := h.localUfrag
		remoteUfrag := h.remoteUfrag
		remotePwd := h.remotePwd
		stunReady := h.hasICECredsLocked()
		h.mu.Unlock()

		for _, sock := range sockets {
			payload := dpnpPayload
			if stunReady {
				if pkt, txID, ok := buildSTUNPunchPacketWithPriority(localUfrag, remoteUfrag, remotePwd, h.controlling.Load(), ipv6PunchPrflxPriority); ok {
					h.recordTxID(txID)
					payload = pkt
				}
			}
			_, _ = sock.WriteToUDP(payload, dst)
		}
	}
}
