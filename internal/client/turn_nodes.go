package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	stunMagicCookie     uint32 = 0x2112A442
	stunBindingRequest  uint16 = 0x0001
	defaultTURNProbeTTL        = 900 * time.Millisecond

	// DefaultUncappedCustomTURNMaxKbps is the effective relay bitrate cap
	// (100 Mbps) for user-configured custom TURN nodes with MaxKbps == 0
	// ("leave blank for unlimited"), unlocking P2P-grade auto bitrate,
	// 60/120 fps, and Sharp Text 4:4:4 instead of falling back to the 3.2 Mbps
	// legacy official relay ceiling.
	DefaultUncappedCustomTURNMaxKbps = 100_000
)

// TURNProbeResult captures the latency and reachability of a single TURN node.
type TURNProbeResult struct {
	Host      string
	Label     string
	Reachable bool
	RTT       time.Duration
	Transport string
	Err       string
}

// ExtractTURNNodes returns the list of TURN nodes from ICE credentials.
// When the signaling server provides structured TurnNodes metadata it is used
// directly; otherwise turn:/turns: URLs are grouped by host in order so newer
// clients work seamlessly against older servers.
func ExtractTURNNodes(creds ICECredentials) []TURNNode {
	if len(creds.TurnNodes) > 0 {
		out := make([]TURNNode, 0, len(creds.TurnNodes))
		seen := make(map[string]int, len(creds.TurnNodes))
		for _, node := range creds.TurnNodes {
			host := normalizeTURNNodeHost(node.Host)
			if host == "" {
				continue
			}
			urls := make([]string, 0, len(node.URLs))
			for _, u := range node.URLs {
				if trimmed := strings.TrimSpace(u); trimmed != "" {
					urls = append(urls, trimmed)
				}
			}
			if len(urls) == 0 {
				continue
			}
			if idx, ok := seen[host]; ok {
				out[idx].URLs = append(out[idx].URLs, urls...)
				if out[idx].Label == "" && strings.TrimSpace(node.Label) != "" {
					out[idx].Label = strings.TrimSpace(node.Label)
				}
				if out[idx].MaxKbps == 0 && node.MaxKbps > 0 {
					out[idx].MaxKbps = node.MaxKbps
				}
				if out[idx].Username == "" && node.Username != "" {
					out[idx].Username = node.Username
					out[idx].Credential = node.Credential
				}
				if node.Custom {
					out[idx].Custom = true
				}
				continue
			}
			seen[host] = len(out)
			out = append(out, TURNNode{
				Host:       host,
				Label:      strings.TrimSpace(node.Label),
				URLs:       urls,
				MaxKbps:    node.MaxKbps,
				Username:   node.Username,
				Credential: node.Credential,
				Custom:     node.Custom,
			})
		}
		if len(out) > 0 {
			return out
		}
	}

	seen := make(map[string]int)
	out := make([]TURNNode, 0, len(creds.URLs))
	for _, raw := range creds.URLs {
		host, _, _, isTURN := parseTURNURL(raw)
		if !isTURN || host == "" {
			continue
		}
		if idx, ok := seen[host]; ok {
			out[idx].URLs = append(out[idx].URLs, raw)
			continue
		}
		seen[host] = len(out)
		out = append(out, TURNNode{
			Host: host,
			URLs: []string{raw},
		})
	}
	return out
}

// ProbeTURNNodes concurrently probes each TURN node's RTT using a lightweight
// RFC 5389 UDP STUN Binding Request with a TCP handshake fallback. Results are
// returned in the same order as nodes.
func ProbeTURNNodes(ctx context.Context, nodes []TURNNode) []TURNProbeResult {
	if len(nodes) == 0 {
		return nil
	}
	results := make([]TURNProbeResult, len(nodes))
	var wg sync.WaitGroup
	for i, node := range nodes {
		wg.Add(1)
		go func(idx int, n TURNNode) {
			defer wg.Done()
			results[idx] = probeSingleTURNNode(ctx, n)
		}(i, node)
	}
	wg.Wait()
	return results
}

func probeSingleTURNNode(parent context.Context, node TURNNode) TURNProbeResult {
	res := TURNProbeResult{
		Host:  normalizeTURNNodeHost(node.Host),
		Label: strings.TrimSpace(node.Label),
	}
	udpAddr, tcpAddr := probeEndpointsForNode(node)
	if udpAddr == "" && tcpAddr == "" {
		res.Err = "no TURN endpoint"
		return res
	}

	probeCtx := parent
	var cancel context.CancelFunc
	if _, hasDeadline := parent.Deadline(); !hasDeadline {
		probeCtx, cancel = context.WithTimeout(parent, defaultTURNProbeTTL)
		defer cancel()
	}

	var lastErr error
	if udpAddr != "" {
		rtt, err := probeUDPSTUN(probeCtx, udpAddr)
		if err == nil {
			res.Reachable = true
			res.RTT = rtt
			res.Transport = "udp"
			return res
		}
		lastErr = err
	}
	if tcpAddr != "" {
		rtt, err := probeTCPHandshake(probeCtx, tcpAddr)
		if err == nil {
			res.Reachable = true
			res.RTT = rtt
			res.Transport = "tcp"
			return res
		}
		lastErr = err
	}
	if lastErr != nil {
		res.Err = lastErr.Error()
	}
	return res
}

