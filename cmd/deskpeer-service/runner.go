package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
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
	configPath   string
	agentPath    string
}

func fileFingerprint(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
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
	lastConfigFP := ""
	lastAgentFP := ""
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
			var fp string
			if r.configPath != "" {
				fp = fileFingerprint(r.configPath)
				if child != nil && lastConfigFP != "" && fp != "" && fp != lastConfigFP {
					logger.Info("service config changed; restarting agent")
					stopChild()
					retryAt = time.Time{}
				}
			}
			var agentFP string
			if r.agentPath != "" {
				agentFP = fileFingerprint(r.agentPath)
				if child != nil && lastAgentFP != "" && agentFP != "" && agentFP != lastAgentFP {
					logger.Info("service agent binary changed; restarting agent")
					stopChild()
					retryAt = time.Time{}
				}
			}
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
			lastConfigFP = fp
			lastAgentFP = agentFP
			logger.Info("agent launched", "session", sid)
		}
	}
}
