package input

import (
	"errors"
	"fmt"
	"strings"
)

// ErrSASRequiresService reports that a remote Ctrl+Alt+Del (Secure Attention
// Sequence) cannot be delivered because the agent is not running as
// LocalSystem. Windows ignores synthesized Ctrl+Alt+Del from SendInput, and
// sas.dll SendSAS(FALSE) only works for LocalSystem service processes such as
// the agent spawned by DeskPeer System Service. It wraps
// ErrSecureDesktopBlocked so existing callers classify it as an input
// privilege error and surface a hint instead of silently swallowing the key.
var ErrSASRequiresService = fmt.Errorf("Ctrl+Alt+Del requires DeskPeer System Service on the remote PC: %w", ErrSecureDesktopBlocked)

type sasAction int

const (
	sasActionRefuse sasAction = iota
	sasActionSendAsService
)

// sasStrategy decides how a detected Ctrl+Alt+Del combo is delivered. It is
// OS-independent so the policy is unit-tested on every platform.
func sasStrategy(elevated, isSystem bool) (sasAction, error) {
	switch {
	case isSystem:
		return sasActionSendAsService, nil
	case elevated:
		return sasActionRefuse, fmt.Errorf("agent runs as administrator but not LocalSystem: %w", ErrSASRequiresService)
	default:
		return sasActionRefuse, fmt.Errorf("agent runs as a standard user: %w", ErrSASRequiresService)
	}
}

// softwareSASNextValue decides whether HKLM\...\Policies\System\SoftwareSASGeneration
// must be updated before calling sas.dll SendSAS(FALSE). Bit 0 (value 1) enables
// services; setting 3 enables both services and Ease of Access apps.
func softwareSASNextValue(current uint32, exists bool) (next uint32, needsWrite bool) {
	if !exists || (current&1) == 0 {
		return current | 3, true
	}
	return current, false
}

// desktopAccessDeniedError classifies ERROR_ACCESS_DENIED from OpenInputDesktop.
// Only LocalSystem can open Winlogon/UAC secure desktops; both standard users
// and elevated administrators need DeskPeer System Service.
func desktopAccessDeniedError(isLocalSystem bool) error {
	if !isLocalSystem {
		return ErrSecureDesktopBlocked
	}
	return ErrPrivilegeBlocked
}

// classifySendInputAccessDenied classifies ERROR_ACCESS_DENIED from SendInput.
// When OpenInputDesktop is also denied for a non-LocalSystem process, the
// active desktop is a Windows lock screen or UAC secure desktop rather than
// an elevated window on the user's Default desktop (UIPI).
func classifySendInputAccessDenied(isLocalSystem, openDesktopDenied bool) error {
	if !isLocalSystem && openDesktopDenied {
		return ErrSecureDesktopBlocked
	}
	return ErrPrivilegeBlocked
}

// setThreadDesktopFailedError classifies a SetThreadDesktop failure after
// OpenInputDesktop succeeded. Failures targeting Winlogon must not be
// swallowed silently because SendInput on the stale desktop will fail.
func setThreadDesktopFailedError(name string, accessDenied, isLocalSystem bool) error {
	if accessDenied {
		return desktopAccessDeniedError(isLocalSystem)
	}
	if strings.EqualFold(strings.TrimSpace(name), "Winlogon") {
		return desktopAccessDeniedError(isLocalSystem)
	}
	return nil
}

const winErrorBusy uint32 = 170

// errInputWorkerTainted signals that the dedicated OS-locked Windows input
// worker thread failed SetThreadDesktop with ERROR_BUSY (170) while trying to
// follow a desktop switch (for example Winlogon -> Default) and must be
// retired and replaced by a fresh OS thread.
var errInputWorkerTainted = errors.New("input worker thread cannot switch active desktop (ERROR_BUSY)")

// shouldRespawnInputWorkerOnDesktopSwitchFailure reports whether a failed
// SetThreadDesktop call indicates a GUI-tainted worker thread stuck on a stale
// desktop rather than a transient no-op on the same desktop.
func shouldRespawnInputWorkerOnDesktopSwitchFailure(errno uint32, targetDesktop, attachedDesktop string) bool {
	if errno != winErrorBusy {
		return false
	}
	target := strings.TrimSpace(targetDesktop)
	if target == "" {
		return false
	}
	attached := strings.TrimSpace(attachedDesktop)
	return attached == "" || !strings.EqualFold(target, attached)
}

// shouldRetryInputAfterDesktopSwitch reports whether a failed input event
// should be retried once immediately after LocalSystem re-attaches to a newly
// switched active input desktop (for example Default -> Winlogon).
func shouldRetryInputAfterDesktopSwitch(err error, isLocalSystem, switched bool) bool {
	return isLocalSystem && switched && errors.Is(err, ErrPrivilegeBlocked) && !errors.Is(err, ErrSASRequiresService)
}
