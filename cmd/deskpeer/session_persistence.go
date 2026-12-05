package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/sessionstore"
)

const (
	sessionAccessMargin   = 30 * time.Second
	sessionDiskRetryDelay = 200 * time.Millisecond
)

func sessionPath() string {
	return sessionstore.DefaultPath()
}

func (a *app) persistSession() {
	access, refresh, expiresAt := a.client.Session()
	if refresh == "" {
		return
	}
	saved := sessionstore.Session{RefreshToken: refresh}
	if access != "" && expiresAt.After(time.Now().Add(sessionAccessMargin)) {
		saved.AccessToken = access
		saved.AccessExpiresAt = expiresAt.UTC()
	}
	if err := sessionstore.SaveSession(sessionPath(), saved); err != nil {
		log.Printf("save session: %v", err)
		return
	}
	a.syncWindowsServiceSession(saved)
}

func (a *app) clearSession() {
	if err := sessionstore.Clear(sessionPath()); err != nil {
		log.Printf("clear session: %v", err)
	}
}

func (a *app) refreshAccessToken(ctx context.Context) error {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	if a.client.AccessValid(time.Now(), sessionAccessMargin) {
		return nil
	}
	_, refresh, _ := a.client.Session()
	if refresh == "" {
		saved, err := sessionstore.LoadSession(sessionPath())
		if err != nil {
			return err
		}
		refresh = saved.RefreshToken
	}
	return a.refreshWithFallbackLocked(ctx, refresh)
}

func (a *app) refreshStoredToken(ctx context.Context, refresh string) error {
	if refresh == "" {
		return errors.New("no refresh token")
	}
	a.client.SetSession("", refresh, time.Time{})
	if err := a.client.Refresh(ctx); err != nil {
		return err
	}
	a.persistSession()
	return nil
}

func (a *app) refreshWithFallback(ctx context.Context, refresh string) error {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	if a.client.AccessValid(time.Now(), sessionAccessMargin) {
		return nil
	}
	return a.refreshWithFallbackLocked(ctx, refresh)
}

func (a *app) loadSiblingSession() (sessionstore.Session, bool) {
	if a != nil && a.siblingSessionLoader != nil {
		return a.siblingSessionLoader()
	}
	return a.loadWindowsServiceSession()
}

func (a *app) refreshWithFallbackLocked(ctx context.Context, refresh string) error {
	currentAccess, currentRefresh, _ := a.client.Session()
	var latest sessionstore.Session
	hasLatest := false
	if loaded, loadErr := sessionstore.LoadSession(sessionPath()); loadErr == nil {
		latest = loaded
		hasLatest = true
		if adopted, adoptErr := a.tryAdoptDiskSession(ctx, latest, currentAccess); adoptErr != nil {
			return adoptErr
		} else if adopted {
			return nil
		}
		if latest.RefreshToken != "" && latest.RefreshToken != currentRefresh && refresh == currentRefresh {
			refresh = latest.RefreshToken
		}
	}
	var fallbackRefresh string
	if sibling, ok := a.loadSiblingSession(); ok {
		if adopted, adoptErr := a.tryAdoptDiskSession(ctx, sibling, currentAccess); adoptErr != nil {
			return adoptErr
		} else if adopted {
			a.persistSession()
			return nil
		}
		siblingNewer := !hasLatest || sibling.AccessExpiresAt.After(latest.AccessExpiresAt)
		if sibling.RefreshToken != "" && sibling.RefreshToken != refresh && (refresh == currentRefresh || (currentRefresh == "" && siblingNewer)) {
			fallbackRefresh = refresh
			refresh = sibling.RefreshToken
		}
	}
	err := a.refreshStoredToken(ctx, refresh)
	if err == nil || !sessionInvalid(err) {
		return err
	}
	seen := map[string]bool{refresh: true}
	for attempt := 0; attempt <= 3; attempt++ {
		if attempt > 0 {
			if waitErr := sleepSessionRetry(ctx, sessionDiskRetryDelay); waitErr != nil {
				return waitErr
			}
		}
		var candidates []sessionstore.Session
		if latestDisk, loadErr := sessionstore.LoadSession(sessionPath()); loadErr == nil && latestDisk.RefreshToken != "" {
			candidates = append(candidates, latestDisk)
		}
		if sibling, ok := a.loadSiblingSession(); ok && sibling.RefreshToken != "" {
			candidates = append(candidates, sibling)
		}
		if fallbackRefresh != "" {
			candidates = append(candidates, sessionstore.Session{RefreshToken: fallbackRefresh})
		}
		for _, cand := range candidates {
			if seen[cand.RefreshToken] {
				continue
			}
			seen[cand.RefreshToken] = true
			if adopted, adoptErr := a.tryAdoptDiskSession(ctx, cand, currentAccess); adoptErr != nil {
				return adoptErr
			} else if adopted {
				a.persistSession()
				return nil
			}
			if retryErr := a.refreshStoredToken(ctx, cand.RefreshToken); retryErr == nil || !sessionInvalid(retryErr) {
				return retryErr
			} else {
				err = retryErr
			}
		}
	}
	return err
}

