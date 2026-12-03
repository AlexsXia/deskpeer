//go:build darwin && cgo

package capture

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <CoreFoundation/CoreFoundation.h>

static int deskpeer_wake_display(void) {
	IOPMAssertionID assertionID = 0;
	IOReturn rc = IOPMAssertionDeclareUserActivity(CFSTR("DeskPeer remote session"), kIOPMUserActiveLocal, &assertionID);
	return rc == kIOReturnSuccess ? 1 : 0;
}

static uint32_t deskpeer_hold_display_awake_start(int *okOut) {
	IOPMAssertionID assertionID = 0;
	IOReturn rc = IOPMAssertionCreateWithName(
		kIOPMAssertionTypePreventUserIdleDisplaySleep,
		kIOPMAssertionLevelOn,
		CFSTR("DeskPeer remote session"),
		&assertionID
	);
	if (okOut != NULL) {
		*okOut = (rc == kIOReturnSuccess) ? 1 : 0;
	}
	return (uint32_t)assertionID;
}

static void deskpeer_hold_display_awake_stop(uint32_t assertionID) {
	if (assertionID != 0) {
		IOPMAssertionRelease((IOPMAssertionID)assertionID);
	}
}
*/
import "C"

import (
	"context"
	"os/exec"
)

func wakeDisplayPlatform() bool {
	if C.deskpeer_wake_display() == 1 {
		return true
	}
	_ = exec.Command("/usr/bin/caffeinate", "-u", "-t", "2").Run()
	return true
}

func holdDisplayAwakePlatform(ctx context.Context) {
	var ok C.int
	assertionID := C.deskpeer_hold_display_awake_start(&ok)
	<-ctx.Done()
	if ok == 1 {
		C.deskpeer_hold_display_awake_stop(assertionID)
	}
}
