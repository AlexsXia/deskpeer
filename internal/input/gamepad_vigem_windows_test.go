//go:build windows

package input

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestViGEmBusIOCTLConstantsAndGUID(t *testing.T) {
	// Exact ViGEmBusShared.h CTL_CODE(0x2A, fn, METHOD_BUFFERED=0, FILE_WRITE_DATA=2) values.
	if ioctlVigemPluginTarget != 0x002AA004 {
		t.Fatalf("ioctlVigemPluginTarget = 0x%08X, want 0x002AA004", ioctlVigemPluginTarget)
	}
	if ioctlVigemUnplugTarget != 0x002AA008 {
		t.Fatalf("ioctlVigemUnplugTarget = 0x%08X, want 0x002AA008", ioctlVigemUnplugTarget)
	}
	if ioctlVigemCheckVersion != 0x002AA00C {
		t.Fatalf("ioctlVigemCheckVersion = 0x%08X, want 0x002AA00C", ioctlVigemCheckVersion)
	}
	if ioctlVigemWaitDeviceReady != 0x002AA010 {
		t.Fatalf("ioctlVigemWaitDeviceReady = 0x%08X, want 0x002AA010", ioctlVigemWaitDeviceReady)
	}
	if ioctlXusbSubmitReport != 0x002AA808 {
		t.Fatalf("ioctlXusbSubmitReport = 0x%08X, want 0x002AA808", ioctlXusbSubmitReport)
	}

	wantGUID := "{96E42B22-F5E9-42F8-B043-ED0F932F014F}"
	if got := guidDevInterfaceBusEnumViGEm.String(); got != wantGUID {
		t.Fatalf("GUID_DEVINTERFACE_BUSENUM_VIGEM = %s, want %s", got, wantGUID)
	}

	wantDetailSize := uint32(6)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		wantDetailSize = 8
	}
	if got := spDeviceInterfaceDetailDataCbSize(); got != wantDetailSize {
		t.Fatalf("spDeviceInterfaceDetailDataCbSize() = %d, want %d", got, wantDetailSize)
	}
	if !isViGEmSerialCollisionError(windows.ERROR_INVALID_PARAMETER) {
		t.Fatal("expected ERROR_INVALID_PARAMETER to be treated as serial collision")
	}
	if !GamepadInjectionSupported() {
		t.Fatal("expected GamepadInjectionSupported() == true on Windows")
	}
}
