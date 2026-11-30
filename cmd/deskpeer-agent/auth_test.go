package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestICECredentialsRefreshesAuthBeforeRequest(t *testing.T) {
	ensured := false
	a := &agent{
		ensureAuth: func(context.Context) error {
			ensured = true
			return errors.New("expired")
		},
	}
	if _, err := a.iceCredentials(context.Background()); err == nil {
		t.Fatal("iceCredentials ignored ensureAuth failure")
	}
	if !ensured {
		t.Fatal("iceCredentials did not refresh auth first")
	}
}

func TestICECredentialsRetriesAfterUnauthorized(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/api/v1/ice" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fresh-token" {
			http.Error(w, `{"code":"unauthorized","message":"expired"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"urls":["stun:turn.example:3478"],"username":"user","credential":"pass","expires_at":4102444800}`))
	}))
	t.Cleanup(server.Close)

	c := client.New(server.URL)
	c.SetTokens("stale-token", "refresh-token")
	refreshed := false
	ensureCalls := 0
	a := &agent{
		client: c,
		ensureAuth: func(context.Context) error {
			ensureCalls++
			return nil
		},
		refreshAuth: func(context.Context, bool) error {
			refreshed = true
			c.SetTokens("fresh-token", "refresh-token")
			return nil
		},
	}
	creds, err := a.iceCredentials(context.Background())
	if err != nil {
		t.Fatalf("iceCredentials: %v", err)
	}
	if !refreshed || ensureCalls != 1 {
		t.Fatalf("refresh=%v ensureCalls=%d", refreshed, ensureCalls)
	}
	if requests != 2 {
		t.Fatalf("ICE requests = %d, want 2", requests)
	}
	if len(creds.URLs) != 1 || creds.URLs[0] != "stun:turn.example:3478" {
		t.Fatalf("credentials = %+v", creds)
	}
}
