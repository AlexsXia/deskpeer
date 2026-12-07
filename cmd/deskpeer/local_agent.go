package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
	"syngnat.top/deskpeer/internal/identity"
)

const errSelfControlMsg = "Cannot remotely control this computer from itself."

type localAgentState struct {
	Configured      bool
	Registered      bool
	Managed         bool
	DeviceID        string
	PublicKey       string
	ExtraDeviceIDs  []string
	ExtraPublicKeys []string
	Email           string
	IdentityPath    string
}

func (s localAgentState) accountMatches(email string) bool {
	if !s.Registered || s.DeviceID == "" {
		return false
	}
	agentEmail := strings.ToLower(strings.TrimSpace(s.Email))
	userEmail := strings.ToLower(strings.TrimSpace(email))
	return agentEmail == "" || agentEmail == userEmail
}

func (s localAgentState) matchesDeviceID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if strings.TrimSpace(s.DeviceID) == id {
		return true
	}
	return slices.Contains(s.ExtraDeviceIDs, id)
}

func (s localAgentState) matchesPublicKey(pub string) bool {
	pub = strings.TrimSpace(pub)
	if pub == "" {
		return false
	}
	if strings.TrimSpace(s.PublicKey) == pub {
		return true
	}
	return slices.Contains(s.ExtraPublicKeys, pub)
}

func (s localAgentState) sameIdentityData(other localAgentState) bool {
	return s.Registered == other.Registered &&
		s.DeviceID == other.DeviceID &&
		s.PublicKey == other.PublicKey &&
		slices.Equal(s.ExtraDeviceIDs, other.ExtraDeviceIDs) &&
		slices.Equal(s.ExtraPublicKeys, other.ExtraPublicKeys)
}

func appendUniqueNonEmpty(dst []string, val string) []string {
	val = strings.TrimSpace(val)
	if val == "" || slices.Contains(dst, val) {
		return dst
	}
	return append(dst, val)
}

func localAgentExtraIdentityPaths(primaryPath string) []string {
	var paths []string
	cleanPrimary := filepath.Clean(primaryPath)
	seen := map[string]bool{cleanPrimary: true}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if seen[clean] {
			return
		}
		seen[clean] = true
		paths = append(paths, clean)
	}

	if dir := filepath.Dir(cleanPrimary); dir != "" && dir != "." {
		if !strings.EqualFold(filepath.Base(cleanPrimary), "agent-identity.json") {
			add(filepath.Join(dir, "agent-identity.json"))
		}
	}
	for _, p := range serviceAgentIdentityPaths() {
		add(p)
	}
	return paths
}

func localAgentIdentityFingerprint() string {
	primary := managedAgentIdentityPath()
	candidates := append([]string{primary}, localAgentExtraIdentityPaths(primary)...)
	var b strings.Builder
	for _, p := range candidates {
		info, err := os.Stat(p)
		if err != nil {
			b.WriteString(p)
			b.WriteString(":missing;")
			continue
		}
		fmt.Fprintf(&b, "%s:%d:%d;", p, info.ModTime().UnixNano(), info.Size())
	}
	return b.String()
}

func (a *app) refreshLocalAgentState() {
	loaded := loadLocalAgentState(a.user.Email)
	a.localAgent = mergeLocalAgentState(a.localAgent, loaded)
}

func mergeLocalAgentState(prev, next localAgentState) localAgentState {
	if !next.Registered && next.PublicKey == "" && len(next.ExtraDeviceIDs) == 0 && len(next.ExtraPublicKeys) == 0 {
		if prev.accountMatches(next.Email) {
			next.Registered = prev.Registered
			next.DeviceID = prev.DeviceID
			next.PublicKey = prev.PublicKey
			next.ExtraDeviceIDs = append([]string(nil), prev.ExtraDeviceIDs...)
			next.ExtraPublicKeys = append([]string(nil), prev.ExtraPublicKeys...)
		}
	}
	return next
}

