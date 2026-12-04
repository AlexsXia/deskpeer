package natprobe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	TypeUnknown             = "unknown"
	TypeCone                = "cone"
	TypeSymmetricSequential = "symmetric-sequential"
	TypeSymmetricRandom     = "symmetric-random"

	defaultSTUNPort      = 3478
	defaultProbeTimeout  = 3000 * time.Millisecond
	singleQueryTimeout   = 350 * time.Millisecond
	secondarySTUNBudget  = 380 * time.Millisecond
	positiveCacheTTL     = 10 * time.Minute
	staleCacheTTL        = 60 * time.Minute
	negativeCacheTTL     = 2 * time.Minute
	stunHeaderSize       = 20
	stunBindingRequest   = 0x0001
	stunBindingSuccess   = 0x0101
	stunMagicCookie      = uint32(0x2112A442)
	attrMappedAddress    = 0x0001
	attrXORMappedAddress = 0x0020
)

// Result describes the detected NAT mapping behavior and sequential port stride.
type Result struct {
	Type              string
	PortStep          int
	PublicIP          string
	SecondaryPublicIP string
	PrimaryPort       int
	SecondaryPort     int
	ProbedAt          time.Time
}

// IsMultiIP reports whether primary and secondary STUN destinations observed different public IPv4 addresses
// (for example due to multi-IP CGNAT pools or split-tunnel/proxy routing).
func (r Result) IsMultiIP() bool {
	return r.PublicIP != "" && r.SecondaryPublicIP != "" && r.PublicIP != r.SecondaryPublicIP
}

// Prober performs and caches dual-port STUN NAT classification.
type Prober struct {
	probeFn func(ctx context.Context, primary, secondary string) Result

	mu                  sync.Mutex
	gen                 uint64
	cacheKey            string
	cacheFingerprint    string
	cacheHasFingerprint bool
	cached              Result
	hasCache            bool
	lastGoodKey         string
	lastGoodPrimaryKey  string
	lastGood            Result
	hasLastGood         bool
	inflight            *probeWait
}

type probeWait struct {
	done chan struct{}
	key  string
	gen  uint64
	res  Result
}

var (
	defaultOnce             sync.Once
	defaultProber           *Prober
	primarySTUNFallbackPort = defaultSTUNPort

	defaultFallbackSTUNAddrs = []string{
		"stun.chat.bilibili.com:3478",
		"stun.cloudflare.com:3478",
	}
)

// Default returns the process-wide cached STUN NAT prober.
func Default() *Prober {
	defaultOnce.Do(func() {
		defaultProber = NewProber(nil)
	})
	return defaultProber
}

// NewProber constructs a Prober, optionally overriding the low-level probe function for tests.
func NewProber(probeFn func(ctx context.Context, primary, secondary string) Result) *Prober {
	if probeFn == nil {
		probeFn = Probe
	}
	return &Prober{probeFn: probeFn}
}

// Cached returns the most recent non-expired Result without network I/O.
func (p *Prober) Cached() Result {
	if p == nil {
		return Result{Type: TypeUnknown}
	}
	fp := localIPv4Fingerprint()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.hasCache || (p.cacheHasFingerprint && p.cacheFingerprint != fp) || cacheExpired(p.cached, time.Now()) {
		return Result{Type: TypeUnknown}
	}
	return p.cached
}

// Invalidate clears cached probe results and detaches any in-flight probe so the next WaitOrCached/WarmUp re-probes.
func (p *Prober) Invalidate() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.gen++
	p.inflight = nil
	p.cacheKey = ""
	p.cacheFingerprint = ""
	p.cacheHasFingerprint = false
	p.cached = Result{}
	p.hasCache = false
	p.lastGoodKey = ""
	p.lastGoodPrimaryKey = ""
	p.lastGood = Result{}
	p.hasLastGood = false
	p.mu.Unlock()
}

func probeCacheKey(primary, secondary, fingerprint string) string {
	return primary + "|" + secondary + "|" + fingerprint
}

func probePrimaryCacheKey(primary, fingerprint string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(primary))
	if err != nil {
		host = strings.TrimSpace(primary)
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" {
		return ""
	}
	return host + "|" + fingerprint
}

