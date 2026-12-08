package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/sessionstore"
	"syngnat.top/deskpeer/internal/winlock"
)

var (
	isWindowsServiceProcessRunningFn = func(_ *app) bool { return winlock.IsServiceRunning() }
	serviceSessionPathFn             = func() string { return winlock.ServiceSessionPath() }
	serviceAuthStatusPathFn          = func() string { return winlock.ServiceAuthStatusPath() }
	saveServiceSessionFn             = sessionstore.SaveSessionMachine
	windowsServiceSessionNeedsSyncFn = func(a *app) bool { return a.windowsServiceSessionNeedsSync() }

	errNeedDesktopRefreshRetry = errors.New("desktop access token refresh required")
)

func (a *app) setWinServiceSyncErr(err error) {
	if a == nil {
		return
	}
	msg := ""
	if err != nil {
		msg = strings.TrimSpace(err.Error())
	}
	a.winServiceSyncMu.Lock()
	a.winServiceSyncErr = msg
	a.winServiceSyncMu.Unlock()
}

func (a *app) getWinServiceSyncErr() string {
	if a == nil {
		return ""
	}
	a.winServiceSyncMu.Lock()
	msg := a.winServiceSyncErr
	a.winServiceSyncMu.Unlock()
	return msg
}

func (a *app) setWinServiceAuthExpired(expired bool) {
	if a == nil {
		return
	}
	a.winServiceSyncMu.Lock()
	a.winServiceAuthExpired = expired
	a.winServiceSyncMu.Unlock()
}

func (a *app) getWinServiceAuthExpired() bool {
	if a == nil {
		return false
	}
	a.winServiceSyncMu.Lock()
	expired := a.winServiceAuthExpired
	a.winServiceSyncMu.Unlock()
	return expired
}

func (a *app) refreshWinServiceAuthStatusFromDisk() {
	if a == nil {
		return
	}
	_, expired := winlock.ReadServiceAuthStatusForSession(serviceAuthStatusPathFn(), serviceSessionPathFn())
	a.setWinServiceAuthExpired(expired)
}

func (a *app) desktopSessionSnapshot(fallback sessionstore.Session) sessionstore.Session {
	var live sessionstore.Session
	if a != nil {
		if c := a.apiClient(); c != nil {
			access, refresh, exp := c.Session()
			if refresh != "" {
				live = sessionstore.Session{
					AccessToken:     access,
					RefreshToken:    refresh,
					AccessExpiresAt: exp.UTC(),
				}
			}
		}
	}
	if fallback.RefreshToken == "" {
		return live
	}
	if live.RefreshToken == "" {
		return fallback
	}
	if live.RefreshToken == fallback.RefreshToken {
		if live.AccessToken != "" && (fallback.AccessToken == "" || !fallback.AccessExpiresAt.After(live.AccessExpiresAt)) {
			return live
		}
		return fallback
	}
	return selectNewerSession(fallback, live)
}

func (a *app) windowsServiceSessionNeedsSync() bool {
	if a == nil {
		return false
	}
	if a.getWinServiceSyncErr() != "" {
		return true
	}
	sessPath := serviceSessionPathFn()
	existing, err := sessionstore.LoadSession(sessPath)
	hasExisting := err == nil
	_, authExpired := winlock.ReadServiceAuthStatusForSession(serviceAuthStatusPathFn(), sessPath)
	a.setWinServiceAuthExpired(authExpired)
	desktop := a.desktopSessionSnapshot(sessionstore.Session{})
	if desktop.RefreshToken == "" {
		if loaded, loadErr := sessionstore.LoadSession(sessionPath()); loadErr == nil {
			desktop = loaded
		}
	}
	return serviceSessionNeedsSync(existing, hasExisting, desktop, authExpired, false)
}

