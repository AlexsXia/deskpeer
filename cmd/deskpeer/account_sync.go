package main

import (
	"context"
	"log"
	"net/url"
	"runtime"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
)

func (a *app) initLocalUIPrefs(envURL string) {
	prefs := loadLocalPrefs()
	if strings.TrimSpace(envURL) != "" {
		prefs.ServerURL = strings.TrimSpace(envURL)
	}
	a.localPrefs = prefs
	a.accountPrefs = prefs.AccountPrefs
	a.releaseChannel = prefs.ReleaseChannel
	a.preConnectChannels = prefs.DefaultChannels
	if !prefs.AccountPrefs.DefaultTurn {
		a.transportMode = 0
	} else {
		a.transportMode = 1
	}
	a.serverURLInput = prefs.ServerURL
	if strings.TrimSpace(prefs.ServerURL) != "" && strings.TrimSpace(envURL) == "" {
		a.client = client.New(prefs.ServerURL)
	}
}

func (a *app) showToast(msg string, tone badgeTone) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	a.toastSeq++
	seq := a.toastSeq
	a.toastText = msg
	a.toastTone = tone
	go func() {
		time.Sleep(3200 * time.Millisecond)
		a.update(func() {
			if a.toastSeq == seq {
				a.toastText = ""
			}
		})
	}()
}

func (a *app) applyAccountPreferences(prefs client.AccountPreferences, persist bool) {
	resolved := ResolveThemePreset(prefs.ThemePreset)
	prefs.ThemePreset = resolved.ID
	if prefs.BitrateCapMbps < 4 || prefs.BitrateCapMbps > 50 {
		prefs.BitrateCapMbps = 24
	}
	if strings.TrimSpace(prefs.ColorMode) == "" {
		prefs.ColorMode = resolved.DefaultAppearance
	}
	if strings.TrimSpace(prefs.DefaultCodec) == "" {
		prefs.DefaultCodec = "auto"
	}

	a.accountPrefs = prefs
	a.localPrefs.AccountPrefs = prefs
	a.localPrefs.AutoLockOnDisconnect = prefs.AutoLockOnDisconnect
	a.localPrefs.DefaultChannels.Clipboard = prefs.DefaultAllowClipboard
	a.localPrefs.DefaultChannels.FileTransfer = prefs.DefaultAllowFiles
	a.preConnectChannels.Clipboard = prefs.DefaultAllowClipboard
	a.preConnectChannels.FileTransfer = prefs.DefaultAllowFiles
	if prefs.DefaultTurn {
		a.transportMode = 1
	} else {
		a.transportMode = 0
	}

	desiredAppearance := appearanceStringToMode(prefs.ColorMode)
	if a.appearance != desiredAppearance {
		a.setAppearance(desiredAppearance)
	}

	if persist {
		_ = saveLocalPrefs(a.localPrefs)
	}
}

func (a *app) syncAccountPreferences(ctx context.Context) {
	if a.user.ID == "" {
		return
	}
	resp, err := a.client.GetPreferences(ctx)
	if err != nil {
		if sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				resp, err = a.client.GetPreferences(ctx)
			}
		}
	}
	if err != nil {
		log.Printf("sync preferences: %v", err)
		return
	}
	a.update(func() {
		a.availablePresets = resp.AvailablePresets
		a.applyAccountPreferences(resp.Preferences, true)
	})
}

func (a *app) saveAccountPreferencesToServer(prefs client.AccountPreferences) {
	a.applyAccountPreferences(prefs, true)
	if a.user.ID == "" {
		a.showToast(tr("Saved locally (sign in to sync across devices)"), badgeAccent)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		resp, err := a.client.UpdatePreferences(ctx, prefs)
		if err != nil && sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				resp, err = a.client.UpdatePreferences(ctx, prefs)
			}
		}
		a.update(func() {
			if err != nil {
				a.showToast(tr("Saved locally; server sync failed"), badgeDanger)
				return
			}
			a.availablePresets = resp.AvailablePresets
			a.applyAccountPreferences(resp.Preferences, true)
			a.showToast(tr("Theme & layout synced to account"), badgeSuccess)
		})
	}()
}

