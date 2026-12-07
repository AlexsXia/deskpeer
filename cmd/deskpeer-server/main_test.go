package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/turn/v5"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/tcprelay"
)

func writeTestSelfSignedCert(t *testing.T) (certPath, keyPath string, rootPool *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	dir := t.TempDir()
	certPath = filepath.Join(dir, "server.crt")
	keyPath = filepath.Join(dir, "server.key")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	rootPool = x509.NewCertPool()
	if !rootPool.AppendCertsFromPEM(certPEM) {
		t.Fatal("failed to parse self-signed cert")
	}
	return certPath, keyPath, rootPool
}

func dialAndAllocateTURN(t *testing.T, addr, secret, realm, user string, tlsCfg *tls.Config) (*turn.Client, net.PacketConn) {
	t.Helper()
	var (
		conn net.Conn
		err  error
	)
	if tlsCfg != nil {
		conn, err = tls.Dial("tcp", addr, tlsCfg)
	} else {
		conn, err = net.Dial("tcp", addr)
	}
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	u, p := auth.TURNCredentials(secret, user, time.Hour, time.Now())
	tc, err := turn.NewClient(&turn.ClientConfig{
		STUNServerAddr: addr,
		TURNServerAddr: addr,
		Conn:           turn.NewSTUNConn(conn),
		Username:       u,
		Password:       p,
		Realm:          realm,
	})
	if err != nil {
		_ = conn.Close()
		t.Fatalf("turn.NewClient: %v", err)
	}
	if err := tc.Listen(); err != nil {
		tc.Close()
		_ = conn.Close()
		t.Fatalf("turn.Listen: %v", err)
	}
	relayConn, err := tc.Allocate()
	if err != nil {
		tc.Close()
		_ = conn.Close()
		t.Fatalf("turn.Allocate: %v", err)
	}
	t.Cleanup(func() {
		_ = relayConn.Close()
		tc.Close()
		_ = conn.Close()
	})
	return tc, relayConn
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServeWithSinglePortTLSMuxAndDedicatedRelay(t *testing.T) {
	certPath, keyPath, rootPool := writeTestSelfSignedCert(t)
	var logBuf, bannerBuf lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	secret := "serve-mux-and-dedicated-secret"
	cfg := config.Config{
		Listen:         "127.0.0.1:0",
		DatabasePath:   filepath.Join(t.TempDir(), "deskpeer.db"),
		PublicURL:      "https://127.0.0.1",
		TLSCert:        certPath,
		TLSKey:         keyPath,
		TURNSecret:     secret,
		TURNURLs:       []string{"turns:127.0.0.1:443?transport=tcp"},
		TCPRelayMux:    true,
		TCPRelayListen: "127.0.0.1:0",
		TCPRelayRealm:  tcprelay.DefaultRealm,
		AccessTTL:      15 * time.Minute,
		RefreshTTL:     24 * time.Hour,
		EnrollmentTTL:  10 * time.Minute,
		TURNTTL:        time.Hour,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type readyInfo struct {
		httpAddr   string
		relayAddrs []string
	}
	readyCh := make(chan readyInfo, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveWithContext(ctx, cfg, logger, &bannerBuf, func(listenAddr string, relayAddrs []string) {
			readyCh <- readyInfo{httpAddr: listenAddr, relayAddrs: append([]string(nil), relayAddrs...)}
		})
	}()

	var ready readyInfo
	select {
	case ready = <-readyCh:
	case err := <-errCh:
		t.Fatalf("serveWithContext exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for serveWithContext")
	}
	if len(ready.relayAddrs) != 2 {
		t.Fatalf("expected 2 relay addrs (dedicated + mux), got %v", ready.relayAddrs)
	}
	dedicatedAddr := ready.relayAddrs[0]
	muxAddr := ready.httpAddr

	clientTLS := &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    rootPool,
		ServerName: "127.0.0.1",
	}

	// 1. HTTPS /healthz + HSTS on mux port.
	httpClient := &http.Client{
		Transport: &http.Transport{TLSClientConfig: clientTLS},
		Timeout:   5 * time.Second,
	}
	resp, err := httpClient.Get("https://" + muxAddr + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d", resp.StatusCode)
	}
	if hsts := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(hsts, "max-age=") {
		t.Fatalf("missing Strict-Transport-Security header: %q", hsts)
	}

	// 2. TURN-TLS allocation on the SAME mux port.
	_, muxRelay := dialAndAllocateTURN(t, muxAddr, secret, tcprelay.DefaultRealm, "mux-user", clientTLS)
	if muxRelay.LocalAddr().(*net.UDPAddr).IP.String() != "192.0.2.1" {
		t.Fatalf("unexpected mux virtual relay addr: %s", muxRelay.LocalAddr())
	}

	// 3. Plain TURN-TCP allocation on dedicated TCPRelayListen port.
	_, dedRelay := dialAndAllocateTURN(t, dedicatedAddr, secret, tcprelay.DefaultRealm, "ded-user", nil)
	if dedRelay.LocalAddr().(*net.UDPAddr).IP.String() != "192.0.2.1" {
		t.Fatalf("unexpected dedicated virtual relay addr: %s", dedRelay.LocalAddr())
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serveWithContext shutdown err: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveWithContext did not shut down cleanly")
	}

	logs := logBuf.String()
	for _, want := range []string{"READY:", "udp_ports_required=0", "tls=true", "virtual_relay_ip=192.0.2.1", "client_url="} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected startup log to contain %q, got:\n%s", want, logs)
		}
	}
	banner := bannerBuf.String()
	for _, want := range []string{
		"✅ DeskPeer 信令服务端启动成功！(READY) + 单端口零 UDP 中继已就绪",
		"接下来做什么 / Next Steps:",
		"/healthz",
		"信令服务器地址",
		"保存并测速",
	} {
		if !strings.Contains(banner, want) {
			t.Fatalf("expected serve startup banner to contain %q, got:\n%s", want, banner)
		}
	}
}

