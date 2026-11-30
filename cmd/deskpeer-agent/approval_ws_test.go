package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/consent"
	"syngnat.top/deskpeer/internal/identity"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/securemsg"
	"syngnat.top/deskpeer/internal/unattended"
)

type staticPrompter struct {
	allowed bool
	err     error
}

func (p staticPrompter) Ask(context.Context, consent.Request) (consent.Decision, error) {
	if p.err != nil {
		return consent.Decision{}, p.err
	}
	return consent.Decision{Allowed: p.allowed, Permissions: protocol.DefaultAttendedPermissions()}, nil
}

func TestAttendedApprovalSendsAcceptOrReject(t *testing.T) {
	for _, tc := range []struct {
		name     string
		allowed  bool
		wantType protocol.Type
	}{
		{name: "accept", allowed: true, wantType: protocol.TypeSessionAccept},
		{name: "reject", allowed: false, wantType: protocol.TypeSessionReject},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverConn, signalConn, closeServer := newTestSignalPair(t)
			defer closeServer()

			target, err := identity.Generate()
			if err != nil {
				t.Fatal(err)
			}
			target.DeviceID = "target-1"
			a := &agent{
				identity: target,
				ws:       signalConn,
				gate:     unattended.NewGate(),
				prompter: staticPrompter{allowed: tc.allowed},
				pending:  make(map[string]*pendingApproval),
				log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
			}
			request, err := protocol.NewEnvelope(protocol.TypeSessionRequest, "session-1", "controller-1", "target-1", protocol.SessionRequestPayload{
				Mode: protocol.SessionModeAttended,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := a.handleRequest(request); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			messageType, data, err := serverConn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if messageType != websocket.MessageText {
				t.Fatalf("message type = %v", messageType)
			}
			var reply protocol.Envelope
			if err := json.Unmarshal(data, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Type != tc.wantType {
				t.Fatalf("reply type = %s, want %s", reply.Type, tc.wantType)
			}
		})
	}
}

func TestTrustedRequestAutoAccepts(t *testing.T) {
	serverConn, signalConn, closeServer := newTestSignalPair(t)
	defer closeServer()

	target, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	target.DeviceID = "target-1"
	a := &agent{
		identity: target,
		ws:       signalConn,
		gate:     unattended.NewGate(),
		pending:  make(map[string]*pendingApproval),
		log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	request, err := protocol.NewEnvelope(protocol.TypeSessionRequest, "session-1", "controller-1", "target-1", protocol.SessionRequestPayload{
		Mode: protocol.SessionModeTrusted,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.handleRequest(request); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	messageType, data, err := serverConn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.MessageText {
		t.Fatalf("message type = %v", messageType)
	}
	var reply protocol.Envelope
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Type != protocol.TypeSessionAccept || reply.SessionID != "session-1" {
		t.Fatalf("reply = %#v", reply)
	}
	_, permissions := a.takePendingForOffer("session-1", "controller-1")
	if !permissions.Screen || !permissions.Mouse || permissions.AudioMic {
		t.Fatalf("permissions = %#v", permissions)
	}
}

func newTestSignalPair(t *testing.T) (*websocket.Conn, *client.SignalConn, func()) {
	t.Helper()
	accepted := make(chan *websocket.Conn, 1)
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"deskpeer.v1"}})
		if err != nil {
			return
		}
		accepted <- conn
		<-done
		_ = conn.Close(websocket.StatusNormalClosure, "test done")
	}))
	cli := client.New(server.URL)
	cli.SetTokens("test-token", "")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	signalConn, err := cli.DialSignal(ctx)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	select {
	case serverConn := <-accepted:
		return serverConn, signalConn, func() {
			close(done)
			server.Close()
		}
	case <-ctx.Done():
		_ = signalConn.Close()
		server.Close()
		t.Fatal("timed out waiting for test websocket")
		return nil, nil, func() {}
	}
}

func TestUnattendedRequestSendsAcceptOrReject(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pin       string
		wantType  protocol.Type
		wantError bool
	}{
		{name: "correct", pin: "012345", wantType: protocol.TypeSessionAccept},
		{name: "wrong", pin: "654321", wantType: protocol.TypeSessionReject, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverConn, signalConn, closeServer := newTestSignalPair(t)
			defer closeServer()

			target, err := identity.Generate()
			if err != nil {
				t.Fatal(err)
			}
			target.DeviceID = "target-1"
			bundle, err := target.PublicBundle()
			if err != nil {
				t.Fatal(err)
			}
			statePath := filepath.Join(t.TempDir(), "unattended.json")
			if err := unattended.SetPassword(statePath, "012345"); err != nil {
				t.Fatal(err)
			}
			encrypted, err := securemsg.Encrypt(bundle, []byte(tc.pin), securemsg.SessionContext("session-1", "controller-1", "target-1"))
			if err != nil {
				t.Fatal(err)
			}
			a := &agent{
				identity:  target,
				ws:        signalConn,
				gate:      unattended.NewGate(),
				statePath: statePath,
				pending:   make(map[string]*pendingApproval),
				log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
			}
			request, err := protocol.NewEnvelope(protocol.TypeSessionRequest, "session-1", "controller-1", "target-1", protocol.SessionRequestPayload{
				Mode:       protocol.SessionModeUnattended,
				Unattended: encrypted,
			})
			if err != nil {
				t.Fatal(err)
			}
			err = a.handleRequest(request)
			if tc.wantError && err == nil {
				t.Fatal("expected request error")
			}
			if !tc.wantError && err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			messageType, data, err := serverConn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if messageType != websocket.MessageText {
				t.Fatalf("message type = %v", messageType)
			}
			var reply protocol.Envelope
			if err := json.Unmarshal(data, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Type != tc.wantType {
				t.Fatalf("reply type = %s, want %s", reply.Type, tc.wantType)
			}
		})
	}
}
