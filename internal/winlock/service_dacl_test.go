package winlock

import (
	"strings"
	"testing"
)

func TestBuildSharedServiceDirAndFileSDDL(t *testing.T) {
	ownerSID := "S-1-5-21-2425944542-3508298950-1147578558-1002"
	entraSID := "S-1-12-1-1234567890-123456789-1234567890-1234567890"

	dirSDDL := BuildSharedServiceDirSDDL(ownerSID, "S-1-1-0", ownerSID, "WD", entraSID)
	wantDir := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICIIO;0x001301bf;;;CO)(A;NP;0x001201bf;;;" + ownerSID + ")(A;NP;0x001201bf;;;" + entraSID + ")"
	if dirSDDL != wantDir {
		t.Fatalf("BuildSharedServiceDirSDDL = %q, want %q", dirSDDL, wantDir)
	}
	if strings.Contains(dirSDDL, "S-1-1-0") || strings.Contains(dirSDDL, "WD") {
		t.Fatalf("dir SDDL must reject broad well-known SIDs: %q", dirSDDL)
	}

	fileSDDL := BuildSharedServiceFileSDDL(ownerSID, "S-1-5", ownerSID)
	wantFile := "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x001301bf;;;" + ownerSID + ")"
	if fileSDDL != wantFile {
		t.Fatalf("BuildSharedServiceFileSDDL = %q, want %q", fileSDDL, wantFile)
	}

	if got := BuildSharedServiceDirSDDL("S-1-1-0", ""); got != BuildPrivateServiceLogSDDL() {
		t.Fatalf("dir SDDL without valid SIDs = %q, want private log SDDL %q", got, BuildPrivateServiceLogSDDL())
	}
	if got := BuildSharedServiceFileSDDL("S-1-1-0", ""); got != "D:P(A;;FA;;;SY)(A;;FA;;;BA)" {
		t.Fatalf("file SDDL without valid SIDs = %q, want base file SDDL", got)
	}
}

func TestResolveServiceDataOwnerSIDPrefersConfiguredOwner(t *testing.T) {
	ownerSID := "S-1-5-21-2425944542-3508298950-1147578558-1002"
	otherConsoleSID := "S-1-5-21-2425944542-3508298950-1147578558-1009"

	if got := ResolveServiceDataOwnerSID(ownerSID, otherConsoleSID); got != ownerSID {
		t.Fatalf("ResolveServiceDataOwnerSID(owner, other) = %q, want configured owner %q", got, ownerSID)
	}
	if got := ResolveServiceDataOwnerSID("  ", otherConsoleSID); got != otherConsoleSID {
		t.Fatalf("ResolveServiceDataOwnerSID('', console) = %q, want fallback console %q", got, otherConsoleSID)
	}
}

func TestIsValidUserSIDString(t *testing.T) {
	cases := []struct {
		sid  string
		want bool
	}{
		{"S-1-5-21-2425944542-3508298950-1147578558-1002", true},
		{"S-1-12-1-111-222-333-444", true},
		{"S-1-1-0", false},
		{"S-1-5-18", false},
		{"S-1-5-21-1000", false},
		{"S-1-5-21-1000-abc", false},
		{"S-1-5-21-1000-4294967296", false},
		{"WD", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsValidUserSIDString(tc.sid); got != tc.want {
			t.Errorf("IsValidUserSIDString(%q) = %v, want %v", tc.sid, got, tc.want)
		}
	}
}
