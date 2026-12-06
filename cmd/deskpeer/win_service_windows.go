//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"syngnat.top/deskpeer/internal/agentcfg"
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/permission"
	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/winlock"
)

func (a *app) loadWindowsServiceSession() (sessionstore.Session, bool) {
	// Read C:\ProgramData\DeskPeer\service-session.json even while DeskPeerService
	// is START_PENDING, stopped, or mid-upgrade after an overwrite install: the
	// service rotates the single-use refresh token every ~15 minutes, so this
	// DPAPI-LocalMachine + owner-SID DACL file often holds the only valid token.
	sess, err := sessionstore.LoadSession(winlock.ServiceSessionPath())
	if err != nil || sess.RefreshToken == "" {
		return sessionstore.Session{}, false
	}
	return sess, true
}

func (a *app) clearWindowsServiceSession() {
	_ = sessionstore.Clear(winlock.ServiceSessionPath())
	if !a.isWindowsServiceRunning() {
		return
	}
	baseURL := ""
	if c := a.apiClient(); c != nil {
		baseURL = c.BaseURL()
	}
	go func() {
		if err := a.syncWindowsServiceConfig(baseURL, true); err != nil {
			log.Printf("clear windows service session config: %v", err)
		}
	}()
}

func windowsServiceConfigNeedsAccountSync(baseURL string) bool {
	data, err := os.ReadFile(winlock.ServiceConfigPath())
	return serviceConfigDataNeedsAccountSync(data, err, baseURL)
}

func (a *app) syncWindowsServiceSession(saved sessionstore.Session) {
	if !a.isWindowsServiceRunning() || saved.RefreshToken == "" {
		return
	}
	fallbackNeeded := false
	if err := sessionstore.SaveSessionMachine(winlock.ServiceSessionPath(), saved); err != nil {
		log.Printf("sync service session: %v", err)
		fallbackNeeded = true
	}
	baseURL := ""
	if c := a.apiClient(); c != nil {
		baseURL = c.BaseURL()
	}
	a.update(func() {
		if a.user.ID == "" {
			return
		}
		if windowsServiceConfigNeedsAccountSync(baseURL) {
			if err := a.syncWindowsServiceConfig(baseURL, false); err != nil {
				log.Printf("sync windows service config: %v", err)
				fallbackNeeded = true
			}
		}
		if fallbackNeeded {
			a.startManagedAgentWithReplaceMode("stale")
			return
		}
		if !a.hostSessionActive && a.hasRunningUserManagedAgent() {
			a.stopUserManagedAgentForServiceDefer()
		}
	})
}

func (a *app) windowsServiceMatchesCurrentInstall() bool {
	svcCfg, err := winlock.QueryServiceBinaryConfig()
	if err != nil {
		log.Printf("query windows service config (%v); falling back to managed agent", err)
		return false
	}
	agentExe, err := managedAgentExecutable()
	if err != nil {
		agentExe = ""
	}
	if !serviceBinaryConfigMatchesOrFallback(svcCfg, nil, agentExe, winlock.ServiceConfigPath()) {
		log.Printf("DeskPeerService points to stale target (agent=%q config=%q); falling back to managed agent", svcCfg.AgentPath, svcCfg.ConfigPath)
		return false
	}
	return true
}

func (a *app) isWindowsServiceRunning() bool {
	return winlock.IsServiceRunning() && a.windowsServiceMatchesCurrentInstall()
}

func (a *app) refreshWindowsServiceStatus() winlock.ServiceStatus {
	status := winlock.QueryServiceStatus()
	a.winServiceStatus = status
	return status
}

func windowsServiceExecutable() (string, error) {
	var candidates []string
	platformDir := runtime.GOOS + "-" + runtime.GOARCH
	if path := strings.TrimSpace(os.Getenv("DESKPEER_SERVICE_EXE")); path != "" {
		candidates = append(candidates, path)
	}
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil && strings.TrimSpace(dir) != "" {
		candidates = append(candidates,
			filepath.Join(dir, "deskpeer-service.exe"),
			filepath.Join(dir, "windows-amd64", "deskpeer-service.exe"),
		)
	}
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		candidates = append(candidates,
			filepath.Join(dir, "deskpeer-service.exe"),
			filepath.Join(dir, "..", "Resources", "deskpeer-service.exe"),
		)
	}
	if appIsDev() {
		if cwd, err := os.Getwd(); err == nil {
			candidates = append(candidates,
				filepath.Join(cwd, "resources", platformDir, "deskpeer-service.exe"),
				filepath.Join(cwd, "resources", "windows-amd64", "deskpeer-service.exe"),
				filepath.Join(cwd, "build", platformDir, "deskpeer-service.exe"),
				filepath.Join(cwd, "build", "windows-amd64", "deskpeer-service.exe"),
			)
		}
	}
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("deskpeer-service.exe is missing from the DeskPeer package")
}

func (a *app) syncWindowsServiceConfigIfRunning() {
	if !a.isWindowsServiceRunning() {
		return
	}
	baseURL := ""
	if c := a.apiClient(); c != nil {
		baseURL = c.BaseURL()
	}
	shareOnly := a.user.ID == ""
	go func() {
		if err := a.syncWindowsServiceConfig(baseURL, shareOnly); err != nil {
			log.Printf("sync windows service config: %v", err)
			return
		}
		if !shareOnly {
			a.update(func() {
				if a.user.ID != "" && !a.hostSessionActive && a.hasRunningUserManagedAgent() {
					a.stopUserManagedAgentForServiceDefer()
				}
			})
		}
	}()
}

