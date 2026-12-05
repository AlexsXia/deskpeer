//go:build windows

package vdd

import (
	"testing"
	"unsafe"
)

func TestWindowsStructLayoutsMatchWin32ABI(t *testing.T) {
	if sz := unsafe.Sizeof(displayConfigPathInfo{}); sz != 72 {
		t.Fatalf("DISPLAYCONFIG_PATH_INFO size = %d, want 72", sz)
	}
	if sz := unsafe.Sizeof(displayConfigModeInfo{}); sz != 64 {
		t.Fatalf("DISPLAYCONFIG_MODE_INFO size = %d, want 64", sz)
	}
	if sz := unsafe.Sizeof(displayConfigAdapterName{}); sz != 276 {
		t.Fatalf("DISPLAYCONFIG_ADAPTER_NAME size = %d, want 276", sz)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if sz := unsafe.Sizeof(swDeviceCreateInfo{}); sz != 72 {
			t.Fatalf("SW_DEVICE_CREATE_INFO (64-bit) size = %d, want 72", sz)
		}
	}
}