func TestServeStandardControlPlaneBanner(t *testing.T) {
	var logBuf, bannerBuf lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	cfg := config.Config{
		Listen:        "127.0.0.1:0",
		DatabasePath:  filepath.Join(t.TempDir(), "deskpeer.db"),
		PublicURL:     "https://signal.example.com",
		TURNSecret:    "standard-serve-secret",
		TURNURLs:      []string{"turn:turn.example.com:3478?transport=udp"},
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		EnrollmentTTL: 10 * time.Minute,
		TURNTTL:       time.Hour,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	readyCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveWithContext(ctx, cfg, logger, &bannerBuf, func(listenAddr string, _ []string) {
			readyCh <- listenAddr
		})
	}()

	select {
	case <-readyCh:
	case err := <-errCh:
		t.Fatalf("serveWithContext exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for standard serve")
	}
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("shutdown err: %v", err)
	}

	banner := bannerBuf.String()
	for _, want := range []string{
		"✅ DeskPeer 信令服务端启动成功！(READY)",
		"https://signal.example.com",
		"接下来做什么 / Next Steps:",
		"/healthz",
		"HTTPS 反向代理",
		"信令服务器地址",
	} {
		if !strings.Contains(banner, want) {
			t.Fatalf("expected standard serve banner to contain %q, got:\n%s", want, banner)
		}
	}
}

func TestServeRelayStandaloneNoDatabase(t *testing.T) {
	var logBuf, bannerBuf lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	secret := "standalone-relay-secret"
	cfg := config.RelayConfig{
		Listen:     "127.0.0.1:0",
		TURNSecret: secret,
		Realm:      tcprelay.DefaultRealm,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveRelayWithContext(ctx, cfg, logger, &bannerBuf, func(addr string, relayIP net.IP) {
			if relayIP.String() != "192.0.2.1" {
				t.Errorf("unexpected standalone relayIP: %s", relayIP)
			}
			readyCh <- addr
		})
	}()

	var addr string
	select {
	case addr = <-readyCh:
	case err := <-errCh:
		t.Fatalf("serveRelayWithContext exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for standalone relay")
	}

	// Two TURN-TCP clients allocate and exchange datagrams over the standalone Zero-UDP relay.
	_, relayA := dialAndAllocateTURN(t, addr, secret, tcprelay.DefaultRealm, "peer-a", nil)
	clientB, relayB := dialAndAllocateTURN(t, addr, secret, tcprelay.DefaultRealm, "peer-b", nil)

	if err := clientB.CreatePermission(relayA.LocalAddr()); err != nil {
		t.Fatalf("CreatePermission: %v", err)
	}
	if _, err := relayA.WriteTo([]byte("standalone-hello"), relayB.LocalAddr()); err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	buf := make([]byte, 64)
	_ = relayB.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, from, err := relayB.ReadFrom(buf)
	if err != nil {
		t.Fatalf("ReadFrom: %v", err)
	}
	if string(buf[:n]) != "standalone-hello" || from.String() != relayA.LocalAddr().String() {
		t.Fatalf("got (%q, %s), want (standalone-hello, %s)", string(buf[:n]), from, relayA.LocalAddr())
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serveRelayWithContext shutdown err: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveRelayWithContext did not shut down cleanly")
	}

	logs := logBuf.String()
	for _, want := range []string{"READY:", "udp_ports_required=0", "tls=false", "virtual_relay_ip=192.0.2.1", "client_url=", "turn:<YOUR_PUBLIC_IP>:"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected standalone relay startup log to contain %q, got:\n%s", want, logs)
		}
	}
	banner := bannerBuf.String()
	for _, want := range []string{
		"✅ DeskPeer 单端口零 UDP 中继启动成功！(READY)",
		"仅需 1 个 TCP 端口，无需任何 UDP 端口",
		"192.0.2.1",
		"接下来做什么 / Next Steps:",
		"自定义 STUN / TURN 中继",
		"DESKPEER_TURN_SECRET",
		"保存并测速",
	} {
		if !strings.Contains(banner, want) {
			t.Fatalf("expected standalone relay banner to contain %q, got:\n%s", want, banner)
		}
	}
}