func localIPv4Fingerprint() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var addrs []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		ifAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range ifAddrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
				continue
			}
			if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
				continue
			}
			addrs = append(addrs, ip4.String())
		}
	}
	sort.Strings(addrs)
	return strings.Join(addrs, ",")
}

// DefaultSTUNURLFromServer derives a default UDP STUN URL from a DeskPeer signaling URL.
func DefaultSTUNURLFromServer(serverURL string) string {
	trimmed := strings.TrimSpace(serverURL)
	if trimmed == "" {
		return ""
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	host := strings.TrimSpace(strings.Trim(parsed.Hostname(), "[]"))
	if host == "" {
		return ""
	}
	if net.ParseIP(host) != nil {
		return "stun:" + net.JoinHostPort(host, strconv.Itoa(defaultSTUNPort))
	}
	lower := strings.ToLower(host)
	if strings.HasPrefix(lower, "signal.") && len(host) > len("signal.") {
		host = "stun." + host[len("signal."):]
	} else if !strings.HasPrefix(lower, "stun.") {
		host = "stun." + host
	}
	return "stun:" + net.JoinHostPort(host, strconv.Itoa(defaultSTUNPort))
}

// DefaultWarmUpSTUNURLs returns STUN URLs suited for startup NAT probing against
// the server host plus a distinct domestic public STUN endpoint so warm-up covers
// Endpoint-Independent vs. Address-Dependent Mapping without relying solely on
// same-host alternate ports.
func DefaultWarmUpSTUNURLs(serverURL string) []string {
	primary := DefaultSTUNURLFromServer(serverURL)
	if primary == "" {
		return nil
	}
	return []string{primary, "stun:" + defaultFallbackSTUNAddrs[0]}
}

// WaitOrCached returns a fresh cached result if present, or triggers WarmUp in the
// background and waits up to maxWait before falling back to a recent stale result or unknown.
func (p *Prober) WaitOrCached(ctx context.Context, iceURLs []string, maxWait time.Duration) Result {
	if p == nil {
		return Result{Type: TypeUnknown}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	var staleFallback Result
	var hasStale bool
	primary, secondary, hasPair := ResolveSTUNPair(iceURLs)
	fp := localIPv4Fingerprint()
	wantKey := ""
	wantPrimaryKey := ""
	if hasPair {
		wantKey = probeCacheKey(primary, secondary, fp)
		wantPrimaryKey = probePrimaryCacheKey(primary, fp)
	}

	p.mu.Lock()
	keyMatches := !hasPair || p.cacheKey == "" || p.cacheKey == wantKey
	lastGoodMatches := !hasPair || p.lastGoodKey == "" || p.lastGoodKey == wantKey ||
		(wantPrimaryKey != "" && p.lastGoodPrimaryKey == wantPrimaryKey)
	if p.hasLastGood && lastGoodMatches &&
		p.lastGood.Type != "" && p.lastGood.Type != TypeUnknown &&
		!p.lastGood.ProbedAt.IsZero() && now.Sub(p.lastGood.ProbedAt) < staleCacheTTL {
		staleFallback = p.lastGood
		hasStale = true
	} else if p.hasCache && keyMatches && p.cached.Type != "" && p.cached.Type != TypeUnknown &&
		!p.cached.ProbedAt.IsZero() && now.Sub(p.cached.ProbedAt) < staleCacheTTL {
		staleFallback = p.cached
		hasStale = true
	}
	if p.hasCache && keyMatches && !cacheExpired(p.cached, now) {
		res := p.cached
		p.mu.Unlock()
		if (res.Type == "" || res.Type == TypeUnknown) && hasStale {
			return staleFallback
		}
		return res
	}
	if !keyMatches && p.hasLastGood && lastGoodMatches &&
		p.lastGood.Type != "" && p.lastGood.Type != TypeUnknown &&
		!cacheExpired(p.lastGood, now) {
		res := p.lastGood
		needBgRefresh := hasPair && p.cacheKey != wantKey
		p.mu.Unlock()
		if needBgRefresh {
			urlsCopy := append([]string(nil), iceURLs...)
			go func() {
				_ = p.WarmUp(context.Background(), urlsCopy)
			}()
		}
		return res
	}
	p.mu.Unlock()

	if maxWait <= 0 {
		maxWait = 400 * time.Millisecond
	}
	resCh := make(chan Result, 1)
	go func() {
		resCh <- p.WarmUp(context.Background(), iceURLs)
	}()

	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	select {
	case res := <-resCh:
		if res.Type != "" && res.Type != TypeUnknown {
			return res
		}
		if hasStale {
			return staleFallback
		}
		return Result{Type: TypeUnknown}
	case <-timer.C:
		if hasStale {
			return staleFallback
		}
		return Result{Type: TypeUnknown}
	case <-ctx.Done():
		if hasStale {
			return staleFallback
		}
		return Result{Type: TypeUnknown}
	}
}

// WarmUp runs or returns a cached dual-port STUN probe.
func (p *Prober) WarmUp(ctx context.Context, iceURLs []string) Result {
	if p == nil {
		return Result{Type: TypeUnknown}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	primary, secondary, ok := ResolveSTUNPair(iceURLs)
	if !ok {
		return Result{Type: TypeUnknown}
	}
	fp := localIPv4Fingerprint()
	wantKey := probeCacheKey(primary, secondary, fp)
	now := time.Now()
	p.mu.Lock()
	if p.hasCache && (p.cacheKey == "" || p.cacheKey == wantKey) && !cacheExpired(p.cached, now) {
		res := p.cached
		p.mu.Unlock()
		return res
	}
	curGen := p.gen
	if p.inflight != nil && p.inflight.gen == curGen && p.inflight.key == wantKey {
		wait := p.inflight
		p.mu.Unlock()
		select {
		case <-wait.done:
			return wait.res
		case <-ctx.Done():
			return Result{Type: TypeUnknown}
		}
	}
	wait := &probeWait{done: make(chan struct{}), key: wantKey, gen: curGen}
	p.inflight = wait
	p.mu.Unlock()

	go func() {
		probeCtx, cancel := context.WithTimeout(context.Background(), defaultProbeTimeout)
		res := p.probeFn(probeCtx, primary, secondary)
		cancel()

		if res.Type == "" {
			res.Type = TypeUnknown
		}
		if res.ProbedAt.IsZero() {
			res.ProbedAt = time.Now()
		}

		p.mu.Lock()
		if p.gen == curGen {
			p.cacheKey = wantKey
			p.cacheFingerprint = fp
			p.cacheHasFingerprint = true
			p.cached = res
			p.hasCache = true
			if res.Type != TypeUnknown {
				p.lastGoodKey = wantKey
				p.lastGoodPrimaryKey = probePrimaryCacheKey(primary, fp)
				p.lastGood = res
				p.hasLastGood = true
			}
		}
		if p.inflight == wait {
			p.inflight = nil
		}
		wait.res = res
		close(wait.done)
		p.mu.Unlock()
	}()

	select {
	case <-wait.done:
		return wait.res
	case <-ctx.Done():
		return Result{Type: TypeUnknown}
	}
}

func cacheExpired(res Result, now time.Time) bool {
	if res.ProbedAt.IsZero() {
		return true
	}
	ttl := positiveCacheTTL
	if res.Type == "" || res.Type == TypeUnknown {
		ttl = negativeCacheTTL
	}
	return now.Sub(res.ProbedAt) >= ttl
}

// ResolveSTUNPair extracts primary and secondary STUN UDP endpoints.
// When multiple stun:/stuns: URLs are configured with distinct hosts, it pairs the primary
// host with the first different-host STUN endpoint so RFC 5780 can distinguish EIM from ADM NATs;
// otherwise it falls back to port+1 (or DESKPEER_STUN_ALT_ADDR when set).
func ResolveSTUNPair(iceURLs []string) (primary, secondary string, ok bool) {
	type stunCandidate struct {
		host string
		port int
	}
	altOverride := strings.TrimSpace(os.Getenv("DESKPEER_STUN_ALT_ADDR"))
	var stunCands []stunCandidate
	var stunsCands []stunCandidate
	var fallbackHost string
	for _, raw := range iceURLs {
		trimmed := strings.TrimSpace(raw)
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "stun:"):
			host, port, valid := splitICEHostPort(trimmed[len("stun:"):], defaultSTUNPort)
			if valid {
				stunCands = append(stunCands, stunCandidate{host: host, port: port})
			}
		case strings.HasPrefix(lower, "stuns:"):
			host, port, valid := splitICEHostPort(trimmed[len("stuns:"):], defaultSTUNPort)
			if valid {
				// STUN over UDP uses standard port 3478 even if stuns URL is present.
				if port == 5349 {
					port = defaultSTUNPort
				}
				stunsCands = append(stunsCands, stunCandidate{host: host, port: port})
			}
		case strings.HasPrefix(lower, "turn:") || strings.HasPrefix(lower, "turns:"):
			if fallbackHost == "" {
				rest := trimmed[strings.IndexByte(trimmed, ':')+1:]
				if host, _, valid := splitICEHostPort(rest, defaultSTUNPort); valid {
					if net.ParseIP(host) == nil {
						lowerHost := strings.ToLower(host)
						if !strings.HasPrefix(lowerHost, "stun.") {
							host = "stun." + strings.TrimPrefix(lowerHost, "turn.")
						}
					}
					fallbackHost = host
				}
			}
		}
	}
	allCands := append(stunCands, stunsCands...)
	if len(allCands) > 0 {
		p := allCands[0]
		primary = net.JoinHostPort(p.host, strconv.Itoa(p.port))
		if altOverride != "" {
			secondary = altOverride
			return primary, secondary, primary != "" && secondary != ""
		}
		for _, c := range allCands[1:] {
			if !strings.EqualFold(c.host, p.host) {
				secondary = net.JoinHostPort(c.host, strconv.Itoa(c.port))
				return primary, secondary, true
			}
		}
		if p.port < 65535 {
			secondary = net.JoinHostPort(p.host, strconv.Itoa(p.port+1))
			return primary, secondary, true
		}
		return primary, "", false
	}
	if fallbackHost == "" {
		return "", "", false
	}
	primary = net.JoinHostPort(fallbackHost, strconv.Itoa(defaultSTUNPort))
	if altOverride != "" {
		secondary = altOverride
	} else {
		secondary = net.JoinHostPort(fallbackHost, strconv.Itoa(defaultSTUNPort+1))
	}
	return primary, secondary, true
}

func splitICEHostPort(raw string, fallbackPort int) (string, int, bool) {
	hostPort, _, _ := strings.Cut(raw, "?")
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return "", 0, false
	}
	if host, portStr, err := net.SplitHostPort(hostPort); err == nil {
		host = strings.Trim(host, "[]")
		p, err := strconv.Atoi(portStr)
		if host == "" || err != nil || p <= 0 || p > 65535 {
			return "", 0, false
		}
		return host, p, true
	}
	host := strings.Trim(hostPort, "[]")
	if host == "" || strings.Contains(host, ":") {
		return "", 0, false
	}
	return host, fallbackPort, true
}

