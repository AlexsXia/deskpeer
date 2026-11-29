package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/sessionstore"
)

func TestPersistAndClearSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	t.Setenv("DESKPEER_SESSION_PATH", path)
	a := &app{client: client.New("http://127.0.0.1")}
	a.client.SetTokens("access-token", "refresh-token")

	a.persistSession()
	got, err := sessionstore.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "refresh-token" {
		t.Fatalf("saved token = %q", got)
	}
	a.clearSession()
	if _, err := sessionstore.Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("session still exists: %v", err)
	}
}

func TestSessionInvalid(t *testing.T) {
	if !sessionInvalid(&client.HTTPError{Status: 401}) {
		t.Fatal("401 should invalidate the session")
	}
	if sessionInvalid(&client.HTTPError{Status: 500}) {
		t.Fatal("500 must keep the session for retry")
	}
	if sessionInvalid(errors.New("network unavailable")) {
		t.Fatal("network errors must keep the session for retry")
	}
}

func TestRestoreTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	t.Setenv("DESKPEER_SESSION_PATH", path)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/refresh":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			if body["refresh_token"] != "old-refresh" {
				t.Errorf("refresh token = %q", body["refresh_token"])
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token":  "new-access",
				"refresh_token": "new-refresh",
			})
		case "/api/v1/me":
			if got := r.Header.Get("Authorization"); got != "Bearer new-access" {
				t.Errorf("Authorization = %q", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         "user-1",
				"email":      "user@example.com",
				"role":       "user",
				"created_at": time.Now().UTC().Format(time.RFC3339),
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	a := &app{client: client.New(server.URL)}
	user, err := a.restoreTokens(context.Background(), "old-refresh")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "user-1" || user.Email != "user@example.com" {
		t.Fatalf("user = %#v", user)
	}
	stored, err := sessionstore.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if stored != "new-refresh" {
		t.Fatalf("stored refresh token = %q", stored)
	}
}
