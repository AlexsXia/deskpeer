package winlock

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	baseServiceLogSDDL  = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	baseServiceFileSDDL = "D:P(A;;FA;;;SY)(A;;FA;;;BA)"

	// sharedServiceDirUserMask grants Read, Write, Append/Create, Traverse, and
	// Synchronize WITHOUT FILE_DELETE_CHILD (0x40), DELETE (0x10000), WRITE_DAC
	// (0x40000), or WRITE_OWNER (0x80000), so a non-elevated owner can create
	// temp files in C:\ProgramData\DeskPeer without deleting service.log or
	// unlock-cred.bin.
	sharedServiceDirUserMask = "0x001201bf"

	// sharedServiceFileUserMask grants Read, Write, Modify, and Delete WITHOUT
	// WRITE_DAC or WRITE_OWNER so the owner can atomically rename/replace
	// service-agent.json, service-session.json, and their own temp files.
	sharedServiceFileUserMask = "0x001301bf"
)

// BuildPrivateServiceLogSDDL returns an SDDL restricting service logs to
// LocalSystem and Administrators so non-elevated users cannot tamper with them.
func BuildPrivateServiceLogSDDL() string {
	return baseServiceLogSDDL
}

// FilterValidUserSIDs returns trimmed, deduplicated user SIDs accepted by
// IsValidUserSIDString.
func FilterValidUserSIDs(sids ...string) []string {
	valid := make([]string, 0, len(sids))
	seen := make(map[string]struct{}, len(sids))
	for _, raw := range sids {
		sid := strings.TrimSpace(raw)
		if !IsValidUserSIDString(sid) {
			continue
		}
		if _, dup := seen[sid]; dup {
			continue
		}
		seen[sid] = struct{}{}
		valid = append(valid, sid)
	}
	return valid
}

// BuildSharedServiceDirSDDL returns a protected directory SDDL granting full
// control to LocalSystem and Administrators, Creator Owner modify/delete on
// newly created files (for atomic temp-file writes), and non-inherited
// read/write/create (without FILE_DELETE_CHILD/DELETE/WRITE_DAC/WRITE_OWNER)
// to each validated user SID.
func BuildSharedServiceDirSDDL(sids ...string) string {
	valid := FilterValidUserSIDs(sids...)
	sddl := baseServiceLogSDDL
	if len(valid) == 0 {
		return sddl
	}
	sddl += fmt.Sprintf("(A;OICIIO;%s;;;CO)", sharedServiceFileUserMask)
	for _, sid := range valid {
		sddl += fmt.Sprintf("(A;NP;%s;;;%s)", sharedServiceDirUserMask, sid)
	}
	return sddl
}

// BuildSharedServiceFileSDDL returns a protected file SDDL granting full
// control to LocalSystem and Administrators and explicit read/write/modify/delete
// (without WRITE_DAC/WRITE_OWNER) to each validated user SID.
func BuildSharedServiceFileSDDL(sids ...string) string {
	valid := FilterValidUserSIDs(sids...)
	sddl := baseServiceFileSDDL
	for _, sid := range valid {
		sddl += fmt.Sprintf("(A;;%s;;;%s)", sharedServiceFileUserMask, sid)
	}
	return sddl
}

// ResolveServiceDataOwnerSID returns the single owner SID permitted to access
// shared service config/session files. When a service owner SID is explicitly
// configured in SCM at install time, it is never unioned with or overridden by
// other console users (preventing cross-user token theft).
func ResolveServiceDataOwnerSID(configuredOwnerSID, activeConsoleSID string) string {
	if owner := strings.TrimSpace(configuredOwnerSID); owner != "" {
		return owner
	}
	return strings.TrimSpace(activeConsoleSID)
}

// IsValidUserSIDString accepts only Windows local/domain user SIDs
// (S-1-5-21-...) and Azure AD / Entra ID user SIDs (S-1-12-1-...) with at least
// two numeric uint32 sub-authorities after the prefix, rejecting broad or
// well-known SIDs such as S-1-1-0 (Everyone) or incomplete SIDs such as S-1-5.
func IsValidUserSIDString(sid string) bool {
	var rest string
	switch {
	case strings.HasPrefix(sid, "S-1-5-21-"):
		rest = strings.TrimPrefix(sid, "S-1-5-21-")
	case strings.HasPrefix(sid, "S-1-12-1-"):
		rest = strings.TrimPrefix(sid, "S-1-12-1-")
	default:
		return false
	}
	parts := strings.Split(rest, "-")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
		if _, err := strconv.ParseUint(p, 10, 32); err != nil {
			return false
		}
	}
	return true
}
