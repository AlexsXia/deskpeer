//go:build darwin && cgo

package capture

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>
#include <CoreGraphics/CGSession.h>
#include <CoreFoundation/CoreFoundation.h>

static int deskpeer_screen_is_locked(void) {
	CFDictionaryRef session = CGSessionCopyCurrentDictionary();
	if (session == NULL) {
		return 0;
	}
	CFTypeRef value = CFDictionaryGetValue(session, CFSTR("CGSSessionScreenIsLocked"));
	int locked = 0;
	if (value != NULL && CFGetTypeID(value) == CFBooleanGetTypeID()) {
		locked = CFBooleanGetValue((CFBooleanRef)value) ? 1 : 0;
	}
	CFRelease(session);
	return locked;
}
*/
import "C"

// ScreenLocked reports whether the caller's macOS GUI session is locked.
func ScreenLocked() bool {
	return C.deskpeer_screen_is_locked() != 0
}