func (a *app) pingSignalingNow() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		rtt, err := a.client.PingHealth(ctx)
		a.update(func() {
			if err != nil {
				a.signalOnline = false
				a.signalRTTMs = 0
				return
			}
			a.signalOnline = true
			ms := int(rtt.Milliseconds())
			if ms < 1 {
				ms = 1
			}
			a.signalRTTMs = ms
		})
	}()
}

func (a *app) startHealthMonitor() {
	a.pingSignalingNow()
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if a.quitting.Load() {
				return
			}
			a.pingSignalingNow()
		}
	}()
}

func (a *app) startAccountSync() {
	if a.user.ID == "" || a.session != nil || a.quitting.Load() {
		return
	}
	deviceID := a.currentIdentityDeviceID()
	if deviceID == "" {
		return
	}
	a.accountSyncMu.Lock()
	if a.accountSyncCancel != nil {
		a.accountSyncMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.accountSyncCancel = cancel
	a.accountSyncMu.Unlock()

	go a.runAccountSyncLoop(ctx, deviceID)
}

func (a *app) stopAccountSync() {
	a.accountSyncMu.Lock()
	cancel := a.accountSyncCancel
	a.accountSyncCancel = nil
	a.accountSyncMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *app) runAccountSyncLoop(ctx context.Context, deviceID string) {
	backoff := 2 * time.Second
	for ctx.Err() == nil && !a.quitting.Load() {
		if a.user.ID == "" || a.session != nil {
			return
		}
		if !a.client.AccessValid(time.Now(), sessionAccessMargin) {
			_ = a.refreshAccessToken(ctx)
		}
		ws, err := a.client.DialSignal(ctx)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		hello, err := protocol.NewEnvelope(protocol.TypeClientHello, "", deviceID, "", protocol.ClientHelloPayload{
			Platform:     runtime.GOOS,
			DeviceName:   localHostName() + " (sync)",
			Capabilities: []string{"preferences-sync", "presence"},
		})
		if err != nil || ws.Send(ctx, hello) != nil {
			_ = ws.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			continue
		}
		backoff = 2 * time.Second
		doneRead := make(chan struct{})
		go func() {
			<-ctx.Done()
			_ = ws.Close()
			close(doneRead)
		}()
		for ctx.Err() == nil {
			env, err := ws.Receive(ctx)
			if err != nil {
				break
			}
			a.handleAccountSyncEnvelope(env)
		}
		_ = ws.Close()
		<-doneRead
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *app) handleAccountSyncEnvelope(env protocol.Envelope) {
	switch env.Type {
	case protocol.TypePreferencesUpdate:
		var payload protocol.PreferencesUpdatePayload
		if err := env.DecodePayload(&payload); err != nil {
			return
		}
		prefs := client.AccountPreferences{
			ThemePreset:           payload.ThemePreset,
			ColorMode:             payload.ColorMode,
			DefaultCodec:          payload.DefaultCodec,
			BitrateCapMbps:        payload.BitrateCapMbps,
			DefaultTurn:           payload.DefaultTurn,
			AutoLockOnDisconnect:  payload.AutoLockOnDisconnect,
			DefaultAllowClipboard: payload.DefaultAllowClipboard,
			DefaultAllowFiles:     payload.DefaultAllowFiles,
			UpdatedAt:             payload.UpdatedAt,
		}
		a.update(func() {
			a.applyAccountPreferences(prefs, true)
			a.showToast(tr("Account theme preferences updated"), badgeAccent)
		})
	case protocol.TypePresenceUpdate:
		var p protocol.PresencePayload
		if err := env.DecodePayload(&p); err != nil {
			return
		}
		a.update(func() {
			for i := range a.devices {
				if a.devices[i].ID == p.DeviceID {
					a.devices[i].Online = p.Online
					if !p.Online {
						a.devices[i].LastSeenAt = time.Now().UTC().Format(time.RFC3339)
					}
					break
				}
			}
		})
	}
}

func (a *app) applyServerURL(raw string) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		a.showToast(tr("Enter a valid http:// or https:// server URL"), badgeDanger)
		return
	}
	a.stopAccountSync()
	a.client = client.New(trimmed)
	a.localPrefs.ServerURL = trimmed
	a.serverURLInput = trimmed
	_ = saveLocalPrefs(a.localPrefs)
	a.pingSignalingNow()
	a.showToast(tr("Signaling endpoint updated"), badgeSuccess)
}

func signalingHostLabel(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return "signal.syngnat.top"
	}
	return u.Host
}
