//go:build !darwin || !cgo

package input

func CurrentCursorPosition() (float64, float64, bool) {
	return 0, 0, false
}
