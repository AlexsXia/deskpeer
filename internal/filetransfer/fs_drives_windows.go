//go:build windows

package filetransfer

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func listOSDrives() []FSRoot {
	mask, err := windows.GetLogicalDrives()
	if err != nil || mask == 0 {
		return []FSRoot{{ID: "drive:C:", Label: "Local Disk (C:)", Path: `C:\`, Kind: "drive"}}
	}
	var out []FSRoot
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		driveType := windows.GetDriveType(rootPtr)
		if driveType == windows.DRIVE_NO_ROOT_DIR || driveType == windows.DRIVE_UNKNOWN {
			continue
		}
		var volBuf [256]uint16
		var serial, maxComp, flags uint32
		volName := ""
		if err := windows.GetVolumeInformation(rootPtr, &volBuf[0], uint32(len(volBuf)), &serial, &maxComp, &flags, nil, 0); err == nil {
			volName = strings.TrimSpace(windows.UTF16ToString(volBuf[:]))
		}
		label := fmt.Sprintf("%s:", letter)
		if volName != "" {
			label = fmt.Sprintf("%s (%s:)", volName, letter)
		} else {
			label = fmt.Sprintf("Local Disk (%s:)", letter)
		}
		var freeAvail, totalBytes, totalFree uint64
		_ = windows.GetDiskFreeSpaceEx(rootPtr, &freeAvail, &totalBytes, &totalFree)
		_ = unsafe.Sizeof(freeAvail)
		out = append(out, FSRoot{
			ID:         "drive:" + letter + ":",
			Label:      label,
			Path:       root,
			Kind:       "drive",
			TotalBytes: int64(totalBytes),
			FreeBytes:  int64(freeAvail),
		})
	}
	return out
}
