//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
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

func validateWindowsSIDs(rawSIDs ...string) []string {
	valid := make([]string, 0, len(rawSIDs))
	for _, raw := range rawSIDs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if sid, err := windows.StringToSid(trimmed); err == nil && sid != nil {
			valid = append(valid, sid.String())
		}
	}
	return valid
}

func healSharedServiceDataDir(extraSIDs ...string) {
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		return
	}
	dir := filepath.Join(programData, "DeskPeer")
	if err := os.MkdirAll(dir, 0o700); err != nil || isReparsePoint(dir) {
		return
	}
	sids := validateWindowsSIDs(extraSIDs...)
	sddl := buildSharedServiceSDDL(sids...)
	_ = applySDDLToPath(dir, sddl)

	for _, name := range []string{"service-agent.json", "service-session.json"} {
		filePath := filepath.Join(dir, name)
		info, err := os.Lstat(filePath)
		if err != nil {
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || isReparsePoint(filePath) {
			continue
		}
		_ = applySDDLToPath(filePath, sddl)
	}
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
