package natmap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Method identifies the gateway port-mapping protocol used for a Mapping.
type Method string

const (
	MethodUPnP   Method = "upnp"
	MethodNATPMP Method = "nat-pmp"
	MethodPCP    Method = "pcp"

	cacheTTL             = 10 * time.Minute
	warmUpBudget         = 1500 * time.Millisecond
	quickMapBudget       = 250 * time.Millisecond
	maxUPnPResponseBytes = 64 << 10
	natPMPPort           = 5351
)

// ErrNoGateway reports that no usable UPnP/NAT-PMP/PCP gateway is currently cached.
var ErrNoGateway = errors.New("natmap: no port-mapping gateway available")

// Mapping represents an active temporary external UDP port mapping on the LAN gateway.
type Mapping struct {
	Method       Method
	ExternalIP   net.IP
	ExternalPort int
	InternalPort int
	Release      func(context.Context)
}

type gatewayBackend struct {
	method      Method
	gatewayAddr string // host:port for NAT-PMP / PCP
	localIP     net.IP
	controlURL  string // UPnP SOAP control URL
	serviceType string // UPnP service type URN
	externalIP  net.IP
}

// Mapper discovers and caches LAN router port-mapping capabilities and allocates temporary UDP mappings.
type Mapper struct {
	mu           sync.Mutex
	gen          uint64
	backend      *gatewayBackend
	fingerprint  string
	discoveredAt time.Time
	warming      bool
	warmDone     chan struct{}

	// Test hooks (nil in production).
	gatewayDetector   func(context.Context) (*net.UDPAddr, error)
	ssdpDiscover      func(context.Context) ([]string, error)
	httpClient        *http.Client
	allowTestLoopback bool
}

var (
	defaultOnce   sync.Once
	defaultMapper *Mapper
)

// Default returns the process-wide shared Mapper.
func Default() *Mapper {
	defaultOnce.Do(func() {
		defaultMapper = NewMapper()
	})
	return defaultMapper
}

// NewMapper creates an isolated Mapper with default settings.
func NewMapper() *Mapper {
	return &Mapper{}
}

// Invalidate clears the cached gateway discovery state so the next WarmUp re-discovers.
func (m *Mapper) Invalidate() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.gen++
	m.backend = nil
	m.fingerprint = ""
	m.discoveredAt = time.Time{}
	m.warming = false
	m.warmDone = nil
	m.mu.Unlock()
}

// WarmUp probes the local network gateway once (cached for 10 minutes) for NAT-PMP, PCP, and UPnP IGD.
func (m *Mapper) WarmUp(ctx context.Context) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	fp := localIPv4Fingerprint()
	m.mu.Lock()
	if !m.discoveredAt.IsZero() && m.fingerprint == fp && time.Since(m.discoveredAt) < cacheTTL {
		m.mu.Unlock()
		return
	}
	if m.warming {
		ch := m.warmDone
		m.mu.Unlock()
		if ch != nil {
			select {
			case <-ch:
			case <-ctx.Done():
			}
		}
		return
	}
	m.warming = true
	curGen := m.gen
	ch := make(chan struct{})
	m.warmDone = ch
	m.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, warmUpBudget)
	defer cancel()
	backend := m.discoverBackend(probeCtx)

	m.mu.Lock()
	if m.gen == curGen {
		m.backend = backend
		m.fingerprint = fp
		m.discoveredAt = time.Now()
	}
	if m.warmDone == ch {
		m.warming = false
		close(ch)
		m.warmDone = nil
	}
	m.mu.Unlock()
}

// GatewayMethod returns the cached gateway discovery method (e.g. upnp, nat-pmp, pcp) or "".
func (m *Mapper) GatewayMethod() string {
	if m == nil {
		return ""
	}
	fp := localIPv4Fingerprint()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.backend == nil || m.discoveredAt.IsZero() || m.fingerprint != fp || time.Since(m.discoveredAt) >= cacheTTL {
		return ""
	}
	return string(m.backend.method)
}

