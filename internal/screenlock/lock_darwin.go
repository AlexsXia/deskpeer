//go:build darwin && cgo

package screenlock

/*
#include <dlfcn.h>

typedef void (*deskpeer_sac_lock_fn)(void);

static int deskpeer_has_sac_lock(void) {
	void *handle = dlopen("/System/Library/PrivateFrameworks/login.framework/Versions/Current/login", RTLD_LAZY);
	if (!handle) {
		return 0;
	}
	void *sym = dlsym(handle, "SACLockScreenImmediate");
	dlclose(handle);
	return sym != NULL ? 1 : 0;
}

static int deskpeer_sac_lock_immediate(void) {
	void *handle = dlopen("/System/Library/PrivateFrameworks/login.framework/Versions/Current/login", RTLD_LAZY);
	if (!handle) {
		return 0;
	}
	deskpeer_sac_lock_fn fn = (deskpeer_sac_lock_fn)dlsym(handle, "SACLockScreenImmediate");
	if (!fn) {
		dlclose(handle);
		return 0;
	}
	fn();
	dlclose(handle);
	return 1;
}
*/
import "C"

import (
	"fmt"
	"os/exec"
)

func hasSACLockScreenImmediate() bool {
	return C.deskpeer_has_sac_lock() == 1
}

func sacLockScreenImmediate() bool {
	return C.deskpeer_sac_lock_immediate() == 1
}

// lockScreen locks the macOS login session immediately without putting the
// physical display to sleep so CGGetActiveDisplayList remains available for
// subsequent remote sessions.
func lockScreen() error {
	if sacLockScreenImmediate() {
		return nil
	}
	out, err := exec.Command("/usr/bin/pmset", "displaysleepnow").CombinedOutput()
	if err != nil {
		return fmt.Errorf("pmset displaysleepnow: %w (%s)", err, string(out))
	}
	return nil
}