func (a *app) syncWindowsServiceConfig(baseURL string, shareOnly bool) error {
	baseURL = effectiveServerURL(baseURL)
	downloadDir := sessionDownloadDir()
	envMap := map[string]string{
		"DESKPEER_URL":                        baseURL,
		"DESKPEER_DPAPI_SCOPE":                "machine",
		"DESKPEER_SESSION_PATH":               winlock.ServiceSessionPath(),
		"DESKPEER_IDENTITY_PATH":              managedAgentIdentityPath(),
		"DESKPEER_GUEST_CODE_PATH":            managedAgentGuestCodePath(),
		"DESKPEER_UNATTENDED_PATH":            unattendedStatePath(),
		"DESKPEER_DOWNLOAD_DIR":               downloadDir,
		"DESKPEER_HOST_SESSION_PATH":          hostsession.StatePath(),
		"DESKPEER_HOST_SESSION_COMMAND_PATH":  hostsession.CommandPath(),
		"DESKPEER_HOST_APPROVAL_PATH":         hostsession.ApprovalStatePath(),
		"DESKPEER_HOST_APPROVAL_COMMAND_PATH": hostsession.ApprovalCommandPath(),
		"DESKPEER_HOST_POLICY_PATH":           hostsession.PolicyPath(),
		"DESKPEER_PERMISSION_STATUS_PATH":     permission.StatusPath(),
		"DESKPEER_UNLOCK_CRED_PATH":           winlock.CredentialPath(),
		"DESKPEER_DEVICE_NAME":                managedTargetDeviceName(),
		"DESKPEER_REPLACE_LOCK_MODE":          windowsServiceReplaceLockMode(shareOnly),
	}
	if shareOnly {
		if existingSvcSess, err := sessionstore.LoadSession(winlock.ServiceSessionPath()); shouldPreserveExistingServiceSession(shareOnly, err == nil && existingSvcSess.RefreshToken != "") {
			return nil
		}
		envMap["DESKPEER_SHARE_ONLY"] = "1"
	} else {
		var diskSess sessionstore.Session
		if loaded, err := sessionstore.LoadSession(sessionstore.DefaultPath()); err == nil {
			diskSess = loaded
		}
		var liveSess sessionstore.Session
		if c := a.apiClient(); c != nil {
			access, refresh, expiresAt := c.Session()
			if refresh != "" {
				liveSess = sessionstore.Session{
					AccessToken:     access,
					RefreshToken:    refresh,
					AccessExpiresAt: expiresAt.UTC(),
				}
			}
		}
		candidate := selectNewerSession(diskSess, liveSess)
		existingSvcSess, svcErr := sessionstore.LoadSession(winlock.ServiceSessionPath())
		if shouldOverwriteServiceSession(candidate, existingSvcSess, svcErr == nil) {
			if saveErr := sessionstore.SaveSessionMachine(winlock.ServiceSessionPath(), candidate); saveErr != nil {
				return fmt.Errorf("sync service session: %w", saveErr)
			}
		}
	}

	cfg := agentcfg.Config{
		URL:            baseURL,
		DeviceName:     managedTargetDeviceName(),
		DownloadDir:    downloadDir,
		UnattendedPath: unattendedStatePath(),
		ForceTurn:      envFlag("DESKPEER_FORCE_TURN"),
		Env:            envMap,
	}
	cfgPath := winlock.ServiceConfigPath()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeFileIfChanged(cfgPath, data); err != nil {
		return fmt.Errorf("write service config: %w", err)
	}
	return nil
}

func (a *app) enableWindowsService() {
	if a.winServiceBusy {
		return
	}
	a.winServiceBusy = true
	baseURL := a.client.BaseURL()
	shareOnly := a.user.ID == ""
	go func() {
		serviceExe, err := windowsServiceExecutable()
		var agentExe string
		if err == nil {
			agentExe, err = managedAgentExecutable()
		}
		if err == nil {
			a.stopManagedAgentAndWait()
			_ = a.syncWindowsServiceConfig(baseURL, shareOnly)
			err = winlock.InstallServiceElevated(serviceExe, agentExe, winlock.ServiceConfigPath(), winlock.CurrentUserSIDString())
			if err == nil {
				// Always re-sync after InstallServiceElevated because healing
				// ProgramData\DeskPeer DACLs can switch winlock.CredentialPath()
				// from %AppData% to ProgramData; writeFileIfChanged is a no-op
				// when nothing changed.
				err = a.syncWindowsServiceConfig(baseURL, shareOnly)
			}
		}
		status := winlock.QueryServiceStatus()
		credOK := winlock.HasCredential(winlock.CredentialPath())
		a.update(func() {
			a.winServiceBusy = false
			a.winServiceStatus = status
			a.unlockCredConfigured = credOK
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				a.startManagedAgent()
				return
			}
			a.showToast(tr("DeskPeer System Service enabled (lock screen & UAC supported)"), badgeSuccess)
		})
	}()
}

func (a *app) uninstallWindowsService() {
	if a.winServiceBusy {
		return
	}
	a.winServiceBusy = true
	go func() {
		serviceExe, err := windowsServiceExecutable()
		if err == nil {
			err = winlock.UninstallServiceElevated(serviceExe)
		}
		status := winlock.QueryServiceStatus()
		a.update(func() {
			a.winServiceBusy = false
			a.winServiceStatus = status
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			a.showToast(tr("DeskPeer System Service removed"), badgeNeutral)
			a.startManagedAgentWithReplaceMode("force")
		})
	}()
}
