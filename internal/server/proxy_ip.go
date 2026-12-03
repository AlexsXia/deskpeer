package server

import (
	"net/http"
	"net/netip"
	"strings"
)

// Official Cloudflare proxy IP ranges (https://www.cloudflare.com/ips/).
var cloudflareProxyCIDRs = []string{
	// IPv4
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	// IPv6
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
}

func buildTrustedProxyPrefixes(trustCF bool, extra []string) []netip.Prefix {
	var prefixes []netip.Prefix
	appendEntry := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if p, err := netip.ParsePrefix(trimmed); err == nil {
			prefixes = append(prefixes, p.Masked())
			return
		}
		if addr, err := netip.ParseAddr(trimmed); err == nil {
			unmapped := addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(unmapped, unmapped.BitLen()))
		}
	}
	for _, raw := range extra {
		appendEntry(raw)
	}
	if trustCF {
		for _, cidr := range cloudflareProxyCIDRs {
			appendEntry(cidr)
		}
	}
	return prefixes
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	if s == nil || len(s.trustedProxies) == 0 || !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(unmapped) {
			return true
		}
	}
	return false
}

func (s *Server) clientIP(r *http.Request) string {
	host := clientIP(r)
	peerAddr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peerAddr = peerAddr.Unmap()
	if !s.isTrustedProxy(peerAddr) {
		return peerAddr.String()
	}
	if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
		if addr, err := netip.ParseAddr(cfIP); err == nil {
			return addr.Unmap().String()
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			if candidate == "" {
				continue
			}
			addr, err := netip.ParseAddr(candidate)
			if err != nil {
				continue
			}
			unmapped := addr.Unmap()
			if !s.isTrustedProxy(unmapped) {
				return unmapped.String()
			}
		}
	}
	return peerAddr.String()
}

func (s *Server) rateLimitIP(r *http.Request) string {
	return rateLimitKeyForHost(s.clientIP(r))
}
