package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/config"
	"syngnat.top/deskpeer/internal/store"
)

func verifyHMACPass(secret, username, got string) bool {
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(username))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return want == got
}

func TestCustomICEModesMaskingAndPerNodeCredentials(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "deskpeer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Config{
		Listen:           "127.0.0.1:0",
		PublicURL:        "http://127.0.0.1:8080",
		TURNSecret:       "official-server-turn-secret",
		DataKey:          "server-custom-ice-data-key",
		STUNURLs:         []string{"stun:43.139.148.5:3478"},
		TURNURLs:         []string{"turn:43.139.148.5:3478?transport=udp", "turn:43.139.148.5:3478?transport=tcp"},
		TURNLabels:       map[string]string{"43.139.148.5": "Official GZ"},
		TURNMaxKbps:      map[string]int{"43.139.148.5": 3200},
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
		"email":    "hybrid@example.com",
		"password": "correct-horse-battery-staple",
	})
	regResp, err := http.Post(ts.URL+"/api/v1/auth/register", "application/json", bytes.NewReader(regBody))
	if err != nil {
		t.Fatal(err)
	}
	defer regResp.Body.Close()
	var authBody struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(regResp.Body).Decode(&authBody); err != nil {
		t.Fatal(err)
	}
	doReq := func(method, path string, payload any) *http.Response {
		var body io.Reader
		if payload != nil {
			raw, _ := json.Marshal(payload)
			body = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, ts.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+authBody.AccessToken)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Default GET /api/v1/ice/custom -> off
	resp := doReq(http.MethodGet, "/api/v1/ice/custom", nil)
	var view customICEResponse
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || view.Mode != store.CustomICEModeOff {
		t.Fatalf("default custom ICE = %d %+v", resp.StatusCode, view)
	}

	// 2. Reject bad URL scheme
	badResp := doReq(http.MethodPut, "/api/v1/ice/custom", map[string]any{
		"mode": "custom_only",
		"turn_nodes": []map[string]any{{
			"urls":        []string{"http://evil.example.com:3478"},
			"auth_type":   "secret",
			"auth_secret": "user-coturn-secret-1234",
		}},
	})
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for http:// TURN URL, got %d", badResp.StatusCode)
	}

	// 3. Save custom_only with bare host:port shorthand + shared secret
	userSecret := "user-coturn-secret-2026"
	putResp := doReq(http.MethodPut, "/api/v1/ice/custom", map[string]any{
		"mode": "custom_only",
		"turn_nodes": []map[string]any{{
			"host":        "203.0.113.50:3478",
			"label":       "My HK 200M",
			"max_kbps":    160000,
			"auth_type":   "secret",
			"auth_secret": userSecret,
		}},
	})
	rawPut, _ := io.ReadAll(putResp.Body)
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/v1/ice/custom failed (%d): %s", putResp.StatusCode, rawPut)
	}
	if strings.Contains(string(rawPut), userSecret) {
		t.Fatalf("PUT response must never leak plaintext auth_secret: %s", rawPut)
	}
	if err := json.Unmarshal(rawPut, &view); err != nil {
		t.Fatal(err)
	}
	if view.Mode != store.CustomICEModeCustomOnly || len(view.TurnNodes) != 1 || !view.TurnNodes[0].HasSecret || len(view.TurnNodes[0].URLs) != 2 {
		t.Fatalf("unexpected custom ICE view: %+v", view)
	}

	// 4. GET /api/v1/ice returns ONLY user's custom TURN + auto-derived STUN + HMAC minted with userSecret
	iceResp := doReq(http.MethodGet, "/api/v1/ice", nil)
	var ice customTestICEResp
	if err := json.NewDecoder(iceResp.Body).Decode(&ice); err != nil {
		t.Fatal(err)
	}
	iceResp.Body.Close()
	if len(ice.TurnNodes) != 1 || ice.TurnNodes[0].Host != "203.0.113.50" || !ice.TurnNodes[0].Custom || ice.TurnNodes[0].MaxKbps != 160000 {
		t.Fatalf("unexpected custom_only ICE nodes: %+v", ice.TurnNodes)
	}
	if !verifyHMACPass(userSecret, ice.Username, ice.Credential) {
		t.Fatalf("top-level HMAC credential did not match userSecret")
	}
	if !verifyHMACPass(userSecret, ice.TurnNodes[0].Username, ice.TurnNodes[0].Credential) {
		t.Fatalf("node[0] HMAC credential did not match userSecret")
	}
	hasDerivedSTUN := false
	for _, u := range ice.URLs {
		if u == "stun:203.0.113.50:3478" {
			hasDerivedSTUN = true
		}
		if strings.Contains(u, "43.139.148.5") {
			t.Fatalf("custom_only mode must not include server default URL %q", u)
		}
	}
	if !hasDerivedSTUN {
		t.Fatalf("expected auto-derived stun:203.0.113.50:3478 in %v", ice.URLs)
	}

	// 5. Switch to merge mode & update label WITHOUT resending auth_secret (secret must be preserved!) + add static node
	mergeResp := doReq(http.MethodPut, "/api/v1/ice/custom", map[string]any{
		"mode":      "merge",
		"stun_urls": []string{"203.0.113.50:3478"},
		"turn_nodes": []map[string]any{
			{
				"host":      "203.0.113.50",
				"label":     "My HK 200M Renamed",
				"max_kbps":  160000,
				"auth_type": "secret",
			},
			{
				"urls":      []string{"turn:203.0.113.60:3478?transport=udp"},
				"label":     "Static Relay",
				"max_kbps":  20000,
				"auth_type": "static",
				"username":  "static-user",
				"password":  "static-pass-99",
			},
		},
	})
	rawMerge, _ := io.ReadAll(mergeResp.Body)
	mergeResp.Body.Close()
	if mergeResp.StatusCode != http.StatusOK {
		t.Fatalf("merge PUT failed (%d): %s", mergeResp.StatusCode, rawMerge)
	}
	if strings.Contains(string(rawMerge), "static-pass-99") {
		t.Fatal("PUT response leaked static password")
	}

	iceResp2 := doReq(http.MethodGet, "/api/v1/ice", nil)
	var ice2 customTestICEResp
	if err := json.NewDecoder(iceResp2.Body).Decode(&ice2); err != nil {
		t.Fatal(err)
	}
	iceResp2.Body.Close()
	if len(ice2.TurnNodes) != 3 {
		t.Fatalf("merge mode want 3 turn_nodes (2 custom + 1 official), got %d: %+v", len(ice2.TurnNodes), ice2.TurnNodes)
	}
	if !ice2.TurnNodes[0].Custom || ice2.TurnNodes[0].Host != "203.0.113.50" || !verifyHMACPass(userSecret, ice2.TurnNodes[0].Username, ice2.TurnNodes[0].Credential) {
		t.Fatalf("node[0] failed preserved-secret verification: %+v", ice2.TurnNodes[0])
	}
	if !ice2.TurnNodes[1].Custom || ice2.TurnNodes[1].Username != "static-user" || ice2.TurnNodes[1].Credential != "static-pass-99" {
		t.Fatalf("node[1] failed static credentials: %+v", ice2.TurnNodes[1])
	}
	if ice2.TurnNodes[2].Custom || ice2.TurnNodes[2].Host != "43.139.148.5" || !verifyHMACPass(cfg.TURNSecret, ice2.TurnNodes[2].Username, ice2.TurnNodes[2].Credential) {
		t.Fatalf("node[2] official node failed server-secret verification: %+v", ice2.TurnNodes[2])
	}

	// 6. DELETE resets back to server defaults
	delResp := doReq(http.MethodDelete, "/api/v1/ice/custom", nil)
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/v1/ice/custom status = %d", delResp.StatusCode)
	}
	iceResp3 := doReq(http.MethodGet, "/api/v1/ice", nil)
	var ice3 customTestICEResp
	if err := json.NewDecoder(iceResp3.Body).Decode(&ice3); err != nil {
		t.Fatal(err)
	}
	iceResp3.Body.Close()
	if len(ice3.TurnNodes) != 1 || ice3.TurnNodes[0].Host != "43.139.148.5" || ice3.TurnNodes[0].Custom {
		t.Fatalf("expected server default after delete, got %+v", ice3.TurnNodes)
	}
}

type customTestICEResp = iceResponse
