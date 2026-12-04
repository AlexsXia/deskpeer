package main

import (
	"strings"
	"testing"
)

func TestBuildSharedServiceDirAndFileSDDL(t *testing.T) {
	dirSDDL := buildSharedServiceDirSDDL(
		"",
		"invalid-sid",
		"S-1-1-0",
		"S-1-5",
		"S-1-5-11",
		"S-1-5-21-100",
		" S-1-5-21-100-200-300-1001 ",
		"S-1-5-21-100-200-300-1001",
		"S-1-12-1-10-20-30-40",
		"S-1-5-21-100-(bad)",
	)
	wantDir := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICIIO;0x001301bf;;;CO)(A;NP;0x001201bf;;;S-1-5-21-100-200-300-1001)(A;NP;0x001201bf;;;S-1-12-1-10-20-30-40)"
	if dirSDDL != wantDir {
		t.Fatalf("buildSharedServiceDirSDDL = %q, want %q", dirSDDL, wantDir)
	}
	if strings.Contains(dirSDDL, "OICI;FA;;;S-1-5-21-") {
		t.Fatalf("dir SDDL must not grant inherited FA to user SIDs: %q", dirSDDL)
	}

	fileSDDL := buildSharedServiceFileSDDL(
		"S-1-1-0",
		"S-1-5-21-100-200-300-1001",
		"S-1-5-21-100-200-300-1001",
		"S-1-12-1-10-20-30-40",
	)
	wantFile := "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x001301bf;;;S-1-5-21-100-200-300-1001)(A;;0x001301bf;;;S-1-12-1-10-20-30-40)"
	if fileSDDL != wantFile {
		t.Fatalf("buildSharedServiceFileSDDL = %q, want %q", fileSDDL, wantFile)
	}

	if priv := buildPrivateServiceLogSDDL(); priv != "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)" {
		t.Fatalf("buildPrivateServiceLogSDDL = %q", priv)
	}
}

func TestIsValidSIDStringTightened(t *testing.T) {
	valid := []string{
		"S-1-5-21-1-2-3-1001",
		"S-1-5-21-3623811015-3361044348-30300820-1013",
		"S-1-12-1-100-200-300-400",
	}
	for _, sid := range valid {
		if !isValidSIDString(sid) {
			t.Errorf("isValidSIDString(%q) = false, want true", sid)
		}
	}

	invalid := []string{
		"",
		"S-1-1-0",        // Everyone
		"S-1-5",          // incomplete
		"S-1-5-11",       // Authenticated Users
		"S-1-5-18",       // LocalSystem
		"S-1-5-32-545",   // Builtin Users
		"S-1-5-21-",      // empty sub-authorities
		"S-1-5-21-100",   // fewer than 2 parts after prefix
		"S-1-12-1-100",   // fewer than 2 parts after prefix
		"S-1-5-21-1--2",  // empty segment
		"S-1-5-21-1-abc", // non-digit
		"S-1-5-21-1-99999999999", // uint32 overflow
	}
	for _, sid := range invalid {
		if isValidSIDString(sid) {
			t.Errorf("isValidSIDString(%q) = true, want false", sid)
		}
	}
}

func TestResolveServiceDataOwnerSIDPreventsCrossUserUnion(t *testing.T) {
	owner := "S-1-5-21-100-200-300-1001"
	other := "S-1-5-21-100-200-300-1002"
	if got := resolveServiceDataOwnerSID(owner, other); got != owner {
		t.Fatalf("resolveServiceDataOwnerSID(owner, other) = %q, want %q", got, owner)
	}
	if got := resolveServiceDataOwnerSID("", other); got != other {
		t.Fatalf("resolveServiceDataOwnerSID(\"\", other) = %q, want %q", got, other)
	}
	if got := resolveServiceDataOwnerSID("", ""); got != "" {
		t.Fatalf("resolveServiceDataOwnerSID(\"\", \"\") = %q, want empty", got)
	}
}
