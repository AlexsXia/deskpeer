package main

import (
	"fmt"
	"strings"
)

const baseServiceLogSDDL = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// buildPrivateServiceLogSDDL returns an SDDL restricting service logs to LocalSystem
// and Administrators so non-elevated users cannot tamper with service logs.
func buildPrivateServiceLogSDDL() string {
	return baseServiceLogSDDL
}

// buildSharedServiceSDDL returns an SDDL granting full access to LocalSystem,
// Administrators, and each unique validated user SID so the non-elevated desktop
// app and LocalSystem service can both read and write shared config/session files.
func buildSharedServiceSDDL(sids ...string) string {
	sddl := baseServiceLogSDDL
	seen := make(map[string]struct{}, len(sids))
	for _, raw := range sids {
		sid := strings.TrimSpace(raw)
		if !isValidSIDString(sid) {
			continue
		}
		if _, dup := seen[sid]; dup {
			continue
		}
		seen[sid] = struct{}{}
		sddl += fmt.Sprintf("(A;OICI;FA;;;%s)", sid)
	}
	return sddl
}

func isValidSIDString(sid string) bool {
	if !strings.HasPrefix(sid, "S-1-") || len(sid) <= 4 {
		return false
	}
	sub := sid[4:]
	parts := strings.Split(sub, "-")
	if len(parts) < 1 {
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
	}
	return true
}
