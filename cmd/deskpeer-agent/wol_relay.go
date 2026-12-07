package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/wol"
)

func extractWoLFlags(args []string) ([]string, bool, string, error) {
	out := make([]string, 0, len(args))
	wolRelay := false
	wolIface := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--wol-relay" || arg == "-wol-relay":
			wolRelay = true
		case arg == "--wol-iface" || arg == "-wol-iface":
			if i+1 >= len(args) {
				return nil, false, "", errors.New("--wol-iface requires an interface name (e.g. br-lan)")
			}
			wolIface = strings.TrimSpace(args[i+1])
			i++
		case strings.HasPrefix(arg, "--wol-iface="):
			wolIface = strings.TrimSpace(strings.TrimPrefix(arg, "--wol-iface="))
		case strings.HasPrefix(arg, "-wol-iface="):
			wolIface = strings.TrimSpace(strings.TrimPrefix(arg, "-wol-iface="))
		default:
			out = append(out, arg)
		}
	}
	return out, wolRelay, wolIface, nil
}

const (
	agentWoLRateLimit  = 12
	agentWoLRateWindow = time.Minute
)

func isWoLRelayMode() bool {
	return envFlag("DESKPEER_WOL_RELAY")
}

func wolRelayEnabled() bool {
	return !envFlag("DESKPEER_DISABLE_WOL_RELAY")
}

func agentWoLInterface() string {
	return strings.TrimSpace(os.Getenv("DESKPEER_WOL_IFACE"))
}

func (a *agent) desiredDeviceRole() string {
	if isWoLRelayMode() {
		return "wol_relay"
	}
	return "target"
}

func (a *agent) wolInterface() string {
	if a != nil && strings.TrimSpace(a.wolIface) != "" {
		return strings.TrimSpace(a.wolIface)
	}
	return agentWoLInterface()
}

func (a *agent) detectPrimaryMAC() string {
	if explicit := strings.TrimSpace(os.Getenv("DESKPEER_WOL_MAC")); explicit != "" {
		if norm, err := wol.NormalizeMAC(explicit); err == nil {
			return norm
		}
	}
	if isWoLRelayMode() {
		return ""
	}
	if a != nil && a.detectMACFn != nil {
		return a.detectMACFn()
	}
	return wol.DetectPrimaryMAC()
}

// maybeAutoReportMAC populates the device's MAC address on the control plane
// when no MAC is currently saved (or when DESKPEER_WOL_MAC is explicitly set),
// without ever overwriting a user's manually configured MAC address.
func (a *agent) maybeAutoReportMAC(ctx context.Context, dev client.Device) {
	if a == nil || a.client == nil || dev.ID == "" || isWoLRelayMode() {
		return
	}
	explicit := strings.TrimSpace(os.Getenv("DESKPEER_WOL_MAC"))
	existing := strings.TrimSpace(dev.MACAddress)
	if existing != "" && explicit == "" {
		return
	}
	mac := a.detectPrimaryMAC()
	if mac == "" || strings.EqualFold(existing, mac) {
		return
	}
	patchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if _, err := a.client.UpdateDevice(patchCtx, dev.ID, client.DevicePatch{MACAddress: &mac}); err != nil {
		if a.log != nil {
			a.log.Debug("auto-report device MAC skipped", "device_id", dev.ID, "mac", mac, "err", err)
		}
		return
	}
	if a.log != nil {
		a.log.Info("auto-reported device MAC address", "device_id", dev.ID, "mac", mac)
	}
}

func (a *agent) helloCapabilitiesForRun() []string {
	if isWoLRelayMode() {
		return []string{protocol.CapabilityWoLRelay}
	}
	helloCaps := []string{"screen", "input", "clipboard", "files", "audio-system", "audio-mic"}
	if isHeadlessAgentMode() {
		if hostSupportsRemoteShell() {
			helloCaps = []string{"terminal", "files", "clipboard"}
		} else {
			helloCaps = []string{"files", "clipboard"}
		}
	}
	return a.agentHelloCapabilities(helloCaps)
}

type wolRelayRateLimiter struct {
	mu    sync.Mutex
	times []time.Time
}

func (l *wolRelayRateLimiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-agentWoLRateWindow)
	kept := l.times[:0]
	for _, ts := range l.times {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	l.times = kept
	if len(l.times) >= agentWoLRateLimit {
		return false
	}
	l.times = append(l.times, now)
	return true
}

func (a *agent) handleWoLRequest(env protocol.Envelope) {
	if a == nil {
		return
	}
	var payload protocol.WoLRequestPayload
	if err := env.DecodePayload(&payload); err != nil {
		if a.log != nil {
			a.log.Warn("invalid wol.request payload", "err", err)
		}
		return
	}
	reply := protocol.WoLResultPayload{
		RequestID:      payload.RequestID,
		TargetDeviceID: payload.TargetDeviceID,
	}
	if !wolRelayEnabled() {
		reply.Error = "Wake-on-LAN relay is disabled on this device"
		a.sendWoLResult(reply)
		return
	}
	if !a.wolLimiter.allow(time.Now()) {
		reply.Error = "Wake-on-LAN relay rate limit exceeded"
		a.sendWoLResult(reply)
		return
	}
	broadcastAddr, err := wol.ValidateBroadcastAddr(payload.BroadcastAddr)
	if err != nil {
		reply.Error = err.Error()
		a.sendWoLResult(reply)
		return
	}
	wakeFn := a.wakeFn
	if wakeFn == nil {
		wakeFn = wol.WakeWithOptions
	}
	res, err := wakeFn(wol.WakeOptions{
		MACAddress:    payload.MACAddress,
		BroadcastAddr: broadcastAddr,
		Interface:     a.wolInterface(),
	})
	if err != nil {
		reply.Error = err.Error()
		if a.log != nil {
			a.log.Warn("wol relay failed", "request_id", payload.RequestID, "target_id", payload.TargetDeviceID, "mac", payload.MACAddress, "iface", a.wolInterface(), "err", err)
		}
	} else {
		reply.OK = true
		reply.Method = res.Method
		if a.log != nil {
			a.log.Info("wol relay dispatched", "request_id", payload.RequestID, "target_id", payload.TargetDeviceID, "target_name", payload.TargetName, "mac", res.MACAddress, "method", res.Method, "iface", a.wolInterface())
		}
	}
	a.sendWoLResult(reply)
}

func (a *agent) sendWoLResult(payload protocol.WoLResultPayload) {
	if a == nil || a.signalConn() == nil {
		return
	}
	env, err := protocol.NewEnvelope(protocol.TypeWoLResult, "", a.localDeviceID(), "", payload)
	if err != nil {
		return
	}
	_ = a.sendSignal(env)
}