// Probe sends RFC 5389 STUN Binding requests to primaryAddr and secondaryAddr from the same UDP socket
// and classifies Cone vs. Sequential Symmetric (with PortStep) vs. Random Symmetric NAT.
func Probe(ctx context.Context, primaryAddr, secondaryAddr string) Result {
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	pAddr, err := resolveUDP4(ctx, primaryAddr)
	if err != nil {
		return Result{Type: TypeUnknown, ProbedAt: now}
	}
	var sAddr *net.UDPAddr
	if pHost, _, err1 := net.SplitHostPort(strings.TrimSpace(primaryAddr)); err1 == nil {
		if sHost, sPortStr, err2 := net.SplitHostPort(strings.TrimSpace(secondaryAddr)); err2 == nil && strings.EqualFold(strings.Trim(pHost, "[]"), strings.Trim(sHost, "[]")) {
			if sPort, err3 := strconv.Atoi(sPortStr); err3 == nil && sPort > 0 && sPort <= 65535 {
				sAddr = &net.UDPAddr{IP: append(net.IP(nil), pAddr.IP...), Port: sPort}
			}
		}
	}
	if sAddr == nil {
		if resolved, err := resolveUDP4(ctx, secondaryAddr); err == nil {
			sAddr = resolved
		}
	}

	var sameHostAlt *net.UDPAddr
	if (sAddr == nil || !sAddr.IP.Equal(pAddr.IP)) && pAddr.Port < 65535 {
		sameHostAlt = &net.UDPAddr{IP: append(net.IP(nil), pAddr.IP...), Port: pAddr.Port + 1}
	}
	return probePair(ctx, pAddr, sAddr, sameHostAlt, now)
}

