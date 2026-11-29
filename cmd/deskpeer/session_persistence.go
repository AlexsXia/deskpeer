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

func sessionPath() string {
	return sessionstore.DefaultPath()
}

func (a *app) persistSession() {
	_, refresh := a.client.Tokens()
	if refresh == "" {
		return
	}
	if err := sessionstore.Save(sessionPath(), refresh); err != nil {
		log.Printf("save session: %v", err)
	}
}

func (a *app) clearSession() {
	if err := sessionstore.Clear(sessionPath()); err != nil {
		log.Printf("clear session: %v", err)
	}
}

func (a *app) refreshAccessToken(ctx context.Context) error {
	if token, err := sessionstore.Load(sessionPath()); err == nil {
		a.client.SetTokens("", token)
	}
	if err := a.client.Refresh(ctx); err != nil {
		return err
	}
	if _, refresh := a.client.Tokens(); refresh != "" {
		if err := sessionstore.Save(sessionPath(), refresh); err != nil {
			log.Printf("save refreshed session: %v", err)
		}
	}
	return nil
}

func (a *app) restoreSession() {
	token, err := sessionstore.Load(sessionPath())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("load session: %v", err)
			_ = sessionstore.Clear(sessionPath())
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
		user, err := a.restoreTokens(ctx, token)
		if err != nil {
			if sessionInvalid(err) {
				_ = sessionstore.Clear(sessionPath())
			}
			a.client.SetTokens("", "")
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

func (a *app) restoreTokens(ctx context.Context, token string) (client.User, error) {
	a.client.SetTokens("", token)
	if err := a.client.Refresh(ctx); err != nil {
		return client.User{}, err
	}
	_, refresh := a.client.Tokens()
	if refresh != "" {
		if err := sessionstore.Save(sessionPath(), refresh); err != nil {
			log.Printf("save refreshed session: %v", err)
		}
	}
	user, err := a.client.Me(ctx)
	if err != nil {
		return client.User{}, err
	}
	return user, nil
}

func sessionInvalid(err error) bool {
	var httpErr *client.HTTPError
	return errors.As(err, &httpErr) && (httpErr.Status == 400 || httpErr.Status == 401)
}
