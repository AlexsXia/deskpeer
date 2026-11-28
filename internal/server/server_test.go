package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
)

type testEnv struct {
	t       *testing.T
	store   *store.Store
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
		Dev:           true,
		Listen:        "127.0.0.1:0",
		DatabasePath:  dbPath,
		PublicURL:     "http://127.0.0.1",
		TURNSecret:    "test-turn-secret",
		TURNURLs:      []string{"turn:turn.syngnat.top:3478?transport=udp"},
		AccessTTL:     time.Minute,
		RefreshTTL:    time.Hour,
		EnrollmentTTL: 10 * time.Minute,
		TURNTTL:       12 * time.Hour,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ts := httptest.NewServer(New(cfg, st, logger).Handler())
	env := &testEnv{t: t, store: st, http: ts, user: user}
	t.Cleanup(func() {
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

func TestWebSocketSessionRouting(t *testing.T) {
	env := newTestEnv(t)
	deviceA, err := env.store.CreateDevice(context.Background(), env.user.ID, "Controller", "windows", "")
	if err != nil {
		t.Fatal(err)
	}
	deviceB, err := env.store.CreateDevice(context.Background(), env.user.ID, "Target", "windows", "")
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

	sessionID := protocol.NewID()
	writeEnvelope(t, connA, protocol.TypeSessionRequest, sessionID, deviceA.ID, deviceB.ID, protocol.SessionRequestPayload{Mode: "attended"})
	request := readUntilType(t, connB, protocol.TypeSessionRequest, 5*time.Second)
	if request.DeviceID != deviceA.ID || request.SessionID != sessionID {
		t.Fatalf("bad forwarded request: %#v", request)
	}

	writeEnvelope(t, connB, protocol.TypeSessionAccept, sessionID, deviceB.ID, deviceA.ID, protocol.SessionAcceptPayload{Accepted: true})
	accepted := readUntilType(t, connA, protocol.TypeSessionAccept, 5*time.Second)
	if accepted.DeviceID != deviceB.ID {
		t.Fatalf("bad accepted sender: %#v", accepted)
	}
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
