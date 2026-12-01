package main

import (
	"context"
	"runtime"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
)

const guestCodeRefreshInterval = 8 * time.Minute

func (a *agent) runGuestCodeLoop(ctx context.Context, deviceID string, create func(context.Context) (client.GuestCode, error), triggers ...<-chan struct{}) {
	refresh := func() {
		codeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		result, err := create(codeCtx)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				a.log.Warn("create guest code", "err", err)
			}
			return
		}
		targetID := result.Target.ID
		if targetID == "" {
			targetID = a.localDeviceID()
		}
		if targetID == "" {
			targetID = deviceID
		}
		state := guestcode.State{
			Code:           result.Code,
			ExpiresAt:      result.ExpiresAt,
			TargetID:       targetID,
			TargetName:     deviceName(),
			TargetPlatform: runtime.GOOS,
			UpdatedAt:      time.Now().UTC().Unix(),
		}
		if err := guestcode.Save(guestcode.Path(), state); err != nil {
			a.log.Warn("save guest code", "err", err)
		}
	}
	var trigger <-chan struct{}
	if len(triggers) > 0 {
		trigger = triggers[0]
	}
	refresh()
	ticker := time.NewTicker(guestCodeRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-trigger:
			refresh()
		case <-ticker.C:
			refresh()
		}
	}
}
