//go:build windows && arm64

package media

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func guidToUint64Pair(g windows.GUID) (uint64, uint64) {
	pair := *(*[2]uint64)(unsafe.Pointer(&g))
	return pair[0], pair[1]
}

// On Windows ARM64 (AAPCS64), a 16-byte composite type with <= 8B alignment (GUID)
// passed by value occupies two consecutive 64-bit integer registers (lo, hi).
func callMFTEnumEx(category windows.GUID, flags uint32, inType, outType *mftRegisterTypeInfo, activatesPtr *unsafe.Pointer, count *uint32) uintptr {
	lo, hi := guidToUint64Pair(category)
	hr, _, _ := procMFTEnumEx.Call(
		uintptr(lo),
		uintptr(hi),
		uintptr(flags),
		uintptr(unsafe.Pointer(inType)),
		uintptr(unsafe.Pointer(outType)),
		uintptr(unsafe.Pointer(activatesPtr)),
		uintptr(unsafe.Pointer(count)),
	)
	return hr
}

func callNVEncGetEncodePresetConfigEx(fn uintptr, encoder uintptr, codecGUID, presetGUID windows.GUID, tuningInfo uint32, presetCfg *nvEncPresetConfig) uintptr {
	cLo, cHi := guidToUint64Pair(codecGUID)
	pLo, pHi := guidToUint64Pair(presetGUID)
	st, _, _ := syscall.SyscallN(
		fn,
		encoder,
		uintptr(cLo),
		uintptr(cHi),
		uintptr(pLo),
		uintptr(pHi),
		uintptr(tuningInfo),
		uintptr(unsafe.Pointer(presetCfg)),
	)
	return st
}
