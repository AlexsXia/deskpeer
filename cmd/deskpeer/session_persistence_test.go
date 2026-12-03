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

func TestRestoreSavedSessionUsesFreshAccessToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	t.Setenv("DESKPEER_SESSION_PATH", path)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/me":
			if got := r.Header.Get("Authorization"); got != "Bearer fresh-access" {
				http.Error(w, "wrong access token", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "user-1", "email": "user@example.com", "role": "user",
			})
		case "/api/v1/auth/refresh":
			t.Error("fresh access token must not rotate the refresh token")
			http.Error(w, "unexpected refresh", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	saved := sessionstore.Session{
		AccessToken:     "fresh-access",
		RefreshToken:    "refresh-token",
		AccessExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}
	a := &app{client: client.New(server.URL)}
	user, err := a.restoreSavedSession(context.Background(), saved)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "user-1" {
		t.Fatalf("user = %#v", user)
	}
}

func TestRestoreTokensRetriesLatestDiskSession(t *testing.T) {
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
			switch body["refresh_token"] {
			case "old-refresh":
				if err := sessionstore.SaveSession(path, sessionstore.Session{RefreshToken: "new-refresh"}); err != nil {
					t.Error(err)
				}
				http.Error(w, "rotated elsewhere", http.StatusUnauthorized)
			case "new-refresh":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  "new-access",
					"refresh_token": "final-refresh",
					"expires_in":    60,
				})
			default:
				http.Error(w, "bad refresh", http.StatusUnauthorized)
			}
		case "/api/v1/me":
			if got := r.Header.Get("Authorization"); got != "Bearer new-access" {
				http.Error(w, "wrong access token", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "user-1", "email": "user@example.com", "role": "user",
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
	if user.ID != "user-1" {
		t.Fatalf("user = %#v", user)
	}
	stored, err := sessionstore.LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if stored.RefreshToken != "final-refresh" || stored.AccessToken != "new-access" {
		t.Fatalf("stored session = %#v", stored)
	}
}

func TestRefreshWithFallbackAdoptsSiblingDiskAccessTokenWithoutRotating(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	t.Setenv("DESKPEER_SESSION_PATH", path)
	if err := sessionstore.SaveSession(path, sessionstore.Session{
		AccessToken:     "disk-access",
		RefreshToken:    "disk-refresh",
		AccessExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/refresh":
			t.Error("must not rotate refresh token when disk access token is valid")
			http.Error(w, "unexpected refresh", http.StatusInternalServerError)
		case "/api/v1/me":
			if got := r.Header.Get("Authorization"); got != "Bearer disk-access" {
				http.Error(w, "wrong access token", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "user-1", "email": "user@example.com"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	a := &app{client: client.New(server.URL)}
	a.client.SetSession("stale-access", "stale-refresh", time.Now().UTC().Add(-time.Minute))
	if err := a.refreshWithFallback(context.Background(), "stale-refresh"); err != nil {
		t.Fatalf("refreshWithFallback: %v", err)
	}
	if got := a.client.AccessToken(); got != "disk-access" {
		t.Fatalf("access token = %q, want disk-access", got)
	}
}

func TestRefreshWithFallbackAdoptsSiblingServiceSession(t *testing.T) {
	t.Run("adopts fresh access token from sibling session and persists to disk", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "session.json")
		t.Setenv("DESKPEER_SESSION_PATH", path)
		if err := sessionstore.SaveSession(path, sessionstore.Session{
			RefreshToken: "stale-refresh",
		}); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/auth/refresh":
				t.Error("must not rotate refresh token when sibling access token is valid")
				http.Error(w, "unexpected refresh", http.StatusInternalServerError)
			case "/api/v1/me":
				if got := r.Header.Get("Authorization"); got != "Bearer service-access" {
					http.Error(w, "wrong access token", http.StatusUnauthorized)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "user-1", "email": "user@example.com"})
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		a := &app{
			client: client.New(server.URL),
			siblingSessionLoader: func() (sessionstore.Session, bool) {
				return sessionstore.Session{
					AccessToken:     "service-access",
					RefreshToken:    "service-refresh",
					AccessExpiresAt: time.Now().UTC().Add(10 * time.Minute),
				}, true
			},
		}
		a.client.SetSession("stale-access", "stale-refresh", time.Now().UTC().Add(-time.Minute))
		if err := a.refreshWithFallback(context.Background(), "stale-refresh"); err != nil {
			t.Fatalf("refreshWithFallback: %v", err)
		}
		if got := a.client.AccessToken(); got != "service-access" {
			t.Fatalf("access token = %q, want service-access", got)
		}
		stored, err := sessionstore.LoadSession(path)
		if err != nil {
			t.Fatal(err)
		}
		if stored.RefreshToken != "service-refresh" || stored.AccessToken != "service-access" {
			t.Fatalf("stored session = %#v, want service tokens persisted", stored)
		}
	})

	t.Run("retries refresh with sibling refresh token after 401 invalid_refresh_token", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "session.json")
		t.Setenv("DESKPEER_SESSION_PATH", path)
		if err := sessionstore.SaveSession(path, sessionstore.Session{
			RefreshToken: "stale-refresh",
		}); err != nil {
			t.Fatal(err)
		}
		var siblingSession *sessionstore.Session
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/auth/refresh":
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					http.Error(w, "bad json", http.StatusBadRequest)
					return
				}
				switch body["refresh_token"] {
				case "stale-refresh":
					siblingSession = &sessionstore.Session{RefreshToken: "service-refresh"}
					http.Error(w, `{"code":"invalid_refresh_token","message":"rotated"}`, http.StatusUnauthorized)
				case "service-refresh":
					_ = json.NewEncoder(w).Encode(map[string]any{
						"access_token":  "new-access",
						"refresh_token": "final-refresh",
						"expires_in":    600,
					})
				default:
					http.Error(w, "bad refresh", http.StatusUnauthorized)
				}
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		a := &app{
			client: client.New(server.URL),
			siblingSessionLoader: func() (sessionstore.Session, bool) {
				if siblingSession == nil {
					return sessionstore.Session{}, false
				}
				return *siblingSession, true
			},
		}
		a.client.SetSession("stale-access", "stale-refresh", time.Now().UTC().Add(-time.Minute))
		if err := a.refreshWithFallback(context.Background(), "stale-refresh"); err != nil {
			t.Fatalf("refreshWithFallback: %v", err)
		}
		access, refresh, _ := a.client.Session()
		if access != "new-access" || refresh != "final-refresh" {
			t.Fatalf("client session = (%q, %q), want (new-access, final-refresh)", access, refresh)
		}
		stored, err := sessionstore.LoadSession(path)
		if err != nil {
			t.Fatal(err)
		}
		if stored.RefreshToken != "final-refresh" || stored.AccessToken != "new-access" {
			t.Fatalf("stored session = %#v, want final tokens persisted", stored)
		}
	})
}
