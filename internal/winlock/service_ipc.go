package winlock

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	// ServiceControlPipeName is the LocalSystem-only Windows Named Pipe hosted
	// by DeskPeerService (Session 0) so the Session 1 LocalSystem agent can
	// delegate Session-0-only operations (SendSAS, LockSession) to the real SCM
	// service process.
	ServiceControlPipeName = `\\.\pipe\DeskPeerServiceControl`

	// ServiceControlPipeSDDL restricts the control pipe strictly to LocalSystem
	// (NT AUTHORITY\SYSTEM), preventing standard users or administrators from
	// invoking privileged service actions directly.
	ServiceControlPipeSDDL = "D:P(A;;GA;;;SY)"

	ServiceActionSendSAS     = "send_sas"
	ServiceActionLockSession = "lock_session"
)

type ServiceControlRequest struct {
	Action string `json:"action"`
}

type ServiceControlResponse struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Detail string `json:"detail,omitempty"`
}

func ParseServiceControlRequest(raw []byte) (ServiceControlRequest, error) {
	var req ServiceControlRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return ServiceControlRequest{}, errors.New("invalid service control request JSON")
	}
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	switch req.Action {
	case ServiceActionSendSAS, ServiceActionLockSession:
		return req, nil
	default:
		return ServiceControlRequest{}, errors.New("unsupported service control action")
	}
}

func EncodeServiceControlRequest(action string) ([]byte, error) {
	req, err := ParseServiceControlRequest([]byte(`{"action":"` + strings.TrimSpace(action) + `"}`))
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func EncodeServiceControlResponse(resp ServiceControlResponse) []byte {
	data, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"ok":false,"error":"marshal response failed"}` + "\n")
	}
	return append(data, '\n')
}
