//go:build windows

package main

import (
	"log/slog"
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
	candidates := filterValidUserSIDs(rawSIDs...)
	valid := make([]string, 0, len(candidates))
	for _, trimmed := range candidates {
		if sid, err := windows.StringToSid(trimmed); err == nil && sid != nil {
			valid = append(valid, sid.String())
		}
	}
	return valid
}

func healSharedServiceDataDir(logger *slog.Logger, extraSIDs ...string) {
	programData := strings.TrimSpace(os.Getenv("ProgramData"))
	if programData == "" {
		return
	}
	dir := filepath.Join(programData, "DeskPeer")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		if logger != nil {
			logger.Warn("create shared service data dir failed", "dir", dir, "err", err)
		}
		return
	}
	if isReparsePoint(dir) {
		if logger != nil {
			logger.Warn("refusing to modify reparse point service data dir", "dir", dir)
		}
		return
	}
	sids := validateWindowsSIDs(extraSIDs...)
	if len(sids) == 0 {
		// Never overwrite an existing shared directory/files with a SY+BA-only
		// protected DACL when no valid owner/console user SID is available yet.
		return
	}
	dirSDDL := buildSharedServiceDirSDDL(sids...)
	if err := applySDDLToPath(dir, dirSDDL); err != nil && logger != nil {
		logger.Warn("apply shared service dir DACL failed", "dir", dir, "err", err)
	}

	fileSDDL := buildSharedServiceFileSDDL(sids...)
	for _, name := range []string{"service-agent.json", "service-session.json"} {
		filePath := filepath.Join(dir, name)
		info, err := os.Lstat(filePath)
		if err != nil {
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || isReparsePoint(filePath) {
			continue
		}
		if err := applySDDLToPath(filePath, fileSDDL); err != nil && logger != nil {
			logger.Warn("apply shared service file DACL failed", "path", filePath, "err", err)
		}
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
