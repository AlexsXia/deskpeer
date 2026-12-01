//go:build darwin && !cgo

package clipboard

func (darwinBackend) ChangeCount() (uint64, bool) {
	return 0, false
}
