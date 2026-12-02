package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/auth"
	dpclient "syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

type testEnv struct {
	t       *testing.T
	store   *store.Store
	server  *Server
	http    *httptest.Server
	user    store.User
	access  string
	refresh string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbPath := t.TempDir() + "/deskpeer.db"
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.CreateUser(context.Background(), "test@example.com", hash, "user")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Dev:              true,
		Listen:           "127.0.0.1:0",
		DatabasePath:     dbPath,
		PublicURL:        "http://127.0.0.1",
		TURNSecret:       "test-turn-secret",
		TURNURLs:         []string{"turn:turn.syngnat.top:3478?transport=udp"},
		AccessTTL:        time.Minute,
		RefreshTTL:       time.Hour,
		EnrollmentTTL:    10 * time.Minute,
		TURNTTL:          12 * time.Hour,
		RegistrationOpen: true,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(cfg, st, logger)
	ts := httptest.NewServer(srv.Handler())
	env := &testEnv{t: t, store: st, server: srv, http: ts, user: user}
	t.Cleanup(func() {
		srv.Close()
		ts.Close()
		_ = st.Close()
	})
	return env
}

func (e *testEnv) request(method, path, token string, body any) (int, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, e.http.URL+path, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.http.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp.StatusCode, data
}

func TestHTTPAuthDevicesICE(t *testing.T) {
	env := newTestEnv(t)

	if status, _ := env.request(http.MethodGet, "/healthz", "", nil); status != http.StatusOK {
		t.Fatalf("health status = %d", status)
	}
	if status, _ := env.request(http.MethodGet, "/api/v1/me", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "wrong password",
	}); status != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", status)
	}

	status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "TEST@example.com", Password: "correct horse battery staple",
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d body=%s", status, body)
	}
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil {
		t.Fatal(err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("missing tokens")
	}
	env.access, env.refresh = tokens.AccessToken, tokens.RefreshToken

	if status, body := env.request(http.MethodGet, "/api/v1/me", env.access, nil); status != http.StatusOK {
		t.Fatalf("me status = %d body=%s", status, body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/devices", env.access, createDeviceRequest{
		Name: "Office PC", Platform: "windows", PublicKey: "pub",
	})
	if status != http.StatusCreated {
		t.Fatalf("create device status = %d body=%s", status, body)
	}
	var device deviceJSON
	if err := json.Unmarshal(body, &device); err != nil {
		t.Fatal(err)
	}
	if device.ID == "" {
		t.Fatal("missing device id")
	}
	if device.Role != store.DeviceRoleTarget {
		t.Fatalf("device role = %q", device.Role)
	}

	status, body = env.request(http.MethodGet, "/api/v1/devices", env.access, nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte(device.ID)) {
		t.Fatalf("list devices status=%d body=%s", status, body)
	}

	status, body = env.request(http.MethodGet, "/api/v1/ice", env.access, nil)
	if status != http.StatusOK {
		t.Fatalf("ice status = %d body=%s", status, body)
	}
	var ice iceResponse
	if err := json.Unmarshal(body, &ice); err != nil {
		t.Fatal(err)
	}
	if len(ice.URLs) == 0 || strings.Count(ice.Username, ":") < 2 || ice.Credential == "" {
		t.Fatalf("bad ice response: %#v", ice)
	}
	iceTTL := time.Until(time.Unix(ice.ExpiresAt, 0))
	if iceTTL < 11*time.Hour || iceTTL > 12*time.Hour+time.Minute {
		t.Fatalf("TURN credential TTL is too short for long sessions: %s", iceTTL)
	}
	status, body = env.request(http.MethodGet, "/api/v1/ice", env.access, nil)
	if status != http.StatusOK {
		t.Fatalf("second ice status = %d body=%s", status, body)
	}
	var second iceResponse
	if err := json.Unmarshal(body, &second); err != nil {
		t.Fatal(err)
	}
	if second.Username == ice.Username {
		t.Fatal("TURN usernames must be unique per ICE request")
	}

	status, body = env.request(http.MethodPost, "/api/v1/auth/refresh", "", refreshRequest{RefreshToken: env.refresh})
	if status != http.StatusOK {
		t.Fatalf("refresh status = %d body=%s", status, body)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/refresh", "", refreshRequest{RefreshToken: env.refresh}); status != http.StatusUnauthorized {
		t.Fatalf("old refresh reuse status = %d", status)
	}
}

