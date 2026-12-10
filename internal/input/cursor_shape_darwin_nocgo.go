//go:build darwin && !cgo

package input

func CurrentCursorShapeSupported() bool {
	return false
}

func CurrentCursorShape() (string, bool) {
	return "", false
}
