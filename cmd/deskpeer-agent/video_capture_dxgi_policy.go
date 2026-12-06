package main

import (
	"errors"

	"syngnat.top/deskpeer/internal/capture"
)

// shouldFallbackFromDXGIStartError reports whether a StartDXGIDisplayStream
// error warrants falling back to legacy gdigrab capture. Transient access-lost
// / secure-desktop errors (capture.ErrDXGIAccessLost) must NOT fall back to
// gdigrab because gdigrab cannot capture an inaccessible Winlogon/UAC desktop
// either and switching to gdigrab spuriously aborts the privacy curtain.
func shouldFallbackFromDXGIStartError(err error) bool {
	return err != nil && !errors.Is(err, capture.ErrDXGIAccessLost)
}

// shouldDisableNativeCaptureOnFirstFrameTimeout reports whether a first-frame
// timeout should permanently disable native capture for the session. Transient
// errors and locked-screen sessions (where the display may be blanked or
// switching Default <-> Winlogon) must retry transiently instead of permanently
// downgrading DXGI to gdigrab.
func shouldDisableNativeCaptureOnFirstFrameTimeout(captureBackend string, isTransient, sessionLocked bool) bool {
	if isTransient || sessionLocked {
		return false
	}
	return isNativeCaptureBackend(captureBackend)
}
