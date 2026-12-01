package main

import (
	"context"
	"runtime"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/guestcode"
)

const (
	guestCodeRefreshInterval = 8 * time.Minute
	guestCodePollInterval    = 1 * time.Second
)

func (a *agent) runGuestCodeLoop(ctx context.Context, deviceID string, create func(context.Context) (client.GuestCode, error), triggers ...<-chan struct{}) {
	var auditLog []guestcode.AuditEvent
	refresh := func(reason string) {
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
			AuditEvents:    append([]guestcode.AuditEvent(nil), auditLog...),
		}
		if reason == "" {
			reason = "轮转 9 位临时访客码"
		}
		guestcode.AppendAuditEvent(&state, "rotate", reason)
		auditLog = state.AuditEvents
		if err := guestcode.Save(guestcode.Path(), state); err != nil {
			a.log.Warn("save guest code", "err", err)
		}
	}
	var trigger <-chan struct{}
	if len(triggers) > 0 {
		trigger = triggers[0]
	}
	refresh("初始化 9 位访客共享码")
	ticker := time.NewTicker(guestCodeRefreshInterval)
	defer ticker.Stop()
	poll := time.NewTicker(guestCodePollInterval)
	defer poll.Stop()
	rotatePath := guestcode.RotateRequestPath()
	for {
		select {
		case <-ctx.Done():
			return
		case <-trigger:
			refresh("信令重连刷新访客码")
		case <-ticker.C:
			refresh("8 分钟自动轮转")
		case <-poll.C:
			if guestcode.ConsumeRotateRequest(rotatePath) {
				refresh("手动立即轮转新码")
			}
		}
	}
}
