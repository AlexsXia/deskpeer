//go:build windows && amd64

package media

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows x64, 16-byte structs (GUID) passed by value are passed by hidden pointer.
func callMFTEnumEx(category windows.GUID, flags uint32, inType, outType *mftRegisterTypeInfo, activatesPtr *unsafe.Pointer, count *uint32) uintptr {
	hr, _, _ := procMFTEnumEx.Call(
		uintptr(unsafe.Pointer(&category)),
		uintptr(flags),
		uintptr(unsafe.Pointer(inType)),
		uintptr(unsafe.Pointer(outType)),
		uintptr(unsafe.Pointer(activatesPtr)),
		uintptr(unsafe.Pointer(count)),
	)
	return hr
}

func callNVEncGetEncodePresetConfigEx(fn uintptr, encoder uintptr, codecGUID, presetGUID windows.GUID, tuningInfo uint32, presetCfg *nvEncPresetConfig) uintptr {
	st, _, _ := syscall.SyscallN(
		fn,
		encoder,
		uintptr(unsafe.Pointer(&codecGUID)),
		uintptr(unsafe.Pointer(&presetGUID)),
		uintptr(tuningInfo),
		uintptr(unsafe.Pointer(presetCfg)),
	)
	return st
}