func loadLocalAgentState(email string) localAgentState {
	identityPath := managedAgentIdentityPath()
	state := localAgentState{
		Configured:   true,
		Managed:      true,
		Email:        strings.TrimSpace(email),
		IdentityPath: identityPath,
	}
	if id, err := identity.Load(identityPath); err == nil {
		state.Registered = strings.TrimSpace(id.DeviceID) != ""
		state.DeviceID = strings.TrimSpace(id.DeviceID)
		if pub, pubErr := id.PublicBundle(); pubErr == nil {
			state.PublicKey = strings.TrimSpace(pub)
		}
	}
	for _, extraPath := range localAgentExtraIdentityPaths(identityPath) {
		id, err := identity.Load(extraPath)
		if err != nil {
			continue
		}
		devID := strings.TrimSpace(id.DeviceID)
		if devID != "" {
			if state.DeviceID == "" {
				state.DeviceID = devID
				state.Registered = true
			} else if devID != state.DeviceID {
				state.ExtraDeviceIDs = appendUniqueNonEmpty(state.ExtraDeviceIDs, devID)
			}
		}
		if pub, pubErr := id.PublicBundle(); pubErr == nil {
			pub = strings.TrimSpace(pub)
			if pub != "" {
				if state.PublicKey == "" {
					state.PublicKey = pub
				} else if pub != state.PublicKey {
					state.ExtraPublicKeys = appendUniqueNonEmpty(state.ExtraPublicKeys, pub)
				}
			}
		}
	}
	return state
}

func liveLocalGuestTargetID(userID string, state guestcode.State) string {
	if strings.TrimSpace(userID) == "" {
		return ""
	}
	tid := strings.TrimSpace(state.TargetID)
	if tid == "" || strings.HasPrefix(strings.ToLower(tid), "share-") {
		return ""
	}
	return tid
}

func (a *app) localDeviceID() string {
	liveID := liveLocalGuestTargetID(a.user.ID, a.guestShare)
	if a.localAgent.accountMatches(a.user.Email) {
		if liveID != "" && liveID != a.localAgent.DeviceID && !deviceIDIn(a.devices, a.localAgent.DeviceID) && deviceIDIn(a.devices, liveID) {
			return liveID
		}
		return a.localAgent.DeviceID
	}
	return liveID
}

func (a *app) isLocalDeviceID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if localID := a.localDeviceID(); localID != "" && id == localID {
		return true
	}
	if liveID := liveLocalGuestTargetID(a.user.ID, a.guestShare); liveID != "" && id == liveID {
		return true
	}
	if ctrlID := strings.TrimSpace(a.currentIdentityDeviceID()); ctrlID != "" && id == ctrlID {
		return true
	}
	if a.localAgent.accountMatches(a.user.Email) && a.localAgent.matchesDeviceID(id) {
		return true
	}
	return false
}

func (a *app) isLocalDevice(d client.Device) bool {
	if a.isLocalDeviceID(d.ID) {
		return true
	}
	if a.localAgent.matchesPublicKey(d.PublicKey) {
		return true
	}
	if liveID := liveLocalGuestTargetID(a.user.ID, a.guestShare); liveID != "" {
		if localCode := guestCodeDigits(a.guestShare.DeviceCode); len(localCode) == 9 && guestCodeDigits(d.DeviceCode) == localCode {
			return true
		}
	}
	return false
}

func (a *app) isLocalRemoteCode(code string) bool {
	digits := guestCodeDigits(code)
	if len(digits) != 9 {
		return false
	}
	if a.guestShare.Code != "" && !a.guestShare.Expired(time.Now()) && guestCodeDigits(a.guestShare.Code) == digits {
		return true
	}
	if fixed := a.localFixedDeviceCode(); fixed != "" && fixed == digits {
		return true
	}
	return false
}

func (a *app) ensureNonLocalSelection() {
	visible := a.visibleDevices()
	if !deviceIDIn(visible, a.selected) || a.isLocalDeviceID(a.selected) {
		a.selected = a.preferredDeviceID(visible)
		return
	}
	for _, d := range visible {
		if d.ID == a.selected && a.isLocalDevice(d) {
			a.selected = a.preferredDeviceID(visible)
			return
		}
	}
}

func (a *app) canConnectTarget(device client.Device) bool {
	if isWoLRelayDevice(device) {
		a.showToast(tr("Wake-on-LAN gateways cannot be remote-controlled"), badgeNeutral)
		return false
	}
	if !isRemoteControllableDevice(device) {
		a.showToast(tr("Phone / tablet remote control is not supported yet"), badgeNeutral)
		return false
	}
	if a.isLocalDevice(device) {
		msg := tr(errSelfControlMsg)
		a.err = msg
		a.showToast(msg, badgeAccent)
		return false
	}
	return true
}
