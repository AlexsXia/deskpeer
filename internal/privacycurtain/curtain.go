package privacycurtain

import "errors"

// ErrUnsupported is returned when hardware/compositor capture exclusion is not
// available on the current host OS or build.
var ErrUnsupported = errors.New("privacy blackout curtain requires Windows 10 2004+, macOS (CGO), or Linux X11 (XRandR)")

// Controller manages a local host privacy blackout overlay that hides all
// physical displays from onlookers while keeping remote screen capture clear.
type Controller interface {
	Enable(onLocalEscape func()) error
	Disable()
	Active() bool
	Close()
}
