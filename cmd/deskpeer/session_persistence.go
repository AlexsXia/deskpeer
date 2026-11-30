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

const sessionAccessMargin = 30 * time.Second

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
	}
}

func (a *app) clearSession() {
	if err := sessionstore.Clear(sessionPath()); err != nil {
		log.Printf("clear session: %v", err)
	}
}

func (a *app) refreshAccessToken(ctx context.Context) error {
	_, refresh, _ := a.client.Session()
	if refresh == "" {
		saved, err := sessionstore.LoadSession(sessionPath())
		if err != nil {
			return err
		}
		refresh = saved.RefreshToken
	}
	return a.refreshWithFallback(ctx, refresh)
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
	err := a.refreshStoredToken(ctx, refresh)
	if err == nil || !sessionInvalid(err) {
		return err
	}
	latest, loadErr := sessionstore.LoadSession(sessionPath())
	if loadErr == nil && latest.RefreshToken != "" && latest.RefreshToken != refresh {
		return a.refreshStoredToken(ctx, latest.RefreshToken)
	}
	return err
}

func (a *app) restoreSession() {
	saved, err := sessionstore.LoadSession(sessionPath())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("load session: %v", err)
		}
		return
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
			})
			log.Printf("restore session: %v", err)
			return
		}
		a.finishAuth(ctx, user)
	}()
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