func probePair(ctx context.Context, pAddr, sAddr, sameHostAlt *net.UDPAddr, now time.Time) Result {
	conn1, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return Result{Type: TypeUnknown, ProbedAt: now}
	}
	defer conn1.Close()

	ip1, port1, ok1 := querySTUN(ctx, conn1, pAddr)
	if !ok1 && pAddr.Port == primarySTUNFallbackPort && pAddr.Port < 65535 {
		altPrimary := &net.UDPAddr{IP: append(net.IP(nil), pAddr.IP...), Port: pAddr.Port + 1}
		if ipAlt, portAlt, okAlt := querySTUN(ctx, conn1, altPrimary); okAlt {
			ip1, port1, ok1 = ipAlt, portAlt, true
			pAddr = altPrimary
			if sameHostAlt != nil && sameHostAlt.IP.Equal(altPrimary.IP) && sameHostAlt.Port == altPrimary.Port {
				sameHostAlt = nil
			}
		}
	}
	if !ok1 {
		return Result{Type: TypeUnknown, ProbedAt: time.Now()}
	}

	// Query secondary STUN port first within budget before falling back to alternate public STUN hosts.
	var ip2 string
	var port2 int
	var ok2 bool
	if sAddr != nil && !(sAddr.IP.Equal(pAddr.IP) && sAddr.Port == pAddr.Port) {
		ip2, port2, ok2 = querySTUNWithBudget(ctx, conn1, sAddr, secondarySTUNBudget)
	}
	queryFallbackMatch := func(skipSecondary bool) (string, int, bool, string, int, bool) {
		var mismatchIP string
		var mismatchPort int
		var hasMismatch bool
		for _, fallbackAddr := range defaultFallbackSTUNAddrs {
			if ctx.Err() != nil {
				break
			}
			if pAddr.IP.IsLoopback() && !isLoopbackTarget(fallbackAddr) {
				continue
			}
			candCtx, candCancel := context.WithTimeout(ctx, singleQueryTimeout)
			candAddr, candErr := resolveUDP4(candCtx, fallbackAddr)
			var candIP string
			var candPort int
			var candOK bool
			if candErr == nil &&
				!(candAddr.IP.Equal(pAddr.IP) && candAddr.Port == pAddr.Port) &&
				!(pAddr.IP.IsLoopback() && !candAddr.IP.IsLoopback()) &&
				(!skipSecondary || sAddr == nil || !(candAddr.IP.Equal(sAddr.IP) && candAddr.Port == sAddr.Port)) {
				candIP, candPort, candOK = querySTUNWithBudget(candCtx, conn1, candAddr, singleQueryTimeout)
			}
			candCancel()
			if candOK {
				if candIP == ip1 {
					return candIP, candPort, true, "", 0, false
				}
				if !hasMismatch {
					mismatchIP, mismatchPort, hasMismatch = candIP, candPort, true
				}
			}
		}
		return "", 0, false, mismatchIP, mismatchPort, hasMismatch
	}
	usedFallback := false
	if !ok2 {
		usedFallback = true
		if mIP, mPort, matched, misIP, misPort, hasMis := queryFallbackMatch(true); matched {
			ip2, port2, ok2 = mIP, mPort, true
		} else if hasMis {
			ip2, port2, ok2 = misIP, misPort, true
		}
	}
	if !ok2 && sameHostAlt != nil {
		// Even if all distinct secondary/fallback IPs are blocked, port+1 on the primary
		// host still exposes Port-Dependent Symmetric NAT when mapped ports diverge.
		if ipAlt, portAlt, okAlt := querySTUNWithBudget(ctx, conn1, sameHostAlt, singleQueryTimeout); okAlt && ipAlt == ip1 && portAlt != port1 {
			ip2, port2, ok2 = ipAlt, portAlt, true
		}
	}
	if !ok2 {
		return Result{Type: TypeUnknown, PublicIP: ip1, PrimaryPort: port1, ProbedAt: time.Now()}
	}

	// If primary and secondary STUN live on different hosts (e.g. domestic vs overseas split-tunnel proxy),
	// consult a distinct domestic fallback IP first to separate split routing from Multi-IP CGNAT.
	// Only fall back to sameHostAlt if it actively proves port-dependent behavior (portAlt != port1);
	// never override a distinct-IP mismatch to Cone via sameHostAlt (which misclassifies ADM NAT).
	if ip1 != ip2 && sAddr != nil && !sAddr.IP.Equal(pAddr.IP) && !usedFallback {
		if mIP, mPort, matched, _, _, _ := queryFallbackMatch(true); matched {
			ip2, port2 = mIP, mPort
		}
	}
	if ip1 != ip2 && sameHostAlt != nil {
		if ipAlt, portAlt, okAlt := querySTUNWithBudget(ctx, conn1, sameHostAlt, singleQueryTimeout); okAlt && ipAlt == ip1 && portAlt != port1 {
			ip2 = ipAlt
			port2 = portAlt
		}
	}

	if ip1 == ip2 && port1 == port2 {
		return Result{
			Type:              TypeCone,
			PortStep:          0,
			PublicIP:          ip1,
			SecondaryPublicIP: ip2,
			PrimaryPort:       port1,
			SecondaryPort:     port2,
			ProbedAt:          time.Now(),
		}
	}
	if ip1 != ip2 {
		return Result{
			Type:              TypeSymmetricRandom,
			PortStep:          0,
			PublicIP:          ip1,
			SecondaryPublicIP: ip2,
			PrimaryPort:       port1,
			SecondaryPort:     port2,
			ProbedAt:          time.Now(),
		}
	}

	// Same public IP, different mapped ports across two destinations from the same local socket:
	// Symmetric NAT. Open a second local socket to measure consecutive allocation stride.
	var ip3 string
	var port3 int
	var ok3 bool
	if conn2, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0}); err == nil {
		ip3, port3, ok3 = querySTUN(ctx, conn2, pAddr)
		_ = conn2.Close()
	}

	typ, step := classifySymmetric(ip1, port1, port2, ip3, port3, ok3)
	return Result{
		Type:              typ,
		PortStep:          step,
		PublicIP:          ip1,
		SecondaryPublicIP: ip2,
		PrimaryPort:       port1,
		SecondaryPort:     port2,
		ProbedAt:          time.Now(),
	}
}