// ensureWindowsServiceSession ensures service-session.json holds an up-to-date
// independent session (via POST /api/v1/auth/agent-session, falling back to
// shared desktop credentials only when an older server returns 404/405).
// Callers holding a.refreshMu MUST pass allowDesktopRefresh=false.
func (a *app) ensureWindowsServiceSession(ctx context.Context, desktopSaved sessionstore.Session, force bool, allowDesktopRefresh bool) error {
	if a == nil {
		return nil
	}
	desktopSaved = a.desktopSessionSnapshot(desktopSaved)
	if desktopSaved.RefreshToken == "" {
		return nil
	}
	if allowDesktopRefresh {
		if c := a.apiClient(); c != nil && !c.AccessValid(time.Now(), sessionAccessMargin) {
			if refErr := a.refreshAccessToken(ctx); refErr != nil {
				err := fmt.Errorf("refresh desktop session for service sync: %w", refErr)
				a.setWinServiceSyncErr(err)
				return err
			}
			desktopSaved = a.desktopSessionSnapshot(sessionstore.Session{})
		}
	}

	writeOnce := func(retry401 bool) error {
		a.winServiceSyncOpMu.Lock()
		defer a.winServiceSyncOpMu.Unlock()

		sessPath := serviceSessionPathFn()
		statusPath := serviceAuthStatusPathFn()
		existing, svcErr := sessionstore.LoadSession(sessPath)
		hasExisting := svcErr == nil
		_, authExpired := winlock.ReadServiceAuthStatusForSession(statusPath, sessPath)
		if !serviceSessionNeedsSync(existing, hasExisting, desktopSaved, authExpired, force) {
			a.setWinServiceAuthExpired(authExpired)
			a.setWinServiceSyncErr(nil)
			return nil
		}

		c := a.apiClient()
		accessToken := ""
		if c != nil {
			accessToken = c.AccessToken()
		}
		if accessToken == "" && desktopSaved.AccessToken != "" && desktopSaved.AccessExpiresAt.After(time.Now().Add(sessionAccessMargin)) {
			accessToken = desktopSaved.AccessToken
		}

		var toSave sessionstore.Session
		useSharedFallback := false
		if c == nil || accessToken == "" {
			if retry401 {
				return errNeedDesktopRefreshRetry
			}
			return errors.New("issue independent service session: desktop access token unavailable")
		}
		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		agentSess, issueErr := c.IssueAgentSessionWithToken(reqCtx, accessToken)
		cancel()
		if issueErr == nil && agentSess.RefreshToken != "" {
			toSave = sessionstore.Session{
				AccessToken:     agentSess.AccessToken,
				RefreshToken:    agentSess.RefreshToken,
				AccessExpiresAt: agentSess.AccessExpiresAt.UTC(),
				Independent:     true,
			}
		} else if issueErr != nil {
			if retry401 && sessionInvalid(issueErr) {
				return errNeedDesktopRefreshRetry
			}
			if isAgentSessionEndpointUnsupported(issueErr) {
				useSharedFallback = true
			} else {
				return fmt.Errorf("issue independent service session: %w", issueErr)
			}
		} else {
			return errors.New("issue independent service session: empty refresh token returned")
		}

		if useSharedFallback {
			if !force && !authExpired && !shouldOverwriteServiceSession(desktopSaved, existing, hasExisting) {
				return nil
			}
			toSave = desktopSaved
			toSave.Independent = false
		}
		if err := saveServiceSessionFn(sessPath, toSave); err != nil {
			return fmt.Errorf("sync service session: %w", err)
		}
		_ = winlock.ClearServiceAuthStatus(statusPath)
		a.setWinServiceAuthExpired(false)
		a.setWinServiceSyncErr(nil)
		return nil
	}

	err := writeOnce(allowDesktopRefresh)
	if errors.Is(err, errNeedDesktopRefreshRetry) && allowDesktopRefresh {
		if refErr := a.forceRefreshAccessToken(ctx); refErr != nil {
			err = fmt.Errorf("refresh desktop session for service sync: %w", refErr)
		} else {
			desktopSaved = a.desktopSessionSnapshot(sessionstore.Session{})
			err = writeOnce(false)
		}
	}
	if err != nil {
		a.setWinServiceSyncErr(err)
	}
	return err
}
