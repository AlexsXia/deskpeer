package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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
	source          sessionSource
	launcher        processLauncher
	log             *slog.Logger
	pollInterval    time.Duration
	restartDelay    time.Duration
	configPath      string
	agentPath       string
	onActiveSession func(uint32)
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
	sessionPath := ""
	if r.configPath != "" {
		sessionPath = filepath.Join(filepath.Dir(r.configPath), "service-session.json")
	}
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()
	var child childProcess
	var sessionID uint32
	var retryAt time.Time
	var launchedAt time.Time
	var rapidFailures int
	lastConfigFP := ""
	lastAgentFP := ""
	lastSessionFP := ""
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
	rapidWindow := 15 * time.Second
	if candidate := 3 * r.restartDelay; candidate < rapidWindow {
		rapidWindow = candidate
	}
	maxBackoff := 12 * r.restartDelay
	if r.restartDelay >= time.Second && maxBackoff < 60*time.Second {
		maxBackoff = 60 * time.Second
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			var fp string
			if r.configPath != "" {
				fp = fileFingerprint(r.configPath)
				if lastConfigFP != "" && fp != "" && fp != lastConfigFP {
					logger.Info("service config changed; restarting agent")
					stopChild()
					rapidFailures = 0
					retryAt = time.Time{}
				}
			}
			var agentFP string
			if r.agentPath != "" {
				agentFP = fileFingerprint(r.agentPath)
				if lastAgentFP != "" && agentFP != "" && agentFP != lastAgentFP {
					logger.Info("service agent binary changed; restarting agent")
					stopChild()
					rapidFailures = 0
					retryAt = time.Time{}
				}
			}
			var sessionFP string
			if sessionPath != "" {
				sessionFP = fileFingerprint(sessionPath)
				if sessionFP != "" && sessionFP != lastSessionFP && (lastSessionFP != "" || rapidFailures > 0) {
					logger.Info("service session changed; restarting agent")
					stopChild()
					rapidFailures = 0
					retryAt = time.Time{}
				}
			}
			if child != nil {
				select {
				case <-child.Done():
					logger.Warn("agent exited; restarting")
					child = nil
					backoff := r.restartDelay
					if !launchedAt.IsZero() && now.Sub(launchedAt) < rapidWindow {
						shift := min(rapidFailures, 4)
						rapidFailures++
						backoff = r.restartDelay << shift
						if backoff > maxBackoff {
							backoff = maxBackoff
						}
					} else {
						rapidFailures = 0
					}
					retryAt = now.Add(backoff)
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
				rapidFailures = 0
				retryAt = time.Time{}
				continue
			}
			if r.onActiveSession != nil {
				r.onActiveSession(sid)
			}
			if child != nil && sid != sessionID {
				logger.Info("active session changed", "old", sessionID, "new", sid)
				stopChild()
				rapidFailures = 0
				retryAt = time.Time{}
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
			launchedAt = now
			sessionID = sid
			lastConfigFP = fp
			lastAgentFP = agentFP
			lastSessionFP = sessionFP
			logger.Info("agent launched", "session", sid)
		}
	}
}
