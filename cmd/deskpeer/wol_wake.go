package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/wol"
)

type wakeOutcome struct {
	LocalOK         bool
	LocalErr        error
	RelaysTried     int
	RelaysSucceeded int
	RelayNames      []string
	ServerErr       error
}

func (o wakeOutcome) Succeeded() bool {
	return o.LocalOK || o.RelaysSucceeded > 0
}

type wakeRelayCaller func(ctx context.Context, deviceID string, req client.WakeDeviceRequest) (client.WakeDeviceResponse, error)

func dispatchDeviceWake(
	ctx context.Context,
	d client.Device,
	localWakeFn func(mac, broadcast string) error,
	relayWakeFn wakeRelayCaller,
) wakeOutcome {
	if localWakeFn == nil {
		localWakeFn = wol.Wake
	}
	var out wakeOutcome
	var wg sync.WaitGroup
	var mu sync.Mutex

	wg.Add(1)
	go func() {
		defer wg.Done()
		err := localWakeFn(d.MACAddress, "")
		mu.Lock()
		out.LocalErr = err
		out.LocalOK = err == nil
		mu.Unlock()
	}()

	if relayWakeFn != nil && strings.TrimSpace(d.ID) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := relayWakeFn(ctx, d.ID, client.WakeDeviceRequest{MACAddress: d.MACAddress})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				// Older signaling servers without /wake return 404; fall back cleanly to local LAN WoL.
				var httpErr *client.HTTPError
				if !errors.As(err, &httpErr) || httpErr.Status != http.StatusNotFound {
					out.ServerErr = err
				}
				return
			}
			out.RelaysTried = resp.RelaysTried
			out.RelaysSucceeded = resp.RelaysSucceeded
			for _, r := range resp.Results {
				if r.OK {
					name := strings.TrimSpace(r.RelayDeviceName)
					if name == "" {
						name = shortID(r.RelayDeviceID)
					}
					out.RelayNames = append(out.RelayNames, name)
				}
			}
		}()
	}

	wg.Wait()
	return out
}

func formatWakeOutcomeToast(d client.Device, out wakeOutcome) (string, badgeTone) {
	if out.RelaysSucceeded > 0 {
		relayList := strings.Join(out.RelayNames, ", ")
		if relayList == "" {
			relayList = fmt.Sprintf("%d", out.RelaysSucceeded)
		}
		if out.LocalOK {
			return fmt.Sprintf("%s (%s · %s)", tr("Wake-on-LAN sent (local + relay)"), d.Name, relayList), badgeSuccess
		}
		return fmt.Sprintf("%s (%s · %s)", tr("Wake-on-LAN sent via relay"), d.Name, relayList), badgeSuccess
	}
	if out.LocalOK {
		if out.ServerErr != nil || (out.RelaysTried > 0 && out.RelaysSucceeded == 0) {
			return fmt.Sprintf("%s (%s)", tr("Sent local LAN wake only (remote relay failed)"), d.Name), badgeAccent
		}
		return fmt.Sprintf("%s (%s)", tr("Wake-on-LAN sent (local LAN)"), d.Name), badgeSuccess
	}
	if out.ServerErr != nil {
		return readableError(out.ServerErr), badgeDanger
	}
	if out.LocalErr != nil {
		return readableError(out.LocalErr), badgeDanger
	}
	return tr("Wake-on-LAN failed"), badgeDanger
}

func (a *app) callServerWakeDevice(ctx context.Context, deviceID string, req client.WakeDeviceRequest) (client.WakeDeviceResponse, error) {
	c := a.apiClient()
	if c == nil || c.AccessToken() == "" {
		return client.WakeDeviceResponse{}, nil
	}
	resp, err := c.WakeDevice(ctx, deviceID, req)
	if err != nil && sessionInvalid(err) {
		if refErr := a.refreshAccessToken(ctx); refErr == nil {
			resp, err = c.WakeDevice(ctx, deviceID, req)
		}
	}
	return resp, err
}

func (a *app) wakeSingleDevice(d client.Device) {
	signedIn := a.user.ID != ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		var relayFn wakeRelayCaller
		if signedIn {
			relayFn = a.callServerWakeDevice
		}
		out := dispatchDeviceWake(ctx, d, wol.Wake, relayFn)
		msg, tone := formatWakeOutcomeToast(d, out)
		a.update(func() { a.showToast(msg, tone) })
	}()
}

func (a *app) batchWakeOnLAN(devices []client.Device) {
	targets := make([]client.Device, 0)
	for _, d := range devices {
		if !d.Online && strings.TrimSpace(d.MACAddress) != "" && !isWoLRelayDevice(d) {
			targets = append(targets, d)
		}
	}
	if len(targets) == 0 {
		a.showToast(tr("No offline devices with configured MAC address"), badgeNeutral)
		return
	}
	signedIn := a.user.ID != ""
	go func() {
		var relayFn wakeRelayCaller
		if signedIn {
			relayFn = a.callServerWakeDevice
		}
		var (
			wg        sync.WaitGroup
			mu        sync.Mutex
			sem       = make(chan struct{}, 4)
			sent      int
			localOK   int
			relayed   int
			relayFail int
		)
		for _, target := range targets {
			d := target
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
				defer cancel()
				out := dispatchDeviceWake(ctx, d, wol.Wake, relayFn)
				mu.Lock()
				if out.Succeeded() {
					sent++
				}
				if out.LocalOK {
					localOK++
				}
				if out.RelaysSucceeded > 0 {
					relayed++
				} else if out.ServerErr != nil || out.RelaysTried > 0 {
					relayFail++
				}
				mu.Unlock()
			}()
		}
		wg.Wait()
		a.update(func() {
			if sent == 0 {
				a.showToast(tr("Wake-on-LAN failed"), badgeDanger)
				return
			}
			if relayed > 0 && localOK > 0 {
				a.showToast(fmt.Sprintf("%s (%d)", tr("Wake-on-LAN sent (local + relay)"), sent), badgeSuccess)
				return
			}
			if relayed > 0 {
				a.showToast(fmt.Sprintf("%s (%d)", tr("Wake-on-LAN sent via relay"), sent), badgeSuccess)
				return
			}
			if relayFail > 0 {
				a.showToast(fmt.Sprintf("%s (%d)", tr("Sent local LAN wake only (remote relay failed)"), sent), badgeAccent)
				return
			}
			a.showToast(fmt.Sprintf("%s (%d)", tr("Wake-on-LAN sent (local LAN)"), sent), badgeSuccess)
		})
	}()
}