func probeEndpointsForNode(node TURNNode) (udpAddr, tcpAddr string) {
	for _, raw := range node.URLs {
		host, port, transport, isTURN := parseTURNURL(raw)
		if !isTURN || host == "" || port == "" {
			continue
		}
		addr := net.JoinHostPort(host, port)
		switch transport {
		case "udp":
			if udpAddr == "" {
				udpAddr = addr
			}
		case "tcp":
			if tcpAddr == "" {
				tcpAddr = addr
			}
		}
	}
	if tcpAddr == "" && udpAddr != "" {
		tcpAddr = udpAddr
	}
	return udpAddr, tcpAddr
}

func probeUDPSTUN(ctx context.Context, addr string) (time.Duration, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(defaultTURNProbeTTL))
	}

	var req [20]byte
	binary.BigEndian.PutUint16(req[0:2], stunBindingRequest)
	binary.BigEndian.PutUint16(req[2:4], 0)
	binary.BigEndian.PutUint32(req[4:8], stunMagicCookie)
	if _, err := rand.Read(req[8:20]); err != nil {
		return 0, err
	}

	start := time.Now()
	if _, err := conn.Write(req[:]); err != nil {
		return 0, err
	}
	var resp [1500]byte
	n, err := conn.Read(resp[:])
	if err != nil {
		return 0, err
	}
	rtt := time.Since(start)
	if n < 20 || binary.BigEndian.Uint32(resp[4:8]) != stunMagicCookie || !bytes.Equal(resp[8:20], req[8:20]) {
		return 0, net.InvalidAddrError("invalid STUN response")
	}
	if rtt < time.Millisecond {
		rtt = time.Millisecond
	}
	return rtt, nil
}

func probeTCPHandshake(ctx context.Context, addr string) (time.Duration, error) {
	var dialer net.Dialer
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	rtt := time.Since(start)
	_ = conn.Close()
	if rtt < time.Millisecond {
		rtt = time.Millisecond
	}
	return rtt, nil
}

// SelectTURNCredentials narrows creds to a single TURN node for the controller.
//
// When preferredHost is non-empty and matches an available TURN node, that node
// is pinned (manual mode). Otherwise (auto mode, or if a stale preferredHost is
// no longer offered by the server), the reachable node with the lowest probed
// RTT is selected. If no reachable probe matches, creds is returned unchanged
// with an empty chosenHost so WebRTC can fall back to all configured nodes.
func SelectTURNCredentials(creds ICECredentials, preferredHost string, probes []TURNProbeResult) (ICECredentials, string) {
	nodes := ExtractTURNNodes(creds)
	if len(nodes) == 0 {
		return creds, ""
	}
	nodeOrder := make(map[string]int, len(nodes))
	for i, n := range nodes {
		nodeOrder[n.Host] = i
	}

	targetHost := ""
	if pref := normalizeTURNNodeHost(preferredHost); pref != "" {
		if _, ok := nodeOrder[pref]; ok {
			targetHost = pref
		}
	}

	if targetHost == "" {
		var bestHost string
		var bestRTT time.Duration
		bestOrder := len(nodes) + 1
		bestIsUDP := false
		for _, p := range probes {
			if !p.Reachable || p.RTT <= 0 {
				continue
			}
			host := normalizeTURNNodeHost(p.Host)
			order, ok := nodeOrder[host]
			if !ok {
				continue
			}
			isUDP := p.Transport == "udp"
			better := bestHost == "" ||
				p.RTT < bestRTT ||
				(p.RTT == bestRTT && isUDP && !bestIsUDP) ||
				(p.RTT == bestRTT && isUDP == bestIsUDP && order < bestOrder)
			if better {
				bestHost = host
				bestRTT = p.RTT
				bestOrder = order
				bestIsUDP = isUDP
			}
		}
		targetHost = bestHost
	}

	if targetHost == "" {
		return creds, ""
	}

	filteredURLs := make([]string, 0, len(creds.URLs))
	matchedTURN := 0
	for _, raw := range creds.URLs {
		host, _, _, isTURN := parseTURNURL(raw)
		if !isTURN {
			filteredURLs = append(filteredURLs, raw)
			continue
		}
		if host == targetHost {
			filteredURLs = append(filteredURLs, raw)
			matchedTURN++
		}
	}
	if matchedTURN == 0 {
		return creds, ""
	}

	out := creds
	out.URLs = filteredURLs
	if len(creds.TurnNodes) > 0 {
		for _, node := range creds.TurnNodes {
			if normalizeTURNNodeHost(node.Host) == targetHost {
				out.TurnNodes = []TURNNode{node}
				if node.Username != "" {
					out.Username = node.Username
					out.Credential = node.Credential
				}
				break
			}
		}
	}
	return out, targetHost
}

