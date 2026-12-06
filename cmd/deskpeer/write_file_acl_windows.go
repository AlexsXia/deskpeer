//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// preserveExistingServiceFileDACL copies dstPath's DACL (and protected-DACL
// flag) onto tmpPath before an atomic os.Rename so an elevated/SYSTEM writer
// cannot strip the interactive owner's ACE on C:\ProgramData\DeskPeer\service-agent.json.
func preserveExistingServiceFileDACL(dstPath, tmpPath string) {
	info, err := os.Lstat(dstPath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || isServiceFileReparsePoint(dstPath) {
		return
	}
	sd, err := windows.GetNamedSecurityInfo(
		dstPath,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil || sd == nil {
		return
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return
	}
	secInfo := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION)
	if ctrl, _, ctrlErr := sd.Control(); ctrlErr == nil && ctrl&windows.SE_DACL_PROTECTED != 0 {
		secInfo |= windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	_ = windows.SetNamedSecurityInfo(
		tmpPath,
		windows.SE_FILE_OBJECT,
		secInfo,
		nil,
		nil,
		dacl,
		nil,
	)
}

func isServiceFileReparsePoint(path string) bool {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	attrs, err := windows.GetFileAttributes(ptr)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
