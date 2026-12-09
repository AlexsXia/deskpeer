package hostsession

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ShareDeviceState persists an unauthenticated host's server-issued share
// identity and permanent 9-digit device code across restarts (0600 file).
type ShareDeviceState struct {
	ServerURL  string `json:"server_url"`
	DeviceID   string `json:"device_id"`
	DeviceCode string `json:"device_code"`
	Token      string `json:"token"`
	PublicKey  string `json:"public_key"`
}

func ShareStatePath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_SHARE_STATE_PATH")); path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "share-device.json")
}

func LoadShareState(path string) (ShareDeviceState, error) {
	if strings.TrimSpace(path) == "" {
		path = ShareStatePath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ShareDeviceState{}, err
	}
	var st ShareDeviceState
	if err := json.Unmarshal(data, &st); err != nil {
		return ShareDeviceState{}, err
	}
	return st, nil
}

func SaveShareState(path string, st ShareDeviceState) error {
	if strings.TrimSpace(path) == "" {
		path = ShareStatePath()
	}
	return writeJSONProtected(path, ".share-device-*.tmp", st)
}

// TrustedExternalGrant records a host-approved permanent unattended controller user.
type TrustedExternalGrant struct {
	ControllerUserID string `json:"controller_user_id"`
	ControllerEmail  string `json:"controller_email,omitempty"`
	ApprovedAt       int64  `json:"approved_at"`
}

type trustedExternalGrantsFile struct {
	Grants []TrustedExternalGrant `json:"grants"`
}

func TrustedExternalGrantsPath() string {
	if path := strings.TrimSpace(os.Getenv("DESKPEER_TRUSTED_GRANTS_PATH")); path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "DeskPeer", "trusted-external-grants.json")
}

func LoadTrustedExternalGrants(path string) ([]TrustedExternalGrant, error) {
	if strings.TrimSpace(path) == "" {
		path = TrustedExternalGrantsPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var f trustedExternalGrantsFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f.Grants, nil
}

func SaveTrustedExternalGrants(path string, grants []TrustedExternalGrant) error {
	if strings.TrimSpace(path) == "" {
		path = TrustedExternalGrantsPath()
	}
	return writeJSONProtected(path, ".trusted-grants-*.tmp", trustedExternalGrantsFile{Grants: grants})
}

func UpsertTrustedExternalGrant(path, userID, email string, nowUnix int64) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	grants, _ := LoadTrustedExternalGrants(path)
	updated := false
	for i := range grants {
		if grants[i].ControllerUserID == userID {
			grants[i].ControllerEmail = strings.TrimSpace(email)
			grants[i].ApprovedAt = nowUnix
			updated = true
			break
		}
	}
	if !updated {
		grants = append(grants, TrustedExternalGrant{
			ControllerUserID: userID,
			ControllerEmail:  strings.TrimSpace(email),
			ApprovedAt:       nowUnix,
		})
	}
	return SaveTrustedExternalGrants(path, grants)
}

func RemoveTrustedExternalGrant(path, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	grants, err := LoadTrustedExternalGrants(path)
	if err != nil {
		return err
	}
	out := make([]TrustedExternalGrant, 0, len(grants))
	for _, g := range grants {
		if g.ControllerUserID != userID {
			out = append(out, g)
		}
	}
	return SaveTrustedExternalGrants(path, out)
}

func HasTrustedExternalGrant(path, userID string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	grants, err := LoadTrustedExternalGrants(path)
	if err != nil {
		return false
	}
	for _, g := range grants {
		if g.ControllerUserID == userID {
			return true
		}
	}
	return false
}