func isLoopbackTarget(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func classifySymmetric(ip1 string, port1, port2 int, ip3 string, port3 int, ok3 bool) (string, int) {
	d1 := port2 - port1
	if ok3 && ip3 == ip1 {
		d2 := port3 - port2
		if d1 != 0 && d2 != 0 && sameSign(d1, d2) && absInt(d1) <= 16 && absInt(d2) <= 16 {
			return TypeSymmetricSequential, minAbsPreservingSign(d1, d2)
		}
		if d1 != 0 && sameSign(d1, d2) && absInt(d1) <= 16 && absInt(d2) <= 32 {
			return TypeSymmetricSequential, d1
		}
		return TypeSymmetricRandom, 0
	}
	if d1 != 0 && absInt(d1) <= 16 {
		return TypeSymmetricSequential, d1
	}
	return TypeSymmetricRandom, 0
}

func resolveUDP4(ctx context.Context, addr string) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return nil, &net.AddrError{Err: "invalid port", Addr: addr}
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		ip4 := ip.To4()
		if ip4 == nil {
			return nil, &net.AddrError{Err: "non-ipv4 address", Addr: addr}
		}
		return &net.UDPAddr{IP: ip4, Port: port}, nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			return &net.UDPAddr{IP: ip4, Port: port}, nil
		}
	}
	return nil, &net.AddrError{Err: "no ipv4 address", Addr: addr}
}

