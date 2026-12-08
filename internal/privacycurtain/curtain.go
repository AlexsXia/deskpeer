package privacycurtain

import "errors"

// ErrUnsupported is returned when neither compositor capture exclusion nor a
// virtual display privacy driver is available on the current host OS/build.
var ErrUnsupported = errors.New("privacy blackout curtain requires Windows 10 2004+ (or DeskPeer Virtual Display Driver on 64-bit Windows 10 1803+/LTSC 2019), macOS (CGO), or Linux X11 (XRandR)")

// ErrCanceled is returned when Disable() or a newer Enable() invalidates an
// in-flight Enable() before its curtain window loop is committed.
var ErrCanceled = errors.New("privacy blackout curtain enable canceled")

// Controller manages a local host privacy blackout overlay or virtual-display
// switch that hides physical displays from onlookers while keeping remote
// screen capture clear.
type Controller interface {
	Enable(onLocalEscape func()) error
	Disable()
	Active() bool
	Close()
}

// TopologyChanger is optionally implemented by controllers that switch Windows
// display topology (e.g., virtual display privacy blackout) so the capture loop
// knows to refresh monitors and reconfigure DXGI after Enable/Disable.
type TopologyChanger interface {
	ChangesDisplayTopology() bool
}
