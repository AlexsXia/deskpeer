package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/store"
)

func TestHandleICEReturnsGroupedTURNNodesWithLabels(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "deskpeer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Config{
		Listen:           "127.0.0.1:0",
		PublicURL:        "http://127.0.0.1:8080",
		TURNSecret:       "test-turn-secret",
		STUNURLs:         []string{"stun:43.139.148.5:3478", "stun:129.204.155.85:3478"},
		TURNURLs:         []string{"turn:43.139.148.5:3478?transport=udp", "turn:43.139.148.5:3478?transport=tcp", "turn:129.204.155.85:3478?transport=udp", "turn:129.204.155.85:3478?transport=tcp"},
		TURNLabels:       map[string]string{"43.139.148.5": "广州 1 (4M)", "129.204.155.85": "广州 MH (3M)"},
		TURNMaxKbps:      map[string]int{"43.139.148.5": 3200, "129.204.155.85": 2400},
		AccessTTL:        15 * time.Minute,
		RefreshTTL:       24 * time.Hour,
		EnrollmentTTL:    10 * time.Minute,
		TURNTTL:          12 * time.Hour,
		RegistrationOpen: true,
	}
	srv := New(cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer srv.Close()

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	regBody, _ := json.Marshal(map[string]string{
		"email":    "multiturn@example.com",
		"password": "correct-horse-battery-staple",
	})
	regResp, err := http.Post(ts.URL+"/api/v1/auth/register", "application/json", bytes.NewReader(regBody))
	if err != nil {
		t.Fatal(err)
	}
	defer regResp.Body.Close()
	if regResp.StatusCode != http.StatusCreated && regResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(regResp.Body)
		t.Fatalf("register status = %d: %s", regResp.StatusCode, raw)
	}
	var authBody struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(regResp.Body).Decode(&authBody); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/ice", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+authBody.AccessToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/ice status = %d", resp.StatusCode)
	}

	var body iceResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.TurnNodes) != 2 {
		t.Fatalf("turn_nodes count = %d, want 2: %+v", len(body.TurnNodes), body.TurnNodes)
	}
	if body.TurnNodes[0].Host != "43.139.148.5" || body.TurnNodes[0].Label != "广州 1 (4M)" || body.TurnNodes[0].MaxKbps != 3200 || len(body.TurnNodes[0].URLs) != 2 {
		t.Fatalf("node[0] = %+v", body.TurnNodes[0])
	}
	if body.TurnNodes[1].Host != "129.204.155.85" || body.TurnNodes[1].Label != "广州 MH (3M)" || body.TurnNodes[1].MaxKbps != 2400 || len(body.TurnNodes[1].URLs) != 2 {
		t.Fatalf("node[1] = %+v", body.TurnNodes[1])
	}
}
