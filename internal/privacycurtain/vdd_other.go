//go:build !windows

package privacycurtain

// UsesVirtualDisplay reports false on non-Windows platforms.
func UsesVirtualDisplay() bool {
	return false
}

// NeedsVirtualDisplayDriver reports false on non-Windows platforms.
func NeedsVirtualDisplayDriver() bool {
	return false
}
