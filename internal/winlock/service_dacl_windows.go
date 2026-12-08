//go:build windows

package winlock

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func applyProtectedSDDL(path, sddl string) error {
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

func validateWindowsUserSIDs(rawSIDs ...string) []string {
	candidates := FilterValidUserSIDs(rawSIDs...)
	valid := make([]string, 0, len(candidates))
	for _, trimmed := range candidates {
		if sid, err := windows.StringToSid(trimmed); err == nil && sid != nil {
			valid = append(valid, sid.String())
		}
	}
	return valid
}

// ActiveConsoleUserSIDString returns the SID of the user logged into the active
// Windows console session, or "" when unavailable.
func ActiveConsoleUserSIDString() string {
	sessionID := windows.WTSGetActiveConsoleSessionId()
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

// HealSharedServiceDataDir ensures C:\ProgramData\DeskPeer and its shared
// service-agent.json / service-session.json files grant the trusted owner SID
// read/write/modify/delete permissions while keeping service logs and
// unlock-cred.bin untouched. Intended for elevated installService and LocalSystem
// runtime callers; it is a no-op without a validated user SID and refuses
// reparse points.
func HealSharedServiceDataDir(logger *slog.Logger, extraSIDs ...string) {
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
	if IsReparsePoint(dir) {
		if logger != nil {
			logger.Warn("refusing to modify reparse point service data dir", "dir", dir)
		}
		return
	}
	sids := validateWindowsUserSIDs(extraSIDs...)
	if len(sids) == 0 {
		return
	}
	dirSDDL := BuildSharedServiceDirSDDL(sids...)
	if err := applyProtectedSDDL(dir, dirSDDL); err != nil && logger != nil {
		logger.Warn("apply shared service dir DACL failed", "dir", dir, "err", err)
	}

	fileSDDL := BuildSharedServiceFileSDDL(sids...)
	for _, name := range []string{"service-agent.json", "service-session.json", "service-auth-status.json"} {
		filePath := filepath.Join(dir, name)
		info, err := os.Lstat(filePath)
		if err != nil {
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || IsReparsePoint(filePath) {
			continue
		}
		if err := applyProtectedSDDL(filePath, fileSDDL); err != nil && logger != nil {
			logger.Warn("apply shared service file DACL failed", "path", filePath, "err", err)
		}
	}
}

// HealSharedServiceDataDirForCurrentService heals C:\ProgramData\DeskPeer and
// service-agent.json / service-session.json for DeskPeerService's SCM-bound
// owner SID (falling back to the active console user SID only on legacy
// installs without --owner-sid). Safe to call from LocalSystem deskpeer-agent
// on startup and after rotating service-session.json.
func HealSharedServiceDataDirForCurrentService(logger *slog.Logger) {
	if !IsRunningAsSystem() {
		return
	}
	configuredOwner, err := serviceOwnerSIDStrict()
	if err != nil {
		if logger != nil {
			logger.Warn("query DeskPeerService owner SID failed; skipping service DACL heal", "err", err)
		}
		return
	}
	consoleSID := ""
	if configuredOwner == "" {
		consoleSID = ActiveConsoleUserSIDString()
	}
	ownerSID := ResolveServiceDataOwnerSID(configuredOwner, consoleSID)
	if ownerSID == "" {
		return
	}
	HealSharedServiceDataDir(logger, ownerSID)
}