func TestHTTPRegister(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "New.User@Example.com", Password: "a-strong-password",
	})
	if status != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", status, body)
	}
	var auth struct {
		AccessToken string `json:"access_token"`
		User        struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &auth); err != nil {
		t.Fatal(err)
	}
	if auth.AccessToken == "" || auth.User.Email != "new.user@example.com" || auth.User.Role != "user" {
		t.Fatalf("unexpected registration response: %#v", auth)
	}
	if status, body := env.request(http.MethodGet, "/api/v1/me", auth.AccessToken, nil); status != http.StatusOK {
		t.Fatalf("registered user me status = %d body=%s", status, body)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "new.user@example.com", Password: "a-strong-password",
	}); status != http.StatusConflict {
		t.Fatalf("duplicate registration status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "short@example.com", Password: "short",
	}); status != http.StatusBadRequest {
		t.Fatalf("weak password status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "not-an-email", Password: "a-strong-password",
	}); status != http.StatusBadRequest {
		t.Fatalf("invalid email status = %d", status)
	}
}

func TestHTTPRegisterRejectsDisposableEmail(t *testing.T) {
	env := newTestEnv(t)
	for _, email := range []string{"user@mailinator.com", "user@deep.sub.mailinator.com"} {
		status, body := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
			Email: email, Password: "a-strong-password",
		})
		if status != http.StatusBadRequest {
			t.Fatalf("register %q status = %d body=%s", email, status, body)
		}
		var payload struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Error.Code != "disposable_email" {
			t.Fatalf("register %q code = %q body=%s", email, payload.Error.Code, body)
		}
	}
}

func TestHTTPAuthRejectsSQLInjectionPayloads(t *testing.T) {
	env := newTestEnv(t)
	payloads := []string{
		`' OR 1=1 --`,
		`test@example.com' OR '1'='1`,
		`test@example.com'); DROP TABLE users; --`,
	}
	for _, email := range payloads {
		status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
			Email: email, Password: "correct horse battery staple",
		})
		if status != http.StatusBadRequest {
			t.Fatalf("login payload %q status = %d body=%s", email, status, body)
		}

		status, body = env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
			Email: email, Password: "a-strong-password",
		})
		if status != http.StatusBadRequest {
			t.Fatalf("register payload %q status = %d body=%s", email, status, body)
		}
	}

	status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "correct horse battery staple",
	})
	if status != http.StatusOK {
		t.Fatalf("valid account was affected: status = %d body=%s", status, body)
	}
}

func TestHTTPAuthRejectsOversizedCredentials(t *testing.T) {
	env := newTestEnv(t)
	password := strings.Repeat("a", maxAuthPasswordLength+1)

	if status, _ := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: password,
	}); status != http.StatusBadRequest {
		t.Fatalf("oversized login password status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "new@example.com", Password: password,
	}); status != http.StatusBadRequest {
		t.Fatalf("oversized register password status = %d", status)
	}

	email := strings.Repeat("a", maxAuthEmailLength) + "@example.com"
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: email, Password: "a-strong-password",
	}); status != http.StatusBadRequest {
		t.Fatalf("oversized email status = %d", status)
	}
}

func TestSecurityHeadersForTLS(t *testing.T) {
	handler := withSecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "https://example.test/healthz", nil)
	req.TLS = &tls.ConnectionState{}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("missing HSTS header")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
}

func TestHTTPAuthRateLimits(t *testing.T) {
	env := newTestEnv(t)
	env.server.loginLimiter = newAttemptLimiter(1, time.Minute)
	env.server.registerLimiter = newAttemptLimiter(1, time.Minute)

	if status, _ := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "missing@example.com", Password: "wrong password",
	}); status != http.StatusUnauthorized {
		t.Fatalf("first login status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "correct horse battery staple",
	}); status != http.StatusTooManyRequests {
		t.Fatalf("rate-limited login status = %d", status)
	}

	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "not-an-email", Password: "a-strong-password",
	}); status != http.StatusBadRequest {
		t.Fatalf("first register status = %d", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/register", "", registerRequest{
		Email: "limited@example.com", Password: "a-strong-password",
	}); status != http.StatusTooManyRequests {
		t.Fatalf("rate-limited register status = %d", status)
	}
}

