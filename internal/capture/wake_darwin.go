//go:build darwin && cgo

package capture

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation -framework Foundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <CoreFoundation/CoreFoundation.h>
#import <Foundation/Foundation.h>

typedef struct {
	IOPMAssertionID displayID;
	IOPMAssertionID systemID;
	int displayOK;
	int systemOK;
	void *activityToken;
} deskpeer_awake_guard;

static int deskpeer_wake_display(void) {
	IOPMAssertionID assertionID = 0;
	IOReturn rc = IOPMAssertionDeclareUserActivity(CFSTR("DeskPeer remote session"), kIOPMUserActiveLocal, &assertionID);
	if (rc == kIOReturnSuccess && assertionID != 0) {
		IOPMAssertionRelease(assertionID);
	}
	return rc == kIOReturnSuccess ? 1 : 0;
}

static deskpeer_awake_guard deskpeer_hold_display_awake_start(void) {
	deskpeer_awake_guard g;
	g.displayID = 0;
	g.systemID = 0;
	g.displayOK = 0;
	g.systemOK = 0;
	g.activityToken = NULL;
	if (IOPMAssertionCreateWithName(
		kIOPMAssertionTypePreventUserIdleDisplaySleep,
		kIOPMAssertionLevelOn,
		CFSTR("DeskPeer remote session"),
		&g.displayID
	) == kIOReturnSuccess) {
		g.displayOK = 1;
	}
	if (IOPMAssertionCreateWithName(
		kIOPMAssertionTypePreventUserIdleSystemSleep,
		kIOPMAssertionLevelOn,
		CFSTR("DeskPeer remote session"),
		&g.systemID
	) == kIOReturnSuccess) {
		g.systemOK = 1;
	}
	@autoreleasepool {
		// Disable macOS App Nap, timer coalescing, and background E-core
		// throttling while a remote desktop session is active (critical when
		// the Mac is locked and DeskPeerAgent runs as an LSUIElement helper).
		NSActivityOptions opts = NSActivityUserInitiated |
			NSActivityLatencyCritical |
			NSActivityIdleDisplaySleepDisabled |
			NSActivityIdleSystemSleepDisabled;
		id<NSObject> token = [[NSProcessInfo processInfo] beginActivityWithOptions:opts
		                                                                    reason:@"DeskPeer active remote session"];
		if (token != nil) {
			g.activityToken = (void *)CFBridgingRetain(token);
		}
	}
	return g;
}

static void deskpeer_hold_display_awake_stop(deskpeer_awake_guard g) {
	if (g.activityToken != NULL) {
		@autoreleasepool {
			id<NSObject> token = (id<NSObject>)CFBridgingRelease(g.activityToken);
			if (token != nil) {
				[[NSProcessInfo processInfo] endActivity:token];
			}
		}
	}
	if (g.displayOK) {
		IOPMAssertionRelease(g.displayID);
	}
	if (g.systemOK) {
		IOPMAssertionRelease(g.systemID);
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
	guard := C.deskpeer_hold_display_awake_start()
	<-ctx.Done()
	C.deskpeer_hold_display_awake_stop(guard)
}