// PrioritizeTURNCredentials moves TURN URLs matching preferredHost to the front
// of the TURN list while keeping other TURN servers as fallbacks. Used on the
// host agent when a controller hints its chosen TURN node via session.request.
func PrioritizeTURNCredentials(creds ICECredentials, preferredHost string) ICECredentials {
	pref := normalizeTURNNodeHost(preferredHost)
	if pref == "" {
		return creds
	}
	stunURLs := make([]string, 0, len(creds.URLs))
	preferredTURN := make([]string, 0, len(creds.URLs))
	otherTURN := make([]string, 0, len(creds.URLs))
	for _, raw := range creds.URLs {
		host, _, _, isTURN := parseTURNURL(raw)
		if !isTURN {
			stunURLs = append(stunURLs, raw)
			continue
		}
		if host == pref {
			preferredTURN = append(preferredTURN, raw)
		} else {
			otherTURN = append(otherTURN, raw)
		}
	}
	if len(preferredTURN) == 0 {
		return creds
	}
	out := creds
	out.URLs = make([]string, 0, len(creds.URLs))
	out.URLs = append(out.URLs, stunURLs...)
	out.URLs = append(out.URLs, preferredTURN...)
	out.URLs = append(out.URLs, otherTURN...)
	if len(creds.TurnNodes) > 0 {
		reordered := make([]TURNNode, 0, len(creds.TurnNodes))
		for _, n := range creds.TurnNodes {
			if normalizeTURNNodeHost(n.Host) == pref {
				reordered = append(reordered, n)
			}
		}
		for _, n := range creds.TurnNodes {
			if normalizeTURNNodeHost(n.Host) != pref {
				reordered = append(reordered, n)
			}
		}
		out.TurnNodes = reordered
	}
	return out
}

func effectiveTURNNodeMaxKbps(n TURNNode) int {
	if n.MaxKbps >= 1000 && n.MaxKbps <= 1_000_000 {
		return n.MaxKbps
	}
	if n.Custom && n.MaxKbps == 0 {
		return DefaultUncappedCustomTURNMaxKbps
	}
	return 0
}

// TURNNodeMaxKbps returns the effective relay video bitrate cap (in kbps)
// for host, or 0 if unset on a non-custom node. Custom TURN nodes with
// MaxKbps == 0 ("unlimited") resolve to DefaultUncappedCustomTURNMaxKbps
// (100 Mbps). When host is empty and all nodes carry an effective cap, the
// conservative minimum cap across nodes is returned.
func TURNNodeMaxKbps(creds ICECredentials, host string) int {
	if len(creds.TurnNodes) == 0 {
		return 0
	}
	if norm := normalizeTURNNodeHost(host); norm != "" {
		for _, n := range creds.TurnNodes {
			if normalizeTURNNodeHost(n.Host) == norm {
				return effectiveTURNNodeMaxKbps(n)
			}
		}
	}
	minCap := 0
	for _, n := range creds.TurnNodes {
		if normalizeTURNNodeHost(n.Host) == "" {
			continue
		}
		capKbps := effectiveTURNNodeMaxKbps(n)
		if capKbps == 0 {
			return 0
		}
		if minCap == 0 || capKbps < minCap {
			minCap = capKbps
		}
	}
	return minCap
}

func normalizeTURNNodeHost(raw string) string {
	return strings.ToLower(strings.TrimSpace(strings.Trim(raw, "[]")))
}

func parseTURNURL(raw string) (host, port, transport string, isTURN bool) {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	var rest string
	defaultPort := "3478"
	defaultTransport := "udp"
	switch {
	case strings.HasPrefix(lower, "turns:"):
		rest = trimmed[len("turns:"):]
		defaultPort = "5349"
		defaultTransport = "tcp"
	case strings.HasPrefix(lower, "turn:"):
		rest = trimmed[len("turn:"):]
	default:
		return "", "", "", false
	}

	hostPort, rawQuery, _ := strings.Cut(rest, "?")
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return "", "", "", false
	}
	if h, p, err := net.SplitHostPort(hostPort); err == nil {
		host = normalizeTURNNodeHost(h)
		port = strings.TrimSpace(p)
	} else {
		host = normalizeTURNNodeHost(hostPort)
		port = defaultPort
	}
	if host == "" || strings.ContainsAny(host, "/?#@") {
		return "", "", "", false
	}
	if port == "" {
		port = defaultPort
	}

	transport = defaultTransport
	for _, kv := range strings.Split(rawQuery, "&") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "transport") {
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "tcp":
				transport = "tcp"
			case "udp":
				transport = "udp"
			}
		}
	}
	return host, port, transport, true
}
