package input

import "fmt"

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
