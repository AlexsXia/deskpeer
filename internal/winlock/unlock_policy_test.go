package winlock

import "testing"

func TestRequiresCADForUnlock(t *testing.T) {
	if !requiresCADForUnlock(0, true) {
		t.Fatal("DisableCAD=0 (present) must require Ctrl+Alt+Del")
	}
	if requiresCADForUnlock(1, true) {
		t.Fatal("DisableCAD=1 must not require Ctrl+Alt+Del")
	}
	if requiresCADForUnlock(0, false) {
		t.Fatal("missing DisableCAD value must default to false")
	}
}

func TestShouldSendSASOnUnlockAttempt(t *testing.T) {
	if !shouldSendSASOnUnlockAttempt(true, 0) {
		t.Fatal("DisableCAD=0 must send SAS immediately on attempt 0")
	}
	if shouldSendSASOnUnlockAttempt(false, 0) {
		t.Fatal("DisableCAD=1 should try Space first on attempt 0")
	}
	if !shouldSendSASOnUnlockAttempt(false, 1) {
		t.Fatal("retry attempt 1 should send SAS as fallback even when DisableCAD!=0")
	}
}

func TestASCIIDirectVKAndCapsLock(t *testing.T) {
	vk, shift, ok := asciiDirectVK('7', true)
	if !ok || vk != '7' || shift {
		t.Fatalf("digit '7' with CapsLock=true got (%x, %v, %v), want ('7', false, true)", vk, shift, ok)
	}
	vk, shift, ok = asciiDirectVK('a', false)
	if !ok || vk != 'A' || shift {
		t.Fatalf("'a' CapsLock=false got (%x, %v, %v), want ('A', false, true)", vk, shift, ok)
	}
	vk, shift, ok = asciiDirectVK('a', true)
	if !ok || vk != 'A' || !shift {
		t.Fatalf("'a' CapsLock=true got (%x, %v, %v), want ('A', true, true)", vk, shift, ok)
	}
	vk, shift, ok = asciiDirectVK('Z', false)
	if !ok || vk != 'Z' || !shift {
		t.Fatalf("'Z' CapsLock=false got (%x, %v, %v), want ('Z', true, true)", vk, shift, ok)
	}
	vk, shift, ok = asciiDirectVK('Z', true)
	if !ok || vk != 'Z' || shift {
		t.Fatalf("'Z' CapsLock=true got (%x, %v, %v), want ('Z', false, true)", vk, shift, ok)
	}
	if _, _, ok := asciiDirectVK('@', false); ok {
		t.Fatal("punctuation should fall back to VkKeyScanW/Unicode")
	}
}

func TestWTSSessionFlagsLocked(t *testing.T) {
	// Windows 10 / 11 (10.0): 0 = locked, 1 = unlocked.
	if locked, known := wtsSessionFlagsLocked(10, 0, wtsConnectStateActive, wtsSessionStateLock); !known || !locked {
		t.Fatalf("Win10 lock flag got (%v, %v), want (true, true)", locked, known)
	}
	if locked, known := wtsSessionFlagsLocked(10, 0, wtsConnectStateActive, wtsSessionStateUnlock); !known || locked {
		t.Fatalf("Win10 unlock flag got (%v, %v), want (false, true)", locked, known)
	}
	if locked, known := wtsSessionFlagsLocked(10, 0, wtsConnectStateDisc, wtsSessionStateUnlock); !known || !locked {
		t.Fatalf("Win10 disconnected session got (%v, %v), want (true, true)", locked, known)
	}
	// Windows 7 (6.1) inverted behavior.
	if locked, known := wtsSessionFlagsLocked(6, 1, wtsConnectStateActive, wtsSessionStateUnlock); !known || !locked {
		t.Fatalf("Win7 inverted lock flag got (%v, %v), want (true, true)", locked, known)
	}
	if _, known := wtsSessionFlagsLocked(10, 0, wtsConnectStateActive, -1); known {
		t.Fatal("WTS_SESSIONSTATE_UNKNOWN must report known=false")
	}
}