// MapUDPQuick allocates a temporary UDP mapping using a previously warmed gateway backend.
// If WarmUp has not found a working public gateway, it returns ErrNoGateway immediately.
func (m *Mapper) MapUDPQuick(ctx context.Context, internalIP net.IP, internalPort int, lease time.Duration) (*Mapping, error) {
	if m == nil || internalPort <= 0 || internalPort > 65535 {
		return nil, ErrNoGateway
	}
	fp := localIPv4Fingerprint()
	m.mu.Lock()
	fresh := !m.discoveredAt.IsZero() && m.fingerprint == fp && time.Since(m.discoveredAt) < cacheTTL
	backend := m.backend
	m.mu.Unlock()
	if !fresh || backend == nil {
		return nil, ErrNoGateway
	}
	if ctx == nil {
		ctx = context.Background()
	}
	mapCtx, cancel := context.WithTimeout(ctx, quickMapBudget)
	defer cancel()
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	if internalIP == nil || internalIP.To4() == nil || internalIP.IsUnspecified() {
		internalIP = backend.localIP
	}
	switch backend.method {
	case MethodNATPMP:
		return m.mapNATPMP(mapCtx, backend, internalPort, lease)
	case MethodPCP:
		return m.mapPCP(mapCtx, backend, internalIP, internalPort, lease)
	case MethodUPnP:
		return m.mapUPnP(mapCtx, backend, internalIP, internalPort, lease)
	default:
		return nil, ErrNoGateway
	}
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

func (m *Mapper) discoverBackend(ctx context.Context) *gatewayBackend {
	type result struct {
		backend *gatewayBackend
		prio    int
	}
	results := make(chan result, 3)
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		if b := m.probeNATPMP(ctx); b != nil {
			results <- result{backend: b, prio: 1}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if b := m.probePCP(ctx); b != nil {
			results <- result{backend: b, prio: 2}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if b := m.probeUPnP(ctx); b != nil {
			results <- result{backend: b, prio: 3}
		}
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	var best *result
	for res := range results {
		if res.backend == nil {
			continue
		}
		if best == nil || res.prio < best.prio {
			copyRes := res
			best = &copyRes
		}
	}
	if best == nil {
		return nil
	}
	return best.backend
}

func (m *Mapper) resolveGateway(ctx context.Context) (*net.UDPAddr, net.IP) {
	if m.gatewayDetector != nil {
		addr, err := m.gatewayDetector(ctx)
		if err != nil || addr == nil {
			return nil, nil
		}
		return addr, localIPForTarget(addr)
	}
	gw := detectDefaultGateway(ctx)
	if gw == nil || gw.To4() == nil {
		return nil, nil
	}
	addr := &net.UDPAddr{IP: gw.To4(), Port: natPMPPort}
	return addr, localIPForTarget(addr)
}

func (m *Mapper) probeNATPMP(ctx context.Context) *gatewayBackend {
	gwAddr, localIP := m.resolveGateway(ctx)
	if gwAddr == nil {
		return nil
	}
	req := []byte{0x00, 0x00}
	resp, err := exchangeUDP(ctx, gwAddr, req, 12)
	if err != nil || len(resp) < 12 {
		return nil
	}
	if resp[0] != 0 || resp[1] != 128 {
		return nil
	}
	if binary.BigEndian.Uint16(resp[2:4]) != 0 {
		return nil
	}
	extIP := net.IPv4(resp[8], resp[9], resp[10], resp[11])
	if !isPublicUnicastIPv4(extIP) {
		return nil
	}
	return &gatewayBackend{
		method:      MethodNATPMP,
		gatewayAddr: gwAddr.String(),
		localIP:     localIP,
		externalIP:  extIP,
	}
}

func (m *Mapper) mapNATPMP(ctx context.Context, b *gatewayBackend, internalPort int, lease time.Duration) (*Mapping, error) {
	gwAddr, err := net.ResolveUDPAddr("udp4", b.gatewayAddr)
	if err != nil {
		return nil, err
	}
	req := buildNATPMPMapPacket(internalPort, internalPort, uint32(lease.Seconds()))
	resp, err := exchangeUDP(ctx, gwAddr, req, 16)
	if err != nil {
		return nil, err
	}
	if len(resp) < 16 || resp[0] != 0 || resp[1] != 129 {
		return nil, errors.New("natmap: invalid NAT-PMP map response")
	}
	if code := binary.BigEndian.Uint16(resp[2:4]); code != 0 {
		return nil, fmt.Errorf("natmap: NAT-PMP error code %d", code)
	}
	mappedExtPort := int(binary.BigEndian.Uint16(resp[10:12]))
	if mappedExtPort <= 0 || mappedExtPort > 65535 || !isPublicUnicastIPv4(b.externalIP) {
		return nil, errors.New("natmap: invalid NAT-PMP mapped endpoint")
	}
	var once sync.Once
	release := func(relCtx context.Context) {
		once.Do(func() {
			if relCtx == nil {
				relCtx = context.Background()
			}
			c, cancel := context.WithTimeout(relCtx, 500*time.Millisecond)
			defer cancel()
			delPkt := buildNATPMPMapPacket(internalPort, 0, 0)
			_, _ = exchangeUDP(c, gwAddr, delPkt, 16)
		})
	}
	return &Mapping{
		Method:       MethodNATPMP,
		ExternalIP:   append(net.IP(nil), b.externalIP...),
		ExternalPort: mappedExtPort,
		InternalPort: internalPort,
		Release:      release,
	}, nil
}

func buildNATPMPMapPacket(internalPort, externalPort int, lifetimeSec uint32) []byte {
	pkt := make([]byte, 12)
	pkt[0] = 0
	pkt[1] = 1 // UDP mapping opcode
	binary.BigEndian.PutUint16(pkt[4:6], uint16(internalPort))
	binary.BigEndian.PutUint16(pkt[6:8], uint16(externalPort))
	binary.BigEndian.PutUint32(pkt[8:12], lifetimeSec)
	return pkt
}

func (m *Mapper) probePCP(ctx context.Context) *gatewayBackend {
	gwAddr, localIP := m.resolveGateway(ctx)
	if gwAddr == nil || localIP == nil {
		return nil
	}
	// Send a short 60-byte PCP MAP probe on an ephemeral high port and release immediately.
	probePort := 59001
	var nonce [12]byte
	_, _ = rand.Read(nonce[:])
	req := buildPCPMapPacket(localIP, probePort, probePort, 30, nonce)
	resp, err := exchangeUDP(ctx, gwAddr, req, 60)
	if err != nil || len(resp) < 60 {
		return nil
	}
	if resp[0] != 2 || resp[1] != 0x81 || resp[3] != 0 {
		return nil
	}
	extIP := net.IPv4(resp[56], resp[57], resp[58], resp[59])
	if !isPublicUnicastIPv4(extIP) {
		return nil
	}
	// Best-effort cleanup of probe mapping.
	delPkt := buildPCPMapPacket(localIP, probePort, 0, 0, nonce)
	_, _ = exchangeUDP(ctx, gwAddr, delPkt, 60)

	return &gatewayBackend{
		method:      MethodPCP,
		gatewayAddr: gwAddr.String(),
		localIP:     localIP,
		externalIP:  extIP,
	}
}

func (m *Mapper) mapPCP(ctx context.Context, b *gatewayBackend, internalIP net.IP, internalPort int, lease time.Duration) (*Mapping, error) {
	gwAddr, err := net.ResolveUDPAddr("udp4", b.gatewayAddr)
	if err != nil {
		return nil, err
	}
	if internalIP == nil || internalIP.To4() == nil {
		internalIP = localIPForTarget(gwAddr)
	}
	var nonce [12]byte
	_, _ = rand.Read(nonce[:])
	req := buildPCPMapPacket(internalIP, internalPort, internalPort, uint32(lease.Seconds()), nonce)
	resp, err := exchangeUDP(ctx, gwAddr, req, 60)
	if err != nil {
		return nil, err
	}
	if len(resp) < 60 || resp[0] != 2 || resp[1] != 0x81 {
		return nil, errors.New("natmap: invalid PCP map response")
	}
	if resp[3] != 0 {
		return nil, fmt.Errorf("natmap: PCP error code %d", resp[3])
	}
	extPort := int(binary.BigEndian.Uint16(resp[42:44]))
	extIP := net.IPv4(resp[56], resp[57], resp[58], resp[59])
	if extPort <= 0 || extPort > 65535 || !isPublicUnicastIPv4(extIP) {
		return nil, errors.New("natmap: invalid PCP mapped endpoint")
	}
	var once sync.Once
	release := func(relCtx context.Context) {
		once.Do(func() {
			if relCtx == nil {
				relCtx = context.Background()
			}
			c, cancel := context.WithTimeout(relCtx, 500*time.Millisecond)
			defer cancel()
			delPkt := buildPCPMapPacket(internalIP, internalPort, 0, 0, nonce)
			_, _ = exchangeUDP(c, gwAddr, delPkt, 60)
		})
	}
	return &Mapping{
		Method:       MethodPCP,
		ExternalIP:   extIP,
		ExternalPort: extPort,
		InternalPort: internalPort,
		Release:      release,
	}, nil
}

func buildPCPMapPacket(clientIP net.IP, internalPort, suggestedExtPort int, lifetimeSec uint32, nonce [12]byte) []byte {
	pkt := make([]byte, 60)
	pkt[0] = 2 // PCP version 2
	pkt[1] = 1 // MAP opcode
	binary.BigEndian.PutUint32(pkt[4:8], lifetimeSec)
	putIPv4MappedIPv6(pkt[8:24], clientIP)
	copy(pkt[24:36], nonce[:])
	pkt[36] = 17 // IPPROTO_UDP
	binary.BigEndian.PutUint16(pkt[40:42], uint16(internalPort))
	binary.BigEndian.PutUint16(pkt[42:44], uint16(suggestedExtPort))
	putIPv4MappedIPv6(pkt[44:60], net.IPv4zero)
	return pkt
}

func putIPv4MappedIPv6(dst []byte, ip net.IP) {
	clear(dst[:16])
	ip4 := ip.To4()
	if ip4 == nil {
		ip4 = net.IPv4zero
	}
	dst[10] = 0xff
	dst[11] = 0xff
	copy(dst[12:16], ip4)
}

func (m *Mapper) probeUPnP(ctx context.Context) *gatewayBackend {
	var locations []string
	var err error
	if m.ssdpDiscover != nil {
		locations, err = m.ssdpDiscover(ctx)
	} else {
		locations, err = discoverSSDP(ctx)
	}
	if err != nil || len(locations) == 0 {
		return nil
	}
	client := m.httpClient
	if client == nil {
		client = &http.Client{
			Timeout: warmUpBudget,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	seen := make(map[string]struct{}, len(locations))
	for _, rawLoc := range locations {
		if _, ok := seen[rawLoc]; ok {
			continue
		}
		seen[rawLoc] = struct{}{}
		locURL, parseErr := url.Parse(rawLoc)
		if parseErr != nil || !m.allowHTTPTarget(locURL) {
			continue
		}
		controlURL, serviceType, ok := m.fetchUPnPControlURL(ctx, client, locURL)
		if !ok {
			continue
		}
		extIP, ipErr := m.upnpGetExternalIP(ctx, client, controlURL, serviceType)
		if ipErr != nil || !isPublicUnicastIPv4(extIP) {
			continue
		}
		localIP := localIPForHost(locURL.Hostname())
		if localIP == nil {
			continue
		}
		return &gatewayBackend{
			method:      MethodUPnP,
			controlURL:  controlURL.String(),
			serviceType: serviceType,
			localIP:     localIP,
			externalIP:  extIP,
		}
	}
	return nil
}

func (m *Mapper) allowHTTPTarget(u *url.URL) bool {
	if u == nil || strings.ToLower(u.Scheme) != "http" {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 == nil {
		return false
	} else if m.allowTestLoopback && ip4.IsLoopback() {
		return true
	} else {
		return ip4.IsPrivate() && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast()
	}
}

func discoverSSDP(ctx context.Context) ([]string, error) {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	}
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	for _, st := range []string{
		"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
		"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
	} {
		msg := fmt.Sprintf("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: %s\r\n\r\n", st)
		_, _ = conn.WriteTo([]byte(msg), dst)
	}

	var locations []string
	buf := make([]byte, 2048)
	for {
		n, _, readErr := conn.ReadFrom(buf)
		if readErr != nil {
			break
		}
		for _, line := range strings.Split(string(buf[:n]), "\n") {
			trimmed := strings.TrimSpace(line)
			if len(trimmed) > len("location:") && strings.EqualFold(trimmed[:len("location:")], "location:") {
				loc := strings.TrimSpace(trimmed[len("location:"):])
				if loc != "" {
					locations = append(locations, loc)
				}
			}
		}
	}
	return locations, nil
}

type upnpRootDesc struct {
	Device upnpDevice `xml:"device"`
}

type upnpDevice struct {
	ServiceList []upnpService `xml:"serviceList>service"`
	DeviceList  []upnpDevice  `xml:"deviceList>device"`
}

type upnpService struct {
	ServiceType string `xml:"serviceType"`
	ControlURL  string `xml:"controlURL"`
}

func findWANService(dev upnpDevice) (serviceType, controlURL string, ok bool) {
	preferred := []string{
		"urn:schemas-upnp-org:service:WANIPConnection:1",
		"urn:schemas-upnp-org:service:WANIPConnection:2",
		"urn:schemas-upnp-org:service:WANPPPConnection:1",
	}
	for _, target := range preferred {
		for _, svc := range dev.ServiceList {
			if strings.EqualFold(strings.TrimSpace(svc.ServiceType), target) && strings.TrimSpace(svc.ControlURL) != "" {
				return strings.TrimSpace(svc.ServiceType), strings.TrimSpace(svc.ControlURL), true
			}
		}
	}
	for _, sub := range dev.DeviceList {
		if st, cu, found := findWANService(sub); found {
			return st, cu, true
		}
	}
	return "", "", false
}

func (m *Mapper) fetchUPnPControlURL(ctx context.Context, client *http.Client, base *url.URL) (*url.URL, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUPnPResponseBytes))
	if err != nil {
		return nil, "", false
	}
	var root upnpRootDesc
	if err := xml.Unmarshal(body, &root); err != nil {
		return nil, "", false
	}
	st, rawControl, ok := findWANService(root.Device)
	if !ok {
		return nil, "", false
	}
	ref, err := url.Parse(rawControl)
	if err != nil {
		return nil, "", false
	}
	resolved := base.ResolveReference(ref)
	if !m.allowHTTPTarget(resolved) || resolved.Hostname() != base.Hostname() {
		return nil, "", false
	}
	return resolved, st, true
}

func (m *Mapper) upnpGetExternalIP(ctx context.Context, client *http.Client, controlURL *url.URL, serviceType string) (net.IP, error) {
	body := fmt.Sprintf(`<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
  <s:Body>
    <u:GetExternalIPAddress xmlns:u="%s"></u:GetExternalIPAddress>
  </s:Body>
</s:Envelope>`, html.EscapeString(serviceType))
	respBody, err := callSOAP(ctx, client, controlURL.String(), serviceType+"#GetExternalIPAddress", body)
	if err != nil {
		return nil, err
	}
	ipText := extractXMLTag(respBody, "NewExternalIPAddress")
	ip := net.ParseIP(strings.TrimSpace(ipText)).To4()
	if ip == nil {
		return nil, errors.New("natmap: missing NewExternalIPAddress")
	}
	return ip, nil
}

func (m *Mapper) mapUPnP(ctx context.Context, b *gatewayBackend, internalIP net.IP, internalPort int, lease time.Duration) (*Mapping, error) {
	client := m.httpClient
	if client == nil {
		client = &http.Client{
			Timeout: quickMapBudget,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	extPort := internalPort
	err := m.upnpAddPortMapping(ctx, client, b, internalIP, internalPort, extPort, int(lease.Seconds()))
	if err != nil {
		// Retry once on an alternate external port if the primary port conflicted.
		altPort := ((internalPort + 1000) % 50000) + 10000
		if altErr := m.upnpAddPortMapping(ctx, client, b, internalIP, internalPort, altPort, int(lease.Seconds())); altErr != nil {
			return nil, err
		}
		extPort = altPort
	}
	var once sync.Once
	release := func(relCtx context.Context) {
		once.Do(func() {
			if relCtx == nil {
				relCtx = context.Background()
			}
			c, cancel := context.WithTimeout(relCtx, 500*time.Millisecond)
			defer cancel()
			_ = m.upnpDeletePortMapping(c, client, b, extPort)
		})
	}
	return &Mapping{
		Method:       MethodUPnP,
		ExternalIP:   append(net.IP(nil), b.externalIP...),
		ExternalPort: extPort,
		InternalPort: internalPort,
		Release:      release,
	}, nil
}

func (m *Mapper) upnpAddPortMapping(ctx context.Context, client *http.Client, b *gatewayBackend, internalIP net.IP, internalPort, externalPort, leaseSec int) error {
	body := fmt.Sprintf(`<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
  <s:Body>
    <u:AddPortMapping xmlns:u="%s">
      <NewRemoteHost></NewRemoteHost>
      <NewExternalPort>%d</NewExternalPort>
      <NewProtocol>UDP</NewProtocol>
      <NewInternalPort>%d</NewInternalPort>
      <NewInternalClient>%s</NewInternalClient>
      <NewEnabled>1</NewEnabled>
      <NewPortMappingDescription>DeskPeer</NewPortMappingDescription>
      <NewLeaseDuration>%d</NewLeaseDuration>
    </u:AddPortMapping>
  </s:Body>
</s:Envelope>`, html.EscapeString(b.serviceType), externalPort, internalPort, html.EscapeString(internalIP.String()), leaseSec)
	_, err := callSOAP(ctx, client, b.controlURL, b.serviceType+"#AddPortMapping", body)
	return err
}

func (m *Mapper) upnpDeletePortMapping(ctx context.Context, client *http.Client, b *gatewayBackend, externalPort int) error {
	body := fmt.Sprintf(`<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
  <s:Body>
    <u:DeletePortMapping xmlns:u="%s">
      <NewRemoteHost></NewRemoteHost>
      <NewExternalPort>%d</NewExternalPort>
      <NewProtocol>UDP</NewProtocol>
    </u:DeletePortMapping>
  </s:Body>
</s:Envelope>`, html.EscapeString(b.serviceType), externalPort)
	_, err := callSOAP(ctx, client, b.controlURL, b.serviceType+"#DeletePortMapping", body)
	return err
}

func callSOAP(ctx context.Context, client *http.Client, endpoint, soapAction, body string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"`+soapAction+`"`)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxUPnPResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("natmap: SOAP HTTP %d", resp.StatusCode)
	}
	return data, nil
}

func extractXMLTag(raw []byte, tagName string) string {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		if start, ok := tok.(xml.StartElement); ok && strings.EqualFold(start.Name.Local, tagName) {
			var val string
			if err := dec.DecodeElement(&val, &start); err == nil {
				return val
			}
			return ""
		}
	}
}

func exchangeUDP(ctx context.Context, dst *net.UDPAddr, req []byte, minResp int) ([]byte, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(time.Second))
	}
	if _, err := conn.WriteToUDP(req, dst); err != nil {
		return nil, err
	}
	buf := make([]byte, max(1500, minResp))
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, err
		}
		if from != nil && dst != nil && from.IP.Equal(dst.IP) && from.Port == dst.Port && n >= minResp {
			return append([]byte(nil), buf[:n]...), nil
		}
	}
}

func localIPForTarget(dst *net.UDPAddr) net.IP {
	c, err := net.DialUDP("udp4", nil, dst)
	if err != nil {
		return nil
	}
	defer c.Close()
	if la, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return la.IP.To4()
	}
	return nil
}

func localIPForHost(host string) net.IP {
	ip := net.ParseIP(host).To4()
	if ip == nil {
		return nil
	}
	return localIPForTarget(&net.UDPAddr{IP: ip, Port: 80})
}

func guessGatewayFromLocalIP() net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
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
			if ip4 == nil || !ip4.IsPrivate() || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			// Ignore Fake-IP 198.18.0.0/15 TUN adapters.
			if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
				continue
			}
			ones, bits := ipNet.Mask.Size()
			if bits == 32 && ones >= 16 && ones <= 24 {
				gw := ip4.Mask(ipNet.Mask).To4()
				gw[3] = 1
				return gw
			}
		}
	}
	return nil
}

func isPublicUnicastIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if !ip4.IsGlobalUnicast() || ip4.IsPrivate() || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsMulticast() || ip4.IsUnspecified() {
		return false
	}
	// Reject CGNAT 100.64.0.0/10.
	if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return false
	}
	// Reject Fake-IP 198.18.0.0/15.
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return false
	}
	// Reject 0.0.0.0/8 and 240.0.0.0/4 (including broadcast 255.255.255.255).
	if ip4[0] == 0 || ip4[0] >= 240 {
		return false
	}
	return true
}

// ParsePort safely parses a decimal port string.
func ParsePort(raw string) (int, bool) {
	p, err := strconv.Atoi(strings.TrimSpace(raw))
	return p, err == nil && p > 0 && p <= 65535
}
