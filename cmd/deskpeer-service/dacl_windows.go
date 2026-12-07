//go:build windows

package main

import (
	"log/slog"

	"golang.org/x/sys/windows"
	"syngnat.top/deskpeer/internal/winlock"
)

func applySDDLToPath(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	)
}

func healSharedServiceDataDir(logger *slog.Logger, extraSIDs ...string) {
	winlock.HealSharedServiceDataDir(logger, extraSIDs...)
}

func activeConsoleUserSID(sessionID uint32) string {
	if sessionID == 0 || sessionID == 0xFFFFFFFF {
		return ""
	}
	var userToken windows.Token
	if err := windows.WTSQueryUserToken(sessionID, &userToken); err != nil {
		return ""
	}
	defer userToken.Close()
	tu, err := userToken.GetTokenUser()
	if err != nil || tu == nil || tu.User.Sid == nil {
		return ""
	}
	return tu.User.Sid.String()
}
