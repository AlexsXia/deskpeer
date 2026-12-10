//go:build !windows && !darwin

package input

// CurrentCursorShapeSupported reports whether the host platform can query the
// active OS cursor shape for synced hardware cursor rendering.
func CurrentCursorShapeSupported() bool {
	return false
}

// CurrentCursorShape queries the active OS cursor shape token and reports
// whether the query succeeded.
func CurrentCursorShape() (string, bool) {
	return "", false
}
