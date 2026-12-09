package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestPersistentShareDeviceCodeAndExternalGrantsFlow(t *testing.T) {
	env := newTestEnv(t)

	// 1. Anonymous host registers without an account and gets a permanent 9-digit device_code.
	status, body := env.request(http.MethodPost, "/api/v1/share/register", "", map[string]string{
		"name":       "Parents-Win11",
		"platform":   "windows",
		"public_key": "anon-host-pub-key-1",
	})
	if status != http.StatusCreated {
		t.Fatalf("share register status=%d body=%s", status, string(body))
	}
	var reg1 shareRegistration
	if err := json.Unmarshal(body, &reg1); err != nil {
		t.Fatalf("decode reg1: %v", err)
	}
	if len(reg1.DeviceCode) != 9 || reg1.Target.DeviceCode != reg1.DeviceCode {
		t.Fatalf("expected permanent 9-digit share device_code, got reg1=%+v", reg1)
	}

	// Re-registering with the saved token + same public_key reuses the exact device_id & 9-digit device_code.
	status, body = env.request(http.MethodPost, "/api/v1/share/register", "", map[string]string{
		"name":       "Parents-Win11-Renamed",
		"platform":   "windows",
		"public_key": "anon-host-pub-key-1",
		"device_id":  reg1.DeviceID,
		"token":      reg1.Token,
	})
	if status != http.StatusOK {
		t.Fatalf("share resume register status=%d body=%s", status, string(body))
	}
	var reg2 shareRegistration
	if err := json.Unmarshal(body, &reg2); err != nil {
		t.Fatalf("decode reg2: %v", err)
	}
	if reg2.DeviceID != reg1.DeviceID || reg2.DeviceCode != reg1.DeviceCode {
		t.Fatalf("expected resumed share device (%s/%s), got (%s/%s)", reg1.DeviceID, reg1.DeviceCode, reg2.DeviceID, reg2.DeviceCode)
	}

	// Joining via the anonymous host's permanent 9-digit device_code works even without an active 10-min code.
	status, body = env.request(http.MethodPost, "/api/v1/guest/join", "", map[string]string{
		"code": reg1.DeviceCode,
	})
	if status != http.StatusOK {
		t.Fatalf("guest join by persistent share code status=%d body=%s", status, string(body))
	}
	var joined guestJoinResult
	if err := json.Unmarshal(body, &joined); err != nil {
		t.Fatalf("decode guest join: %v", err)
	}
	if joined.Target.ID != reg1.DeviceID || !joined.AllowUnattended {
		t.Fatalf("unexpected guest join result: %+v", joined)
	}

	// Connect anonymous share host WS.
	shareConn := dialShareWS(t, env.http.URL, reg1.Token)
	defer shareConn.Close(websocket.StatusNormalClosure, "bye")
	writeEnvelope(t, shareConn, protocol.TypeClientHello, "", reg1.DeviceID, "", protocol.ClientHelloPayload{
		Platform: "windows", DeviceName: "Parents-Win11-Renamed",
	})
	writeEnvelope(t, shareConn, protocol.TypePing, "", reg1.DeviceID, "", nil)
	readUntilType(t, shareConn, protocol.TypePong, 5*time.Second)

	// 2. Signed-in controller user A adds anonymous host via Plan B (9-digit fixed code).
	status, body = env.request(http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email": "alice@example.com", "password": "strong-pass-1",
	})
	if status != http.StatusCreated {
		t.Fatalf("register alice status=%d body=%s", status, string(body))
	}
	var authResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &authResp); err != nil {
		t.Fatalf("decode authResp: %v", err)
	}
	tokenA := authResp.AccessToken

	status, body = env.request(http.MethodPost, "/api/v1/devices", tokenA, map[string]string{
		"name": "Alice-Mac", "platform": "darwin", "public_key": "alice-ctrl-pub", "role": "controller",
	})
	if status != http.StatusCreated {
		t.Fatalf("create alice controller status=%d body=%s", status, string(body))
	}
	var ctrlA deviceJSON
	if err := json.Unmarshal(body, &ctrlA); err != nil {
		t.Fatalf("decode ctrlA: %v", err)
	}

	status, body = env.request(http.MethodPost, "/api/v1/devices/external", tokenA, map[string]string{
		"code":  reg1.DeviceCode,
		"alias": "爸妈电脑",
	})
	if status != http.StatusCreated {
		t.Fatalf("add external device status=%d body=%s", status, string(body))
	}
	var extDev deviceJSON
	if err := json.Unmarshal(body, &extDev); err != nil {
		t.Fatalf("decode extDev: %v", err)
	}
	if extDev.ID != reg1.DeviceID || extDev.Name != "爸妈电脑" || extDev.AccessScope != protocol.AccessScopeExternal || extDev.GrantMode != protocol.GrantModeApproval || !extDev.Online {
		t.Fatalf("unexpected external device JSON: %+v", extDev)
	}

	// Verify GET /api/v1/devices lists the external device alongside owned devices.
	status, body = env.request(http.MethodGet, "/api/v1/devices", tokenA, nil)
	if status != http.StatusOK {
		t.Fatalf("list devices status=%d body=%s", status, string(body))
	}
	var listResp struct {
		Devices []deviceJSON `json:"devices"`
	}
	if err := json.Unmarshal(body, &listResp); err != nil {
		t.Fatalf("decode list devices: %v", err)
	}
	foundExt := false
	for _, d := range listResp.Devices {
		if d.ID == reg1.DeviceID && d.AccessScope == protocol.AccessScopeExternal && d.Name == "爸妈电脑" {
			foundExt = true
		}
	}
	if !foundExt {
		t.Fatalf("expected external device in GET /api/v1/devices, got %+v", listResp.Devices)
	}

	// Connect Alice's controller WS.
	aliceConn := dialWS(t, env.http.URL, tokenA)
	defer aliceConn.Close(websocket.StatusNormalClosure, "bye")
	writeEnvelope(t, aliceConn, protocol.TypeClientHello, "", ctrlA.ID, "", protocol.ClientHelloPayload{
		Platform: "darwin", DeviceName: "Alice-Mac",
	})
	writeEnvelope(t, aliceConn, protocol.TypePing, "", ctrlA.ID, "", nil)
	readUntilType(t, aliceConn, protocol.TypePong, 5*time.Second)

	// Before host approves "trusted", SessionModeTrusted MUST be rejected!
	writeEnvelope(t, aliceConn, protocol.TypeSessionRequest, "sess-ext-deny-trusted", ctrlA.ID, reg1.DeviceID, protocol.SessionRequestPayload{
		Mode: protocol.SessionModeTrusted,
	})
	readUntilType(t, aliceConn, protocol.TypeError, 5*time.Second)

	// 3. Plan A: Alice requests permanent trusted access using the active guest token; anonymous host approves as "trusted".
	status, body = env.request(http.MethodPost, "/api/v1/grants/request", tokenA, map[string]string{
		"target_device_id": reg1.DeviceID,
		"guest_token":      joined.Token,
		"note":             "以后方便随时帮你修电脑",
	})
	if status != http.StatusAccepted {
		t.Fatalf("create grant request status=%d body=%s", status, string(body))
	}
	var gReq grantRequestStatusJSON
	if err := json.Unmarshal(body, &gReq); err != nil {
		t.Fatalf("decode grant request: %v", err)
	}

	// Host receives grant.request on WS.
	incomingGrant := readUntilType(t, shareConn, protocol.TypeGrantRequest, 5*time.Second)
	var grPayload protocol.GrantRequestPayload
	if err := incomingGrant.DecodePayload(&grPayload); err != nil {
		t.Fatalf("decode grant request payload: %v", err)
	}
	if grPayload.RequestID != gReq.RequestID || grPayload.ControllerEmail != "alice@example.com" {
		t.Fatalf("unexpected grant request payload: %+v", grPayload)
	}

	// Host approves with GrantModeTrusted.
	writeEnvelope(t, shareConn, protocol.TypeGrantDecision, "", reg1.DeviceID, "", protocol.GrantDecisionPayload{
		RequestID: gReq.RequestID,
		Allowed:   true,
		GrantMode: protocol.GrantModeTrusted,
	})

	// Alice receives grant.result on WS.
	resultEnv := readUntilType(t, aliceConn, protocol.TypeGrantResult, 5*time.Second)
	var gRes protocol.GrantResultPayload
	if err := resultEnv.DecodePayload(&gRes); err != nil {
		t.Fatalf("decode grant result: %v", err)
	}
	if !gRes.Allowed || gRes.GrantMode != protocol.GrantModeTrusted || gRes.GrantID == "" {
		t.Fatalf("unexpected grant result payload: %+v", gRes)
	}

	// Now Alice CAN send SessionModeTrusted to the anonymous share host, and server stamps external_grant=true + controller_user_id!
	writeEnvelope(t, aliceConn, protocol.TypeSessionRequest, "sess-ext-trusted-ok", ctrlA.ID, reg1.DeviceID, protocol.SessionRequestPayload{
		Mode: protocol.SessionModeTrusted,
	})
	forwarded := readUntilType(t, shareConn, protocol.TypeSessionRequest, 5*time.Second)
	if forwarded.SessionID != "sess-ext-trusted-ok" {
		t.Fatalf("expected forwarded trusted session request, got %+v", forwarded)
	}
	var fwdPayload protocol.SessionRequestPayload
	if err := forwarded.DecodePayload(&fwdPayload); err != nil {
		t.Fatalf("decode forwarded session payload: %v", err)
	}
	if !fwdPayload.ExternalGrant || fwdPayload.ControllerUserID == "" || fwdPayload.ControllerEmail != "alice@example.com" {
		t.Fatalf("expected server-stamped external_grant & controller_user_id, got %+v", fwdPayload)
	}

	// 4. Anonymous host lists & revokes the grant -> Alice can no longer connect.
	status, body = env.request(http.MethodGet, "/api/v1/share/grants", reg1.Token, nil)
	if status != http.StatusOK {
		t.Fatalf("list share grants status=%d body=%s", status, string(body))
	}
	var shareGrants struct {
		Grants []deviceGrantJSON `json:"grants"`
	}
	if err := json.Unmarshal(body, &shareGrants); err != nil {
		t.Fatalf("decode share grants: %v", err)
	}
	if len(shareGrants.Grants) != 1 || shareGrants.Grants[0].ID != gRes.GrantID {
		t.Fatalf("unexpected share grants list: %+v", shareGrants.Grants)
	}

	status, body = env.request(http.MethodDelete, "/api/v1/share/grants/"+gRes.GrantID, reg1.Token, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke share grant status=%d body=%s", status, string(body))
	}

	writeEnvelope(t, aliceConn, protocol.TypeSessionRequest, "sess-after-revoke", ctrlA.ID, reg1.DeviceID, protocol.SessionRequestPayload{
		Mode: protocol.SessionModeAttended,
	})
	readUntilType(t, aliceConn, protocol.TypeError, 5*time.Second)
}
