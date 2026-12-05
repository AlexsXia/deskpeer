//go:build darwin && !cgo

package capture

// ScreenLocked reports false when the macOS capture backend is built without CGO.
func ScreenLocked() bool {
	return false
}