func querySTUNWithBudget(ctx context.Context, conn *net.UDPConn, dst *net.UDPAddr, totalBudget time.Duration) (string, int, bool) {
	if totalBudget <= 0 {
		return querySTUN(ctx, conn, dst)
	}
	subCtx, cancel := context.WithTimeout(ctx, totalBudget)
	defer cancel()
	perAttempt := totalBudget / 2
	if perAttempt < 60*time.Millisecond {
		perAttempt = totalBudget
	}
	return querySTUNWithSlice(subCtx, conn, dst, perAttempt)
}

func querySTUN(ctx context.Context, conn *net.UDPConn, dst *net.UDPAddr) (string, int, bool) {
	return querySTUNWithSlice(ctx, conn, dst, singleQueryTimeout)
}

func querySTUNWithSlice(ctx context.Context, conn *net.UDPConn, dst *net.UDPAddr, slice time.Duration) (string, int, bool) {
	req, txID, err := buildBindingRequest()
	if err != nil {
		return "", 0, false
	}
	buf := make([]byte, 512)
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return "", 0, false
		}
		deadline := time.Now().Add(slice)
		if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
			deadline = ctxDeadline
		}
		if !deadline.After(time.Now()) {
			return "", 0, false
		}
		if _, err := conn.WriteToUDP(req, dst); err != nil {
			return "", 0, false
		}
		_ = conn.SetReadDeadline(deadline)
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				break
			}
			if ip, port, ok := parseBindingResponse(buf[:n], txID); ok {
				return ip.String(), port, true
			}
		}
	}
	return "", 0, false
}

