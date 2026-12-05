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