func TestGuestCodePairingAndSessionRouting(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	target, err := env.store.CreateDevice(ctx, env.user.ID, "Guest Target", "windows", "", store.DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	controller, err := env.store.CreateDevice(ctx, env.user.ID, "Guest Controller", "windows", "", store.DeviceRoleController)
	if err != nil {
		t.Fatal(err)
	}
	access, _, err := env.store.CreateAuthToken(ctx, env.user.ID, store.TokenAccess, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	status, body := env.request(http.MethodPost, "/api/v1/guest/codes", access, map[string]string{"device_id": controller.ID})
	if status != http.StatusForbidden {
		t.Fatalf("non-target guest code status = %d body=%s", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/guest/codes", access, map[string]string{"device_id": target.ID})
	if status != http.StatusOK {
		t.Fatalf("guest code status = %d body=%s", status, body)
	}
	var issued struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Code == "" {
		t.Fatal("missing guest code")
	}

	status, body = env.request(http.MethodPost, "/api/v1/guest/join", "", map[string]string{"code": issued.Code})
	if status != http.StatusOK {
		t.Fatalf("guest join status = %d body=%s", status, body)
	}
	var joined struct {
		DeviceID string `json:"device_id"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(body, &joined); err != nil {
		t.Fatal(err)
	}
	if joined.DeviceID == "" || joined.Token == "" {
		t.Fatalf("bad guest join response: %s", body)
	}
	if status, body := env.request(http.MethodGet, "/api/v1/guest/ice", joined.Token, nil); status != http.StatusOK {
		t.Fatalf("guest ice status = %d body=%s", status, body)
	}

	targetConn := dialWS(t, env.http.URL, access)
	defer targetConn.Close(websocket.StatusNormalClosure, "bye")
	guestConn := dialGuestWS(t, env.http.URL, joined.Token)
	defer guestConn.Close(websocket.StatusNormalClosure, "bye")

	writeEnvelope(t, targetConn, protocol.TypeClientHello, "", target.ID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Guest Target"})
	readUntilType(t, targetConn, protocol.TypePresenceUpdate, 5*time.Second)
	writeEnvelope(t, guestConn, protocol.TypeClientHello, "", joined.DeviceID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Guest Controller"})

	unattendedID := protocol.NewID()
	writeEnvelope(t, guestConn, protocol.TypeSessionRequest, unattendedID, joined.DeviceID, target.ID, protocol.SessionRequestPayload{Mode: protocol.SessionModeUnattended})
	rejected := readUntilType(t, guestConn, protocol.TypeError, 5*time.Second)
	if rejected.SessionID != unattendedID {
		t.Fatalf("unexpected guest error: %#v", rejected)
	}

	trustedID := protocol.NewID()
	writeEnvelope(t, guestConn, protocol.TypeSessionRequest, trustedID, joined.DeviceID, target.ID, protocol.SessionRequestPayload{Mode: protocol.SessionModeTrusted})
	rejected = readUntilType(t, guestConn, protocol.TypeError, 5*time.Second)
	if rejected.SessionID != trustedID {
		t.Fatalf("unexpected trusted guest error: %#v", rejected)
	}

	sessionID := protocol.NewID()
	writeEnvelope(t, guestConn, protocol.TypeSessionRequest, sessionID, joined.DeviceID, target.ID, protocol.SessionRequestPayload{Mode: "attended"})
	request := readUntilType(t, targetConn, protocol.TypeSessionRequest, 5*time.Second)
	if request.SessionID != sessionID || request.DeviceID != joined.DeviceID || request.TargetDeviceID != target.ID {
		t.Fatalf("bad guest request: %#v", request)
	}

	writeEnvelope(t, targetConn, protocol.TypeSessionAccept, sessionID, target.ID, joined.DeviceID, protocol.SessionAcceptPayload{Accepted: true})
	accepted := readUntilType(t, guestConn, protocol.TypeSessionAccept, 5*time.Second)
	if accepted.SessionID != sessionID || accepted.DeviceID != target.ID {
		t.Fatalf("bad guest accept: %#v", accepted)
	}
}

func TestWebSocketSessionRouting(t *testing.T) {
	env := newTestEnv(t)
	deviceA, err := env.store.CreateDevice(context.Background(), env.user.ID, "Controller", "windows", "", store.DeviceRoleController)
	if err != nil {
		t.Fatal(err)
	}
	deviceB, err := env.store.CreateDevice(context.Background(), env.user.ID, "Target", "windows", "", store.DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := env.store.CreateAuthToken(context.Background(), env.user.ID, store.TokenAccess, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	connA := dialWS(t, env.http.URL, token)
	defer connA.Close(websocket.StatusNormalClosure, "bye")
	connB := dialWS(t, env.http.URL, token)
	defer connB.Close(websocket.StatusNormalClosure, "bye")

	writeEnvelope(t, connA, protocol.TypeClientHello, "", deviceA.ID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Controller"})
	readUntilType(t, connA, protocol.TypePresenceUpdate, 5*time.Second)
	writeEnvelope(t, connB, protocol.TypeClientHello, "", deviceB.ID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Target"})
	readUntilType(t, connB, protocol.TypePresenceUpdate, 5*time.Second)

	status, body := env.request(http.MethodGet, "/api/v1/devices", token, nil)
	if status != http.StatusOK {
		t.Fatalf("list devices status = %d body=%s", status, body)
	}
	var listed struct {
		Devices []deviceJSON `json:"devices"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatal(err)
	}
	online := make(map[string]bool, len(listed.Devices))
	for _, item := range listed.Devices {
		online[item.ID] = item.Online
	}
	if !online[deviceA.ID] || !online[deviceB.ID] {
		t.Fatalf("online devices = %#v", online)
	}
	if st, singleBody := env.request(http.MethodGet, "/api/v1/devices/"+deviceB.ID, token, nil); st != http.StatusOK {
		t.Fatalf("get device status = %d body=%s", st, singleBody)
	} else {
		var single deviceJSON
		if err := json.Unmarshal(singleBody, &single); err != nil {
			t.Fatal(err)
		}
		if !single.Online {
			t.Fatalf("expected get device Online=true when connected, got %#v", single)
		}
	}

	sessionID := protocol.NewID()
	writeEnvelope(t, connA, protocol.TypeSessionRequest, sessionID, deviceA.ID, deviceB.ID, protocol.SessionRequestPayload{Mode: protocol.SessionModeTrusted})
	request := readUntilType(t, connB, protocol.TypeSessionRequest, 5*time.Second)
	if request.DeviceID != deviceA.ID || request.SessionID != sessionID {
		t.Fatalf("bad forwarded request: %#v", request)
	}
	var requestPayload protocol.SessionRequestPayload
	if err := request.DecodePayload(&requestPayload); err != nil {
		t.Fatal(err)
	}
	if requestPayload.Mode != protocol.SessionModeTrusted {
		t.Fatalf("forwarded mode = %q", requestPayload.Mode)
	}

	writeEnvelope(t, connB, protocol.TypeSessionAccept, sessionID, deviceB.ID, deviceA.ID, protocol.SessionAcceptPayload{Accepted: true})
	accepted := readUntilType(t, connA, protocol.TypeSessionAccept, 5*time.Second)
	if accepted.DeviceID != deviceB.ID {
		t.Fatalf("bad accepted sender: %#v", accepted)
	}
}

func dialGuestWS(t *testing.T, baseURL, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/ws/guest"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + token}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func dialWS(t *testing.T, baseURL, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + token}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func writeEnvelope(t *testing.T, conn *websocket.Conn, messageType protocol.Type, sessionID, deviceID, targetID string, payload any) {
	t.Helper()
	env, err := protocol.NewEnvelope(messageType, sessionID, deviceID, targetID, payload)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
}

func readUntilType(t *testing.T, conn *websocket.Conn, wanted protocol.Type, timeout time.Duration) protocol.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		messageType, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if messageType != websocket.MessageText {
			continue
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			t.Fatal(err)
		}
		if env.Type == wanted {
			return env
		}
	}
}

func TestConcurrentRefreshRotationOnlySucceedsOnce(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "correct horse battery staple",
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d body=%s", status, body)
	}
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil {
		t.Fatal(err)
	}

	const n = 8
	var wg sync.WaitGroup
	var okCount atomic.Int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, _ := env.request(http.MethodPost, "/api/v1/auth/refresh", "", refreshRequest{RefreshToken: tokens.RefreshToken})
			if st == http.StatusOK {
				okCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := okCount.Load(); got != 1 {
		t.Fatalf("concurrent refresh succeeded %d times, want 1", got)
	}
}

func TestLogoutRevokesAccessAndRefreshTokens(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "correct horse battery staple",
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d body=%s", status, body)
	}
	var tokens struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil {
		t.Fatal(err)
	}

	status, _ = env.request(http.MethodPost, "/api/v1/auth/logout", tokens.AccessToken, refreshRequest{
		RefreshToken: tokens.RefreshToken,
	})
	if status != http.StatusNoContent {
		t.Fatalf("logout status = %d", status)
	}
	if status, _ := env.request(http.MethodGet, "/api/v1/me", tokens.AccessToken, nil); status != http.StatusUnauthorized {
		t.Fatalf("revoked access token status = %d, want 401", status)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/auth/refresh", "", refreshRequest{RefreshToken: tokens.RefreshToken}); status != http.StatusUnauthorized {
		t.Fatalf("revoked refresh token status = %d, want 401", status)
	}
}

func TestRateLimitNormalizesIPv6Slash64(t *testing.T) {
	r1 := httptest.NewRequest(http.MethodGet, "/", nil)
	r1.RemoteAddr = "[2001:db8:abcd:0001::1]:1234"
	r2 := httptest.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = "[2001:db8:abcd:0001:ffff:ffff:ffff:ffff]:5678"
	if k1, k2 := rateLimitIP(r1), rateLimitIP(r2); k1 != k2 {
		t.Fatalf("expected same /64 rate limit key, got %q vs %q", k1, k2)
	}
}

func TestDeleteDeviceAndControllerEvictionAndHubSessionCleanup(t *testing.T) {
	env := newTestEnv(t)
	tok, _, err := env.store.CreateAuthToken(context.Background(), env.user.ID, store.TokenAccess, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxDevicesPerUser; i++ {
		role := store.DeviceRoleTarget
		if i < 2 {
			role = store.DeviceRoleController
		}
		if _, err := env.store.CreateDevice(context.Background(), env.user.ID, "dev", "linux", "", role); err != nil {
			t.Fatal(err)
		}
	}

	status, body := env.request(http.MethodPost, "/api/v1/devices", tok, createDeviceRequest{
		Name: "new-controller", Platform: "android", Role: store.DeviceRoleController,
	})
	if status != http.StatusCreated {
		t.Fatalf("create controller when at cap = %d body=%s, want 201", status, body)
	}
	var created deviceJSON
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}

	delStatus, _ := env.request(http.MethodDelete, "/api/v1/devices/"+created.ID, tok, nil)
	if delStatus != http.StatusOK {
		t.Fatalf("DELETE device status = %d, want 200", delStatus)
	}
	if getStatus, _ := env.request(http.MethodGet, "/api/v1/devices/"+created.ID, tok, nil); getStatus != http.StatusNotFound {
		t.Fatalf("GET after delete status = %d, want 404", getStatus)
	}

	h := newHub()
	first := &client{hub: h, deviceID: "ctrl-1"}
	h.add(first)
	if err := h.addSession("sess-stale", "ctrl-1", "target-1"); err != nil {
		t.Fatal(err)
	}
	h.add(&client{hub: h, deviceID: "ctrl-1"})
	if h.hasSessionFor("ctrl-1") {
		t.Fatal("expected hub.add replacing client to remove stale sessions")
	}
}

func TestReplacedTargetRejectsStaleSessionICE(t *testing.T) {
	env := newTestEnv(t)
	token, _, err := env.store.CreateAuthToken(context.Background(), env.user.ID, store.TokenAccess, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	controller, err := env.store.CreateDevice(context.Background(), env.user.ID, "Controller", "darwin", "", store.DeviceRoleController)
	if err != nil {
		t.Fatal(err)
	}
	target, err := env.store.CreateDevice(context.Background(), env.user.ID, "Target", "windows", "", store.DeviceRoleTarget)
	if err != nil {
		t.Fatal(err)
	}

	connA := dialWS(t, env.http.URL, token)
	defer connA.Close(websocket.StatusNormalClosure, "bye")
	connB1 := dialWS(t, env.http.URL, token)
	defer connB1.Close(websocket.StatusNormalClosure, "bye")

	writeEnvelope(t, connA, protocol.TypeClientHello, "", controller.ID, "", protocol.ClientHelloPayload{Platform: "darwin", DeviceName: "Controller"})
	readUntilType(t, connA, protocol.TypePresenceUpdate, 5*time.Second)
	writeEnvelope(t, connB1, protocol.TypeClientHello, "", target.ID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Target"})
	readUntilType(t, connB1, protocol.TypePresenceUpdate, 5*time.Second)
	readUntilType(t, connA, protocol.TypePresenceUpdate, 5*time.Second)

	sessionID := protocol.NewID()
	writeEnvelope(t, connA, protocol.TypeSessionRequest, sessionID, controller.ID, target.ID, protocol.SessionRequestPayload{Mode: protocol.SessionModeTrusted})
	_ = readUntilType(t, connB1, protocol.TypeSessionRequest, 5*time.Second)

	// Connect a second WS for the same target device ID, replacing connB1 and clearing h.sessions.
	b1Closed := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for {
			if _, _, readErr := connB1.Read(ctx); readErr != nil {
				b1Closed <- readErr
				return
			}
		}
	}()
	connB2 := dialWS(t, env.http.URL, token)
	defer connB2.Close(websocket.StatusNormalClosure, "bye")
	writeEnvelope(t, connB2, protocol.TypeClientHello, "", target.ID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Target"})
	_ = readUntilType(t, connB2, protocol.TypePresenceUpdate, 5*time.Second)
	_ = readUntilType(t, connA, protocol.TypePresenceUpdate, 5*time.Second)
	if closeErr := <-b1Closed; websocket.CloseStatus(closeErr) != websocket.StatusPolicyViolation {
		t.Fatalf("replaced target close err = %v, want StatusPolicyViolation", closeErr)
	}

	// Sending signal.ice with explicit TargetDeviceID must be rejected instead of forwarded to connB2.
	writeEnvelope(t, connA, protocol.TypeSignalICE, sessionID, controller.ID, target.ID, protocol.ICEPayload{
		Candidate: "candidate:1 1 udp 1 127.0.0.1 9 typ host",
	})
	errEnv := readUntilType(t, connA, protocol.TypeError, 5*time.Second)
	var errPayload protocol.ErrorPayload
	if err := errEnv.DecodePayload(&errPayload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errPayload.Message, "no longer active") {
		t.Fatalf("unexpected error payload: %#v", errPayload)
	}

	// Sending session.end for a cleared session should succeed silently without reaching connB2.
	writeEnvelope(t, connA, protocol.TypeSessionEnd, sessionID, controller.ID, target.ID, protocol.SessionEndPayload{Reason: "cleanup"})
	writeEnvelope(t, connA, protocol.TypePing, "", controller.ID, "", nil)
	ctxA, cancelA := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelA()
	for {
		mt, data, err := connA.Read(ctxA)
		if err != nil {
			t.Fatal(err)
		}
		if mt != websocket.MessageText {
			continue
		}
		var envMsg protocol.Envelope
		if err := json.Unmarshal(data, &envMsg); err != nil {
			t.Fatal(err)
		}
		if envMsg.Type == protocol.TypeError {
			t.Fatalf("unexpected error after session.end: %s", string(data))
		}
		if envMsg.Type == protocol.TypePong {
			break
		}
	}

	writeEnvelope(t, connB2, protocol.TypePing, "", target.ID, "", nil)
	ctxB, cancelB := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelB()
	for {
		mt, data, err := connB2.Read(ctxB)
		if err != nil {
			t.Fatal(err)
		}
		if mt != websocket.MessageText {
			continue
		}
		var envMsg protocol.Envelope
		if err := json.Unmarshal(data, &envMsg); err != nil {
			t.Fatal(err)
		}
		if envMsg.Type == protocol.TypeSignalICE || envMsg.Type == protocol.TypeSessionEnd {
			t.Fatalf("replacement target unexpectedly received stale session message %s", envMsg.Type)
		}
		if envMsg.Type == protocol.TypePong {
			break
		}
	}
}

func TestPreferencesSyncDevicePatchAndQRAuth(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/auth/login", "", loginRequest{
		Email: "test@example.com", Password: "correct horse battery staple",
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d body=%s", status, body)
	}
	var loginResp struct {
		AccessToken string `json:"access_token"`
		Preferences struct {
			ThemePreset string `json:"theme_preset"`
		} `json:"preferences"`
	}
	if err := json.Unmarshal(body, &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp.AccessToken == "" || loginResp.Preferences.ThemePreset != "12t" {
		t.Fatalf("unexpected login response: %s", string(body))
	}
	tok := loginResp.AccessToken

	status, devBody := env.request(http.MethodPost, "/api/v1/devices", tok, createDeviceRequest{
		Name: "Pixel-9", Platform: "android", Role: "controller",
	})
	if status != http.StatusCreated {
		t.Fatalf("create controller status = %d body=%s", status, devBody)
	}
	var ctrl deviceJSON
	if err := json.Unmarshal(devBody, &ctrl); err != nil {
		t.Fatal(err)
	}

	status, tgtBody := env.request(http.MethodPost, "/api/v1/devices", tok, createDeviceRequest{
		Name: "Office-WS", Platform: "windows", PublicKey: "pub-key-1", Role: "target",
	})
	if status != http.StatusCreated {
		t.Fatalf("create target status = %d body=%s", status, tgtBody)
	}
	var tgt deviceJSON
	if err := json.Unmarshal(tgtBody, &tgt); err != nil {
		t.Fatal(err)
	}

	// Default preferences check
	status, prefBody := env.request(http.MethodGet, "/api/v1/account/preferences", tok, nil)
	if status != http.StatusOK {
		t.Fatalf("get prefs status = %d body=%s", status, prefBody)
	}
	var prefOut struct {
		Preferences      store.AccountPreferences `json:"preferences"`
		AvailablePresets []map[string]any         `json:"available_presets"`
	}
	if err := json.Unmarshal(prefBody, &prefOut); err != nil {
		t.Fatal(err)
	}
	if prefOut.Preferences.ThemePreset != "12t" || len(prefOut.AvailablePresets) < 2 {
		t.Fatalf("unexpected default preferences: %+v", prefOut)
	}

	// Connect mobile controller via WS and verify live preferences.update push
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(env.http.URL, "http") + "/ws"
	connMobile, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + tok}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer connMobile.Close(websocket.StatusNormalClosure, "")
	writeEnvelope(t, connMobile, protocol.TypeClientHello, "", ctrl.ID, "", protocol.ClientHelloPayload{
		Platform: "android", DeviceName: "Pixel-9",
	})
	// Wait until the server processes client.hello and registers connMobile in the hub.
	writeEnvelope(t, connMobile, protocol.TypePing, "", ctrl.ID, "", nil)
	for {
		mt, data, err := connMobile.Read(ctx)
		if err != nil {
			t.Fatalf("wait for client.hello pong: %v", err)
		}
		if mt != websocket.MessageText {
			continue
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type == protocol.TypePong {
			break
		}
	}

	// Update preferences via real client.UpdatePreferences with non-empty UpdatedAt
	api := dpclient.New(env.http.URL)
	api.SetTokens(tok, "")
	roundTripPrefs := dpclient.AccountPreferences{
		ThemePreset:           "12t",
		ColorMode:             "light",
		Language:              "en",
		DefaultCodec:          "vp9",
		BitrateCapMbps:        500,
		DefaultTurn:           true,
		AutoLockOnDisconnect:  true,
		DefaultAllowClipboard: true,
		DefaultAllowFiles:     false,
		UpdatedAt:             time.Now().UTC().Format(time.RFC3339),
	}
	if _, err := api.UpdatePreferences(ctx, roundTripPrefs); err != nil {
		t.Fatalf("client.UpdatePreferences failed: %v", err)
	}

	gotPush := false
	for !gotPush {
		mt, data, err := connMobile.Read(ctx)
		if err != nil {
			t.Fatalf("read ws push: %v", err)
		}
		if mt != websocket.MessageText {
			continue
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type == protocol.TypePreferencesUpdate {
			var p protocol.PreferencesUpdatePayload
			if err := msg.DecodePayload(&p); err != nil {
				t.Fatal(err)
			}
			if p.ThemePreset != "12t" || p.ColorMode != "light" || p.Language != "en" || p.DefaultCodec != "vp9" || p.BitrateCapMbps != 500 || !p.AutoLockOnDisconnect || p.DefaultAllowFiles {
				t.Fatalf("unexpected pushed prefs payload: %+v", p)
			}
			gotPush = true
		}
	}

	// Accept auto midpoint bitrate_cap_mbps = 0, and reject >10000 Mbps with HTTP 400
	autoBitrate := 0
	if st, _ := env.request(http.MethodPut, "/api/v1/account/preferences", tok, updatePreferencesRequest{BitrateCapMbps: &autoBitrate}); st != http.StatusOK {
		t.Fatalf("auto bitrate status = %d, want 200", st)
	}
	badPreset := "unknown-preset"
	if st, _ := env.request(http.MethodPut, "/api/v1/account/preferences", tok, updatePreferencesRequest{ThemePreset: &badPreset}); st != http.StatusBadRequest {
		t.Fatalf("unknown preset status = %d, want 400", st)
	}
	badBitrate := 10001
	if st, _ := env.request(http.MethodPut, "/api/v1/account/preferences", tok, updatePreferencesRequest{BitrateCapMbps: &badBitrate}); st != http.StatusBadRequest {
		t.Fatalf("excessive bitrate status = %d, want 400", st)
	}
	// Reject invalid MAC address on device PATCH
	badMAC := "not-a-mac"
	if st, _ := env.request(http.MethodPatch, "/api/v1/devices/"+tgt.ID, tok, updateDeviceRequest{MACAddress: &badMAC}); st != http.StatusBadRequest {
		t.Fatalf("invalid MAC status = %d, want 400", st)
	}

	// PATCH device metadata & verify auth_policy=pin rejects SessionModeTrusted
	grp := "深圳机房"
	fav := true
	pol := "pin"
	mac := "AA:BB:CC:DD:EE:FF"
	ip := "10.0.0.12"
	status, patchBody := env.request(http.MethodPatch, "/api/v1/devices/"+tgt.ID, tok, updateDeviceRequest{
		GroupName: &grp, Favorite: &fav, AuthPolicy: &pol, MACAddress: &mac, LastIP: &ip,
	})
	if status != http.StatusOK {
		t.Fatalf("patch device status = %d body=%s", status, patchBody)
	}
	var patched deviceJSON
	if err := json.Unmarshal(patchBody, &patched); err != nil {
		t.Fatal(err)
	}
	if patched.GroupName != grp || !patched.Favorite || patched.AuthPolicy != "pin" || patched.MACAddress != mac || patched.LastIP != ip {
		t.Fatalf("patched device = %+v", patched)
	}

	// Online target with auth_policy=pin must reject trusted session request
	connTarget, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + tok}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer connTarget.Close(websocket.StatusNormalClosure, "")
	writeEnvelope(t, connTarget, protocol.TypeClientHello, "", tgt.ID, "", protocol.ClientHelloPayload{
		Platform: "windows", DeviceName: "Office-PC",
	})
	// Wait until target hello registers in hub
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := env.server.hub.get(tgt.ID); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	writeEnvelope(t, connMobile, protocol.TypeSessionRequest, "sess-pin-block", ctrl.ID, tgt.ID, protocol.SessionRequestPayload{
		Mode: protocol.SessionModeTrusted,
	})
	gotRejectErr := false
	for !gotRejectErr {
		mt, data, err := connMobile.Read(ctx)
		if err != nil {
			t.Fatalf("read error frame: %v", err)
		}
		if mt != websocket.MessageText {
			continue
		}
		var msg protocol.Envelope
		if err := json.Unmarshal(data, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type == protocol.TypeError {
			gotRejectErr = true
		}
	}

	// QR mobile approval flow with challenge verification
	qrStarted, err := api.StartQRAuth(ctx)
	if err != nil || qrStarted.QRID == "" || qrStarted.Challenge == "" {
		t.Fatalf("StartQRAuth failed: %+v err=%v", qrStarted, err)
	}
	// Wrong challenge must fail with 403
	if st, _ := env.request(http.MethodPost, "/api/v1/auth/qr/"+qrStarted.QRID+"/poll", "", qrPollRequest{Challenge: "wrong-challenge"}); st != http.StatusForbidden {
		t.Fatalf("qr poll wrong challenge status = %d, want 403", st)
	}
	// Approving invalid ID returns 410 and must not leak DB tokens
	beforeTokCount := countAuthTokenRows(t, env.server.cfg.DatabasePath)
	if st, _ := env.request(http.MethodPost, "/api/v1/auth/qr/nonexistent-qr/approve", tok, map[string]string{}); st != http.StatusGone {
		t.Fatalf("qr approve nonexistent status = %d, want 410", st)
	}
	if afterTokCount := countAuthTokenRows(t, env.server.cfg.DatabasePath); afterTokCount != beforeTokCount {
		t.Fatalf("auth_tokens leaked on failed qr approve: before=%d after=%d", beforeTokCount, afterTokCount)
	}

	if st, body := env.request(http.MethodPost, "/api/v1/auth/qr/"+qrStarted.QRID+"/approve", tok, map[string]string{}); st != http.StatusOK {
		t.Fatalf("qr approve status = %d body=%s", st, body)
	}
	pollResp, err := api.PollQRAuth(ctx, qrStarted.QRID, qrStarted.Challenge)
	if err != nil || pollResp.Status != "approved" || pollResp.AccessToken == "" {
		t.Fatalf("PollQRAuth = %+v err=%v", pollResp, err)
	}
}

func countAuthTokenRows(t *testing.T, dbPath string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM auth_tokens`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
