package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginMeICEAndTokens(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["email"] != "test@example.com" || body["password"] != "password123" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"invalid_credentials","message":"bad"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-1", "refresh_token": "refresh-1",
			"user": map[string]string{"id": "u1", "email": "test@example.com", "role": "user"},
		})
	})
	mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "u1", "email": "test@example.com", "role": "user"})
	})
	mux.HandleFunc("GET /api/v1/ice", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(ICECredentials{
			URLs: []string{"turn:turn.syngnat.top:3478?transport=udp"}, Username: "1800000000:u1", Credential: "secret", ExpiresAt: 1800000000,
		})
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	c := New(ts.URL)
	user, err := c.Login(context.Background(), "test@example.com", "password123")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "u1" || c.AccessToken() != "access-1" {
		t.Fatalf("user=%#v token=%q", user, c.AccessToken())
	}
	access, refresh := c.Tokens()
	if access != "access-1" || refresh != "refresh-1" {
		t.Fatalf("tokens = %q %q", access, refresh)
	}
	me, err := c.Me(context.Background())
	if err != nil || me.Email != "test@example.com" {
		t.Fatalf("me=%#v err=%v", me, err)
	}
	ice, err := c.ICE(context.Background())
	if err != nil || ice.Username == "" || len(ice.URLs) == 0 {
		t.Fatalf("ice=%#v err=%v", ice, err)
	}
}

func TestLoginHTTPError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"invalid_credentials","message":"bad"}}`))
	}))
	defer ts.Close()

	_, err := New(ts.URL).Login(context.Background(), "x", "y")
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusUnauthorized || httpErr.Code != "invalid_credentials" {
		t.Fatalf("err = %#v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestGETRetriesTransportFailureOnce(t *testing.T) {
	var calls int
	c := New("http://deskpeer.test")
	c.SetTokens("access", "refresh")
	c.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("stale keep-alive connection")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"devices":[]}`)),
			Request:    req,
		}, nil
	})})

	if _, err := c.ListDevices(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("GET attempts = %d, want 2", calls)
	}
}

func TestPOSTDoesNotRetryTransportFailure(t *testing.T) {
	var calls int
	c := New("http://deskpeer.test")
	c.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("offline")
	})})

	if _, err := c.Login(context.Background(), "test@example.com", "password"); err == nil {
		t.Fatal("expected login to fail")
	}
	if calls != 1 {
		t.Fatalf("POST attempts = %d, want 1", calls)
	}
}
func TestSignalURL(t *testing.T) {
	cases := map[string]string{
		"http://127.0.0.1:8080":           "ws://127.0.0.1:8080/ws",
		"https://signal.syngnat.top:8443": "wss://signal.syngnat.top:8443/ws",
	}
	for in, want := range cases {
		got, err := New(in).signalURL()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s -> %s, want %s", in, got, want)
		}
	}
}
