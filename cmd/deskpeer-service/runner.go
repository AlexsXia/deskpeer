package main

import (
	"context"
	"log/slog"
	"time"
)

type sessionSource interface {
	ActiveSession() (uint32, bool, error)
}

type childProcess interface {
	Done() <-chan struct{}
	Kill() error
}

type processLauncher interface {
	Launch(sessionID uint32) (childProcess, error)
}

type sessionRunner struct {
	source       sessionSource
	launcher     processLauncher
	log          *slog.Logger
	pollInterval time.Duration
	restartDelay time.Duration
}

func (r *sessionRunner) Run(ctx context.Context) {
	if r.pollInterval <= 0 {
		r.pollInterval = 3 * time.Second
	}
	if r.restartDelay <= 0 {
		r.restartDelay = 5 * time.Second
	}
	logger := r.log
	if logger == nil {
		logger = slog.Default()
	}
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()
	var child childProcess
	var sessionID uint32
	var retryAt time.Time
	stopChild := func() {
		if child == nil {
			return
		}
		if err := child.Kill(); err != nil {
			logger.Warn("stop agent", "err", err)
		}
		child = nil
	}
	defer stopChild()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if child != nil {
				select {
				case <-child.Done():
					logger.Warn("agent exited; restarting")
					child = nil
					retryAt = now.Add(r.restartDelay)
				default:
				}
			}
			sid, ok, err := r.source.ActiveSession()
			if err != nil {
				logger.Warn("active session", "err", err)
				if child == nil {
					retryAt = now.Add(r.restartDelay)
				}
				continue
			}
			if !ok {
				stopChild()
				continue
			}
			if child != nil && sid != sessionID {
				logger.Info("active session changed", "old", sessionID, "new", sid)
				stopChild()
			}
			if child != nil {
				continue
			}
			if now.Before(retryAt) {
				continue
			}
			next, err := r.launcher.Launch(sid)
			if err != nil {
				logger.Warn("launch agent", "session", sid, "err", err)
				retryAt = now.Add(r.restartDelay)
				continue
			}
			child = next
			sessionID = sid
			logger.Info("agent launched", "session", sid)
		}
	}
}
