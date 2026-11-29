package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShareClientEndpointsAndSignalMode(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/share/register", func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "" {
			t.Fatalf("share registration sent authorization: %q", auth)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["name"] != "Shared PC" || body["platform"] != "windows" || body["public_key"] != "public-key" {
			t.Fatalf("unexpected registration body: %#v", body)
		}
		writeTestJSON(t, w, http.StatusCreated, map[string]any{
			"device_id": "share-1", "token": "share-token", "expires_at": 10,
			"target": map[string]string{"id": "share-1", "name": "Shared PC", "platform": "windows", "public_key": "public-key", "role": "target"},
		})
	})
	mux.HandleFunc("POST /api/v1/share/codes", func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "Bearer share-token" {
			t.Fatalf("share code authorization = %q", auth)
		}
		writeTestJSON(t, w, http.StatusOK, map[string]any{
			"code": "123456789", "expires_at": 20,
			"target": map[string]string{"id": "share-1", "name": "Shared PC", "platform": "windows", "public_key": "public-key", "role": "target"},
		})
	})
	mux.HandleFunc("GET /api/v1/share/ice", func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "Bearer share-token" {
			t.Fatalf("share ICE authorization = %q", auth)
		}
		writeTestJSON(t, w, http.StatusOK, map[string]any{
			"urls": []string{"turn:turn.example.test:3478"}, "username": "user", "credential": "credential", "expires_at": 30,
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	c := New(server.URL)
	registration, err := c.RegisterShare(context.Background(), "Shared PC", "windows", "public-key")
	if err != nil {
		t.Fatal(err)
	}
	if registration.DeviceID != "share-1" || registration.Token != "share-token" || registration.Target.PublicKey != "public-key" {
		t.Fatalf("registration = %#v", registration)
	}
	c.SetTokens(registration.Token, "")
	c.SetShareSignal(true)
	if c.GuestSignal() || !c.ShareSignal() {
		t.Fatalf("signal modes: guest=%v share=%v", c.GuestSignal(), c.ShareSignal())
	}
	code, err := c.CreateShareCode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if code.Code != "123456789" || code.Target.ID != "share-1" {
		t.Fatalf("share code = %#v", code)
	}
	ice, err := c.ICE(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ice.URLs) != 1 || ice.Username != "user" {
		t.Fatalf("ICE = %#v", ice)
	}
	wsURL, err := c.signalURL()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(wsURL, "/ws/share") {
		t.Fatalf("share signal URL = %q", wsURL)
	}
	c.SetGuestSignal(true)
	if c.ShareSignal() {
		t.Fatal("guest mode did not clear share mode")
	}
}

func writeTestJSON(t *testing.T, w http.ResponseWriter, status int, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatal(err)
	}
}
