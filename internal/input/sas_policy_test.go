package input

import (
	"errors"
	"testing"
)

func TestSASStrategyOnlySendsAsLocalSystem(t *testing.T) {
	cases := []struct {
		name     string
		elevated bool
		isSystem bool
		want     sasAction
		wantErr  bool
	}{
		{name: "standard user", elevated: false, isSystem: false, want: sasActionRefuse, wantErr: true},
		{name: "elevated administrator", elevated: true, isSystem: false, want: sasActionRefuse, wantErr: true},
		{name: "local system service agent", elevated: true, isSystem: true, want: sasActionSendAsService},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sasStrategy(tc.elevated, tc.isSystem)
			if got != tc.want {
				t.Fatalf("sasStrategy(%v,%v) action = %v, want %v", tc.elevated, tc.isSystem, got, tc.want)
			}
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected an error so the controller is told why Ctrl+Alt+Del was not delivered")
			}
			for _, target := range []error{ErrSASRequiresService, ErrSecureDesktopBlocked, ErrPrivilegeBlocked} {
				if !errors.Is(err, target) {
					t.Fatalf("error %v does not wrap %v", err, target)
				}
			}
		})
	}
}

func TestSoftwareSASNextValueEnablesServicesBit(t *testing.T) {
	cases := []struct {
		name       string
		current    uint32
		exists     bool
		wantNext   uint32
		wantWrite  bool
	}{
		{name: "missing", current: 0, exists: false, wantNext: 3, wantWrite: true},
		{name: "disabled", current: 0, exists: true, wantNext: 3, wantWrite: true},
		{name: "ease of access only", current: 2, exists: true, wantNext: 3, wantWrite: true},
		{name: "services only", current: 1, exists: true, wantNext: 1, wantWrite: false},
		{name: "services and apps", current: 3, exists: true, wantNext: 3, wantWrite: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, needsWrite := softwareSASNextValue(tc.current, tc.exists)
			if next != tc.wantNext || needsWrite != tc.wantWrite {
				t.Fatalf("softwareSASNextValue(%d, %v) = (%d, %v), want (%d, %v)", tc.current, tc.exists, next, needsWrite, tc.wantNext, tc.wantWrite)
			}
		})
	}
}

func TestDesktopAccessDeniedErrorRequiresLocalSystem(t *testing.T) {
	if err := desktopAccessDeniedError(false); !errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("desktopAccessDeniedError(false) = %v, want ErrSecureDesktopBlocked", err)
	}
	if err := desktopAccessDeniedError(true); !errors.Is(err, ErrPrivilegeBlocked) || errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("desktopAccessDeniedError(true) = %v, want ErrPrivilegeBlocked (not secure desktop)", err)
	}
}
