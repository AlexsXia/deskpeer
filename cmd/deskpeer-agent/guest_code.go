package main

import (
	"context"
	"runtime"
	"time"

	"syngnat.top/deskpeer/internal/guestcode"
)

const guestCodeRefreshInterval = 8 * time.Minute

func (a *agent) runGuestCodeLoop(ctx context.Context, deviceID string, authenticate func(context.Context) error) {
	refresh := func() {
		authCtx, authCancel := context.WithTimeout(ctx, 20*time.Second)
		err := authenticate(authCtx)
		authCancel()
		if err != nil {
			if ctx.Err() == nil {
				a.log.Warn("refresh agent auth for guest code", "err", err)
			}
			return
		}
		codeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		result, err := a.client.CreateGuestCode(codeCtx, deviceID)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				a.log.Warn("create guest code", "err", err)
			}
			return
		}
		state := guestcode.State{
			Code:           result.Code,
			ExpiresAt:      result.ExpiresAt,
			TargetID:       deviceID,
			TargetName:     deviceName(),
			TargetPlatform: runtime.GOOS,
			UpdatedAt:      time.Now().UTC().Unix(),
		}
		if err := guestcode.Save(guestcode.Path(), state); err != nil {
			a.log.Warn("save guest code", "err", err)
		}
	}
	refresh()
	ticker := time.NewTicker(guestCodeRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		}
	}
}