func buildBindingRequest() ([]byte, [12]byte, error) {
	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return nil, txID, err
	}
	pkt := make([]byte, stunHeaderSize)
	binary.BigEndian.PutUint16(pkt[0:2], stunBindingRequest)
	binary.BigEndian.PutUint16(pkt[2:4], 0)
	binary.BigEndian.PutUint32(pkt[4:8], stunMagicCookie)
	copy(pkt[8:20], txID[:])
	return pkt, txID, nil
}

func parseBindingResponse(pkt []byte, txID [12]byte) (net.IP, int, bool) {
	if len(pkt) < stunHeaderSize {
		return nil, 0, false
	}
	if binary.BigEndian.Uint16(pkt[0:2]) != stunBindingSuccess {
		return nil, 0, false
	}
	msgLen := int(binary.BigEndian.Uint16(pkt[2:4]))
	if stunHeaderSize+msgLen > len(pkt) {
		return nil, 0, false
	}
	if binary.BigEndian.Uint32(pkt[4:8]) != stunMagicCookie {
		return nil, 0, false
	}
	if !bytes.Equal(pkt[8:20], txID[:]) {
		return nil, 0, false
	}

	var fallbackIP net.IP
	var fallbackPort int
	end := stunHeaderSize + msgLen
	for off := stunHeaderSize; off+4 <= end; {
		attrType := binary.BigEndian.Uint16(pkt[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(pkt[off+2 : off+4]))
		valStart := off + 4
		valEnd := valStart + attrLen
		if valEnd > end {
			break
		}
		switch attrType {
		case attrXORMappedAddress:
			if attrLen >= 8 && pkt[valStart+1] == 0x01 {
				port := int(binary.BigEndian.Uint16(pkt[valStart+2:valStart+4]) ^ uint16(stunMagicCookie>>16))
				ip := net.IPv4(
					pkt[valStart+4]^0x21,
					pkt[valStart+5]^0x12,
					pkt[valStart+6]^0xa4,
					pkt[valStart+7]^0x42,
				)
				if port > 0 && port <= 65535 {
					return ip, port, true
				}
			}
		case attrMappedAddress:
			if attrLen >= 8 && pkt[valStart+1] == 0x01 {
				port := int(binary.BigEndian.Uint16(pkt[valStart+2 : valStart+4]))
				ip := net.IPv4(pkt[valStart+4], pkt[valStart+5], pkt[valStart+6], pkt[valStart+7])
				if port > 0 && port <= 65535 {
					fallbackIP = ip
					fallbackPort = port
				}
			}
		}
		off = valStart + ((attrLen + 3) &^ 3)
	}
	if fallbackIP != nil {
		return fallbackIP, fallbackPort, true
	}
	return nil, 0, false
}

func sameSign(a, b int) bool {
	return (a > 0 && b > 0) || (a < 0 && b < 0)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func minAbsPreservingSign(a, b int) int {
	if absInt(a) <= absInt(b) {
		return a
	}
	return b
}