func (a *app) tryAdoptDiskSession(ctx context.Context, latest sessionstore.Session, skipAccess string) (bool, error) {
	if latest.AccessToken == "" || latest.AccessToken == skipAccess {
		return false, nil
	}
	if !latest.AccessExpiresAt.After(time.Now().Add(sessionAccessMargin)) {
		return false, nil
	}
	a.client.SetSession(latest.AccessToken, latest.RefreshToken, latest.AccessExpiresAt)
	if _, err := a.client.Me(ctx); err != nil {
		if sessionInvalid(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func sleepSessionRetry(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (a *app) loadInitialRestoreSession() (sessionstore.Session, bool) {
	saved, err := sessionstore.LoadSession(sessionPath())
	if err == nil && saved.RefreshToken != "" {
		return saved, true
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("load session: %v", err)
	}
	if sibling, ok := a.loadSiblingSession(); ok && sibling.RefreshToken != "" {
		return sibling, true
	}
	return sessionstore.Session{}, false
}

func (a *app) restoreSession() bool {
	saved, ok := a.loadInitialRestoreSession()
	if !ok {
		return false
	}
	a.update(func() {
		a.busy = true
		a.status = "Restoring session…"
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		user, err := a.restoreSavedSession(ctx, saved)
		if err != nil {
			a.client.SetSession("", "", time.Time{})
			a.update(func() {
				a.busy = false
				a.status = "Not signed in"
				a.startManagedAgent()
			})
			log.Printf("restore session: %v", err)
			return
		}
		a.finishAuth(ctx, user)
	}()
	return true
}

func (a *app) restoreSavedSession(ctx context.Context, saved sessionstore.Session) (client.User, error) {
	if saved.AccessToken != "" && saved.AccessExpiresAt.After(time.Now().Add(sessionAccessMargin)) {
		a.client.SetSession(saved.AccessToken, saved.RefreshToken, saved.AccessExpiresAt)
		user, err := a.client.Me(ctx)
		if err == nil {
			return user, nil
		}
		if !sessionInvalid(err) {
			return client.User{}, err
		}
	}
	if sibling, ok := a.loadSiblingSession(); ok &&
		sibling.AccessToken != "" &&
		sibling.AccessToken != saved.AccessToken &&
		sibling.AccessExpiresAt.After(time.Now().Add(sessionAccessMargin)) {
		a.client.SetSession(sibling.AccessToken, sibling.RefreshToken, sibling.AccessExpiresAt)
		user, err := a.client.Me(ctx)
		if err == nil {
			a.persistSession()
			return user, nil
		}
		if !sessionInvalid(err) {
			return client.User{}, err
		}
	}
	return a.restoreTokens(ctx, saved.RefreshToken)
}

func (a *app) restoreTokens(ctx context.Context, token string) (client.User, error) {
	if err := a.refreshWithFallback(ctx, token); err != nil {
		return client.User{}, err
	}
	return a.client.Me(ctx)
}

func sessionInvalid(err error) bool {
	var httpErr *client.HTTPError
	return errors.As(err, &httpErr) && (httpErr.Status == 400 || httpErr.Status == 401)
}
