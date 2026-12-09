package client

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// GrantRequestStatus describes the state of a bidirectional external-device add request.
type GrantRequestStatus struct {
	RequestID        string  `json:"request_id"`
	Status           string  `json:"status"` // pending, approved, denied, expired
	TargetDeviceID   string  `json:"target_device_id"`
	TargetName       string  `json:"target_name,omitempty"`
	TargetDeviceCode string  `json:"target_device_code,omitempty"`
	GrantMode        string  `json:"grant_mode,omitempty"`
	GrantID          string  `json:"grant_id,omitempty"`
	Reason           string  `json:"reason,omitempty"`
	ExpiresAt        int64   `json:"expires_at"`
	Device           *Device `json:"device,omitempty"`
}

// DeviceGrantInfo describes an external controller authorized to access a host device.
type DeviceGrantInfo struct {
	ID               string `json:"id"`
	ControllerUserID string `json:"controller_user_id"`
	ControllerEmail  string `json:"controller_email"`
	TargetDeviceID   string `json:"target_device_id"`
	TargetName       string `json:"target_name,omitempty"`
	GrantMode        string `json:"grant_mode"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

func (d Device) IsExternal() bool {
	return strings.EqualFold(strings.TrimSpace(d.AccessScope), "external")
}

func (d Device) IsTrustedExternal() bool {
	return d.IsExternal() && strings.EqualFold(strings.TrimSpace(d.GrantMode), "trusted")
}

// AddExternalDevice adds an external host by its 9-digit permanent device code (Plan B).
func (c *Client) AddExternalDevice(ctx context.Context, code, alias string) (Device, error) {
	var out Device
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/devices/external", c.AccessToken(), map[string]string{
		"code":  strings.TrimSpace(code),
		"alias": strings.TrimSpace(alias),
	}, &out)
	return out, err
}

// RequestDeviceGrant asks an online host to approve long-term access (Plan A).
func (c *Client) RequestDeviceGrant(ctx context.Context, targetDeviceID, code, guestToken, note string) (GrantRequestStatus, error) {
	var out GrantRequestStatus
	err := c.doJSON(ctx, http.MethodPost, "/api/v1/grants/request", c.AccessToken(), map[string]string{
		"target_device_id": strings.TrimSpace(targetDeviceID),
		"code":             strings.TrimSpace(code),
		"guest_token":      strings.TrimSpace(guestToken),
		"note":             strings.TrimSpace(note),
	}, &out)
	return out, err
}

// PollDeviceGrantRequest checks the outcome of a pending grant request.
func (c *Client) PollDeviceGrantRequest(ctx context.Context, requestID string) (GrantRequestStatus, error) {
	var out GrantRequestStatus
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/grants/request/"+url.PathEscape(strings.TrimSpace(requestID)), c.AccessToken(), nil, &out)
	return out, err
}

// ListIncomingGrants lists external controllers granted access to the signed-in user's hosts.
func (c *Client) ListIncomingGrants(ctx context.Context, deviceID string) ([]DeviceGrantInfo, error) {
	path := "/api/v1/grants/incoming"
	if strings.TrimSpace(deviceID) != "" {
		path += "?device_id=" + url.QueryEscape(strings.TrimSpace(deviceID))
	}
	var resp struct {
		Grants []DeviceGrantInfo `json:"grants"`
	}
	err := c.doJSON(ctx, http.MethodGet, path, c.AccessToken(), nil, &resp)
	return resp.Grants, err
}

// ListShareIncomingGrants lists external controllers granted access to an anonymous share host.
func (c *Client) ListShareIncomingGrants(ctx context.Context) ([]DeviceGrantInfo, error) {
	var resp struct {
		Grants []DeviceGrantInfo `json:"grants"`
	}
	err := c.doJSON(ctx, http.MethodGet, "/api/v1/share/grants", c.AccessToken(), nil, &resp)
	return resp.Grants, err
}

// RevokeGrant revokes an external grant (by either the host owner or the controller).
func (c *Client) RevokeGrant(ctx context.Context, grantID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/grants/"+url.PathEscape(strings.TrimSpace(grantID)), c.AccessToken(), nil, nil)
}

// RevokeShareGrant revokes an external grant on an anonymous share host.
func (c *Client) RevokeShareGrant(ctx context.Context, grantID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v1/share/grants/"+url.PathEscape(strings.TrimSpace(grantID)), c.AccessToken(), nil, nil)
}
