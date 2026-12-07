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

func TestClassifySendInputAccessDeniedAndDesktopSwitchRetry(t *testing.T) {
	// Non-LocalSystem when OpenInputDesktop is denied => lock screen / UAC secure desktop, NOT UIPI.
	if err := classifySendInputAccessDenied(false, true); !errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("classifySendInputAccessDenied(false, true) = %v, want ErrSecureDesktopBlocked", err)
	}
	// Non-LocalSystem when OpenInputDesktop succeeds => elevated foreground window (UIPI).
	if err := classifySendInputAccessDenied(false, false); !errors.Is(err, ErrPrivilegeBlocked) || errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("classifySendInputAccessDenied(false, false) = %v, want ErrPrivilegeBlocked only", err)
	}
	// LocalSystem never maps to "enable DeskPeer System Service".
	if err := classifySendInputAccessDenied(true, true); !errors.Is(err, ErrPrivilegeBlocked) || errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("classifySendInputAccessDenied(true, true) = %v, want ErrPrivilegeBlocked only", err)
	}

	// SetThreadDesktop failure on Winlogon must never be silently swallowed.
	if err := setThreadDesktopFailedError("Winlogon", false, false); !errors.Is(err, ErrSecureDesktopBlocked) {
		t.Fatalf("setThreadDesktopFailedError(Winlogon, false, false) = %v, want ErrSecureDesktopBlocked", err)
	}
	if err := setThreadDesktopFailedError("Winlogon", false, true); !errors.Is(err, ErrPrivilegeBlocked) {
		t.Fatalf("setThreadDesktopFailedError(Winlogon, false, true) = %v, want ErrPrivilegeBlocked", err)
	}
	if err := setThreadDesktopFailedError("Default", false, true); err != nil {
		t.Fatalf("setThreadDesktopFailedError(Default, false, true) = %v, want nil", err)
	}

	// LocalSystem retries once after switching desktop; non-System or SAS never retries.
	if !shouldRetryInputAfterDesktopSwitch(ErrPrivilegeBlocked, true, true) {
		t.Fatal("LocalSystem should retry input once immediately after switching desktop")
	}
	if shouldRetryInputAfterDesktopSwitch(ErrPrivilegeBlocked, true, false) {
		t.Fatal("must not retry input when desktop did not switch")
	}
	if shouldRetryInputAfterDesktopSwitch(ErrPrivilegeBlocked, false, true) {
		t.Fatal("non-LocalSystem must not retry access-denied input")
	}
	if shouldRetryInputAfterDesktopSwitch(ErrSASRequiresService, true, true) {
		t.Fatal("must not retry ErrSASRequiresService")
	}

	if !shouldRespawnInputWorkerOnDesktopSwitchFailure(winErrorBusy, "Default", "Winlogon") {
		t.Fatal("ERROR_BUSY while switching Winlogon -> Default must respawn a fresh OS worker thread")
	}
	if !shouldRespawnInputWorkerOnDesktopSwitchFailure(winErrorBusy, "Winlogon", "") {
		t.Fatal("ERROR_BUSY on initial desktop attach must respawn a fresh OS worker thread")
	}
	if shouldRespawnInputWorkerOnDesktopSwitchFailure(winErrorBusy, "Default", "Default") {
		t.Fatal("ERROR_BUSY on already-attached same desktop must not respawn")
	}
	if shouldRespawnInputWorkerOnDesktopSwitchFailure(5, "Default", "Winlogon") {
		t.Fatal("ERROR_ACCESS_DENIED must be classified as privilege error, not worker taint")
	}
}
