package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestAnonymousShareRegistrationCodeAndRouting(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/share/register", "", map[string]string{
		"name": "Shared PC", "platform": "windows", "public_key": "x25519-public",
	})
	if status != http.StatusCreated {
		t.Fatalf("share register status = %d body=%s", status, body)
	}
	var share struct {
		DeviceID string `json:"device_id"`
		Token    string `json:"token"`
	}
	if err := json.Unmarshal(body, &share); err != nil {
		t.Fatal(err)
	}
	if share.DeviceID == "" || share.Token == "" {
		t.Fatalf("bad share registration: %s", body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/share/codes", share.Token, nil)
	if status != http.StatusOK {
		t.Fatalf("share code status = %d body=%s", status, body)
	}
	var issued struct {
		Code   string `json:"code"`
		Target struct {
			ID        string `json:"id"`
			PublicKey string `json:"public_key"`
		} `json:"target"`
	}
	if err := json.Unmarshal(body, &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Code == "" || issued.Target.ID != share.DeviceID || issued.Target.PublicKey != "x25519-public" {
		t.Fatalf("bad share code: %s", body)
	}

	if status, body := env.request(http.MethodGet, "/api/v1/share/ice", share.Token, nil); status != http.StatusOK {
		t.Fatalf("share ice status = %d body=%s", status, body)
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
		t.Fatalf("bad guest join: %s", body)
	}

	targetConn := dialShareWS(t, env.http.URL, share.Token)
	defer targetConn.Close(websocket.StatusNormalClosure, "bye")
	guestConn := dialGuestWS(t, env.http.URL, joined.Token)
	defer guestConn.Close(websocket.StatusNormalClosure, "bye")

	writeEnvelope(t, targetConn, protocol.TypeClientHello, "", share.DeviceID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Shared PC"})
	writeEnvelope(t, targetConn, protocol.TypePing, "", share.DeviceID, "", nil)
	readUntilType(t, targetConn, protocol.TypePong, 5*time.Second)
	writeEnvelope(t, guestConn, protocol.TypeClientHello, "", joined.DeviceID, "", protocol.ClientHelloPayload{Platform: "windows", DeviceName: "Guest Controller"})
	writeEnvelope(t, guestConn, protocol.TypePing, "", joined.DeviceID, "", nil)
	readUntilType(t, guestConn, protocol.TypePong, 5*time.Second)

	unattendedID := protocol.NewID()
	writeEnvelope(t, guestConn, protocol.TypeSessionRequest, unattendedID, joined.DeviceID, share.DeviceID, protocol.SessionRequestPayload{Mode: protocol.SessionModeUnattended})
	rejected := readUntilType(t, guestConn, protocol.TypeError, 5*time.Second)
	if rejected.SessionID != unattendedID {
		t.Fatalf("unexpected guest error: %#v", rejected)
	}

	sessionID := protocol.NewID()
	writeEnvelope(t, guestConn, protocol.TypeSessionRequest, sessionID, joined.DeviceID, share.DeviceID, protocol.SessionRequestPayload{Mode: protocol.SessionModeAttended})
	request := readUntilType(t, targetConn, protocol.TypeSessionRequest, 5*time.Second)
	if request.SessionID != sessionID || request.DeviceID != joined.DeviceID || request.TargetDeviceID != share.DeviceID {
		t.Fatalf("bad share request: %#v", request)
	}

	writeEnvelope(t, targetConn, protocol.TypeSessionAccept, sessionID, share.DeviceID, joined.DeviceID, protocol.SessionAcceptPayload{Accepted: true})
	accepted := readUntilType(t, guestConn, protocol.TypeSessionAccept, 5*time.Second)
	if accepted.SessionID != sessionID || accepted.DeviceID != share.DeviceID {
		t.Fatalf("bad share accept: %#v", accepted)
	}
}

func TestAnonymousShareRegistrationValidatesPublicKey(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.request(http.MethodPost, "/api/v1/share/register", "", map[string]string{
		"name": "Shared PC", "platform": "windows",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("share register without key status = %d body=%s", status, body)
	}
	if status, _ := env.request(http.MethodPost, "/api/v1/share/codes", "not-a-token", nil); status != http.StatusUnauthorized {
		t.Fatalf("invalid share token status = %d", status)
	}
}

func dialShareWS(t *testing.T, baseURL, token string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/ws/share"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader:   http.Header{"Authorization": []string{"Bearer " + token}},
		Subprotocols: []string{"deskpeer.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}
