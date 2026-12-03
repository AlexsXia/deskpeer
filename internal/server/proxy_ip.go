package server

import (
	"log/slog"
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

func parseProxyPrefix(raw string) (netip.Prefix, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Prefix{}, false
	}
	if p, err := netip.ParsePrefix(trimmed); err == nil {
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			return netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96).Masked(), true
		}
		return p.Masked(), true
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		unmapped := addr.Unmap()
		return netip.PrefixFrom(unmapped, unmapped.BitLen()), true
	}
	return netip.Prefix{}, false
}

func parseTrustedProxyPrefixes(entries []string, logger *slog.Logger) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, raw := range entries {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		p, ok := parseProxyPrefix(raw)
		if !ok {
			if logger != nil {
				logger.Warn("ignoring invalid DESKPEER_TRUSTED_PROXIES entry", "entry", raw)
			}
			continue
		}
		prefixes = append(prefixes, p)
	}
	return prefixes
}

func buildCloudflareProxyPrefixes(trustCF bool) []netip.Prefix {
	if !trustCF {
		return nil
	}
	var prefixes []netip.Prefix
	for _, cidr := range cloudflareProxyCIDRs {
		if p, ok := parseProxyPrefix(cidr); ok {
			prefixes = append(prefixes, p)
		}
	}
	return prefixes
}

func matchProxyPrefix(addr netip.Addr, prefixes []netip.Prefix) bool {
	if len(prefixes) == 0 || !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, prefix := range prefixes {
		if prefix.Contains(unmapped) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	if s == nil {
		return false
	}
	return matchProxyPrefix(addr, s.trustedProxies)
}

func (s *Server) isCloudflareProxy(addr netip.Addr) bool {
	if s == nil {
		return false
	}
	return matchProxyPrefix(addr, s.cfProxies)
}

func (s *Server) isAnyTrustedProxy(addr netip.Addr) bool {
	return s.isTrustedProxy(addr) || s.isCloudflareProxy(addr)
}

func singleValidHeaderIP(vals []string) (netip.Addr, bool) {
	if len(vals) != 1 {
		return netip.Addr{}, false
	}
	raw := strings.TrimSpace(vals[0])
	if raw == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func (s *Server) clientIP(r *http.Request) string {
	host := clientIP(r)
	peerAddr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peerAddr = peerAddr.Unmap()
	if !s.isAnyTrustedProxy(peerAddr) {
		return peerAddr.String()
	}

	if s.cfg.TrustCloudflareProxy && s.isCloudflareProxy(peerAddr) {
		if addr, ok := singleValidHeaderIP(r.Header.Values("CF-Connecting-IP")); ok {
			return addr.String()
		}
	}

	if xffVals := r.Header.Values("X-Forwarded-For"); len(xffVals) > 0 {
		sawCFHop := s.cfg.TrustCloudflareProxy && s.isCloudflareProxy(peerAddr)
		for hIdx := len(xffVals) - 1; hIdx >= 0; hIdx-- {
			if strings.TrimSpace(xffVals[hIdx]) == "" {
				continue
			}
			parts := strings.Split(xffVals[hIdx], ",")
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := strings.TrimSpace(parts[i])
				if candidate == "" {
					return peerAddr.String()
				}
				addr, parseErr := netip.ParseAddr(candidate)
				if parseErr != nil {
					// Fail closed on malformed XFF hops instead of skipping past attacker input.
					return peerAddr.String()
				}
				unmapped := addr.Unmap()
				if s.cfg.TrustCloudflareProxy && s.isCloudflareProxy(unmapped) {
					sawCFHop = true
					continue
				}
				if s.isTrustedProxy(unmapped) {
					continue
				}
				if sawCFHop && s.cfg.TrustCloudflareProxy {
					if cfAddr, ok := singleValidHeaderIP(r.Header.Values("CF-Connecting-IP")); ok {
						return cfAddr.String()
					}
				}
				return unmapped.String()
			}
		}
	}

	return peerAddr.String()
}

func (s *Server) rateLimitIP(r *http.Request) string {
	return rateLimitKeyForHost(s.clientIP(r))
}
