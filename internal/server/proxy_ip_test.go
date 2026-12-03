package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/store"
)

func newProxyTestServer(t *testing.T, trustCF bool, extraProxies []string) *Server {
	t.Helper()
	dbPath := t.TempDir() + "/deskpeer.db"
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Dev:                  true,
		Listen:               "127.0.0.1:0",
		DatabasePath:         dbPath,
		PublicURL:            "http://127.0.0.1",
		TURNSecret:           "test-turn-secret",
		TURNURLs:             []string{"turn:turn.syngnat.top:3478?transport=udp"},
		AccessTTL:            time.Minute,
		RefreshTTL:           time.Hour,
		EnrollmentTTL:        10 * time.Minute,
		TURNTTL:              12 * time.Hour,
		RegistrationOpen:     true,
		TrustCloudflareProxy: trustCF,
		TrustedProxies:       extraProxies,
	}
	srv := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv
}

func TestServerClientIPIgnoresCFHeadersWhenDisabled(t *testing.T) {
	srv := newProxyTestServer(t, false, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "104.21.12.34:44321"
	req.Header.Set("CF-Connecting-IP", "198.51.100.77")
	req.Header.Set("X-Forwarded-For", "198.51.100.77")

	if got := srv.clientIP(req); got != "104.21.12.34" {
		t.Fatalf("clientIP = %q, want 104.21.12.34", got)
	}
}

func TestServerClientIPIgnoresSpoofedCFHeadersFromUntrustedPeer(t *testing.T) {
	srv := newProxyTestServer(t, true, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.99:51234"
	req.Header.Set("CF-Connecting-IP", "198.51.100.10")
	req.Header.Set("X-Forwarded-For", "198.51.100.10")

	if got := srv.clientIP(req); got != "203.0.113.99" {
		t.Fatalf("clientIP = %q, want 203.0.113.99", got)
	}
}

func TestServerClientIPHonorsCloudflareConnectingIPAndIPv6Slash64(t *testing.T) {
	srv := newProxyTestServer(t, true, nil)

	reqV4 := httptest.NewRequest(http.MethodGet, "/", nil)
	reqV4.RemoteAddr = "172.64.10.5:41000"
	reqV4.Header.Set("CF-Connecting-IP", "198.51.100.42")
	if got := srv.clientIP(reqV4); got != "198.51.100.42" {
		t.Fatalf("IPv4 behind CF clientIP = %q, want 198.51.100.42", got)
	}

	reqV6 := httptest.NewRequest(http.MethodGet, "/", nil)
	reqV6.RemoteAddr = "[2606:4700:4700::1111]:41000"
	reqV6.Header.Set("CF-Connecting-IP", "2001:db8:abcd:0001::99")
	if got := srv.clientIP(reqV6); got != "2001:db8:abcd:1::99" {
		t.Fatalf("IPv6 behind CF clientIP = %q, want 2001:db8:abcd:1::99", got)
	}
	if got := srv.rateLimitIP(reqV6); got != "2001:db8:abcd:1::/64" {
		t.Fatalf("IPv6 behind CF rateLimitIP = %q, want 2001:db8:abcd:1::/64", got)
	}
}

func TestServerClientIPCustomTrustedProxyXForwardedForRightToLeft(t *testing.T) {
	srv := newProxyTestServer(t, false, []string{"127.0.0.1", "10.0.0.0/8"})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	// Left-most value is client-spoofed; right-most untrusted hop is 198.51.100.25.
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.25, 10.1.2.3")
	if got := srv.clientIP(req); got != "198.51.100.25" {
		t.Fatalf("XFF clientIP = %q, want 198.51.100.25", got)
	}
}

func TestServerRateLimitSeparatesUsersBehindSameCloudflareProxyIP(t *testing.T) {
	srv := newProxyTestServer(t, true, nil)
	handler := srv.Handler()

	// Exhaust loginLimiter for user A behind CF edge 104.16.1.10.
	for i := 0; i < loginAttemptLimit; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"a@example.com","password":"wrong-password"}`))
		req.RemoteAddr = "104.16.1.10:40000"
		req.Header.Set("CF-Connecting-IP", "198.51.100.11")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}

	// Next request from user A is rate-limited.
	reqLimited := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"a@example.com","password":"wrong-password"}`))
	reqLimited.RemoteAddr = "104.16.1.10:40001"
	reqLimited.Header.Set("CF-Connecting-IP", "198.51.100.11")
	reqLimited.Header.Set("Content-Type", "application/json")
	recLimited := httptest.NewRecorder()
	handler.ServeHTTP(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("user A extra attempt status = %d, want 429", recLimited.Code)
	}

	// User B arriving via the exact same CF edge IP still has its own bucket.
	reqUserB := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"b@example.com","password":"wrong-password"}`))
	reqUserB.RemoteAddr = "104.16.1.10:40002"
	reqUserB.Header.Set("CF-Connecting-IP", "198.51.100.22")
	reqUserB.Header.Set("Content-Type", "application/json")
	recUserB := httptest.NewRecorder()
	handler.ServeHTTP(recUserB, reqUserB)
	if recUserB.Code != http.StatusUnauthorized {
		t.Fatalf("user B status = %d, want 401 (separate bucket)", recUserB.Code)
	}
}

func TestServerClientIPIgnoresCFConnectingIPBehindNonCFProxyWhenTrustCFFalse(t *testing.T) {
	srv := newProxyTestServer(t, false, []string{"127.0.0.1"})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("CF-Connecting-IP", "1.1.1.1")
	req.Header.Set("X-Forwarded-For", "198.51.100.44")

	if got := srv.clientIP(req); got != "198.51.100.44" {
		t.Fatalf("clientIP = %q, want 198.51.100.44 (must ignore CF-Connecting-IP when TrustCF is false)", got)
	}
}

func TestServerClientIPHonorsCFConnectingIPThroughLocalTrustedProxyWhenTrustCFTrue(t *testing.T) {
	srv := newProxyTestServer(t, true, []string{"127.0.0.1"})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("CF-Connecting-IP", "198.51.100.77")
	// Peer is local proxy; rightmost XFF hop before local proxy is Cloudflare edge.
	req.Header.Set("X-Forwarded-For", "198.51.100.77, 172.64.10.5")

	if got := srv.clientIP(req); got != "198.51.100.77" {
		t.Fatalf("clientIP = %q, want 198.51.100.77", got)
	}

	// Non-CF spoofed peer behind local proxy must NOT have CF-Connecting-IP honored.
	reqSpoof := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSpoof.RemoteAddr = "127.0.0.1:50001"
	reqSpoof.Header.Set("CF-Connecting-IP", "1.1.1.1")
	reqSpoof.Header.Set("X-Forwarded-For", "203.0.113.88")
	if got := srv.clientIP(reqSpoof); got != "203.0.113.88" {
		t.Fatalf("non-CF peer behind local proxy clientIP = %q, want 203.0.113.88", got)
	}
}

func TestServerClientIPMultipleXFFHeaderLinesAndFailClosed(t *testing.T) {
	srv := newProxyTestServer(t, false, []string{"127.0.0.1", "::ffff:10.0.0.0/104"})

	// Multiple X-Forwarded-For header lines: proxy appended second line must win.
	reqMulti := httptest.NewRequest(http.MethodGet, "/", nil)
	reqMulti.RemoteAddr = "127.0.0.1:50002"
	reqMulti.Header.Add("X-Forwarded-For", "198.51.100.1")
	reqMulti.Header.Add("X-Forwarded-For", "203.0.113.55, 10.2.3.4")
	if got := srv.clientIP(reqMulti); got != "203.0.113.55" {
		t.Fatalf("multi-header XFF clientIP = %q, want 203.0.113.55", got)
	}

	// Malformed rightmost XFF hop must fail closed to peer IP.
	reqMalformed := httptest.NewRequest(http.MethodGet, "/", nil)
	reqMalformed.RemoteAddr = "127.0.0.1:50003"
	reqMalformed.Header.Set("X-Forwarded-For", "203.0.113.55, not-an-ip")
	if got := srv.clientIP(reqMalformed); got != "127.0.0.1" {
		t.Fatalf("malformed XFF clientIP = %q, want 127.0.0.1", got)
	}
}

func TestServerLoginRateLimitsPerAccountAcrossDistributedIPs(t *testing.T) {
	srv := newProxyTestServer(t, false, []string{"127.0.0.1"})
	handler := srv.Handler()

	for i := 0; i < loginAccountAttemptLimit; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"target@example.com","password":"wrong-password"}`))
		// Distinct client IPs via trusted proxy.
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(10+i))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}

	reqLimited := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"TARGET@example.com","password":"wrong-password"}`))
	reqLimited.RemoteAddr = "127.0.0.1:40001"
	reqLimited.Header.Set("X-Forwarded-For", "203.0.113.200")
	reqLimited.Header.Set("Content-Type", "application/json")
	recLimited := httptest.NewRecorder()
	handler.ServeHTTP(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("distributed account spray status = %d, want 429", recLimited.Code)
	}
}
