package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/store"
	"syngnat.top/deskpeer/internal/wol"
)

const (
	wolAttemptLimit    = 30
	wolAttemptWindow   = 5 * time.Minute
	maxWoLRelayFanout  = 8
	wolReplyTimeout    = 2500 * time.Millisecond
	wolSendTimeout     = 1500 * time.Millisecond
	maxWoLRelayIDLen   = 128
	maxWoLBroadcastLen = 64
)

type wakeDeviceRequest struct {
	MACAddress    string `json:"mac_address,omitempty"`
	BroadcastAddr string `json:"broadcast_addr,omitempty"`
	RelayDeviceID string `json:"relay_device_id,omitempty"`
}

type wakeRelayResultJSON struct {
	RelayDeviceID   string `json:"relay_device_id"`
	RelayDeviceName string `json:"relay_device_name,omitempty"`
	OK              bool   `json:"ok"`
	Method          string `json:"method,omitempty"`
	Error           string `json:"error,omitempty"`
}

type wakeDeviceResponse struct {
	TargetDeviceID  string                `json:"target_device_id"`
	MACAddress      string                `json:"mac_address"`
	RelaysTried     int                   `json:"relays_tried"`
	RelaysSucceeded int                   `json:"relays_succeeded"`
	Results         []wakeRelayResultJSON `json:"results"`
}

func validateWoLBroadcastAddr(raw string) (string, error) {
	return wol.ValidateBroadcastAddr(raw)
}

func (s *Server) handleWakeDevice(w http.ResponseWriter, r *http.Request) {
	user, _ := userFromContext(r.Context())
	if s.wolLimiter != nil && !s.wolLimiter.Allow("user:"+user.ID) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many wake requests; try again later")
		return
	}

	deviceID := strings.TrimSpace(r.PathValue("id"))
	if deviceID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "device id is required")
		return
	}

	var req wakeDeviceRequest
	if err := decodeJSON(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	req.RelayDeviceID = strings.TrimSpace(req.RelayDeviceID)
	if len(req.RelayDeviceID) > maxWoLRelayIDLen {
		writeError(w, http.StatusBadRequest, "invalid_request", "relay_device_id exceeds maximum length")
		return
	}
	broadcastAddr, err := validateWoLBroadcastAddr(req.BroadcastAddr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	target, err := s.store.GetDevice(r.Context(), deviceID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "device not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not load device")
		return
	}
	if target.UserID != user.ID {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}

	macInput := strings.TrimSpace(req.MACAddress)
	if macInput == "" {
		macInput = strings.TrimSpace(target.MACAddress)
	}
	if macInput == "" {
		writeError(w, http.StatusBadRequest, "missing_mac_address", "device has no MAC address configured")
		return
	}
	normMAC, err := wol.NormalizeMAC(macInput)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid MAC address format")
		return
	}

	relays := s.selectWoLRelays(r.Context(), user.ID, target, req.RelayDeviceID)
	if len(relays) == 0 {
		s.audit(r, user.ID, target.ID, "device.wake", `{"relays_tried":0}`)
		writeJSON(w, http.StatusOK, wakeDeviceResponse{
			TargetDeviceID: target.ID,
			MACAddress:     normMAC,
			RelaysTried:    0,
			Results:        []wakeRelayResultJSON{},
		})
		return
	}

	requestID := protocol.NewID()
	expectedIDs := make([]string, 0, len(relays))
	relayNames := make(map[string]string, len(relays))
	for _, rc := range relays {
		expectedIDs = append(expectedIDs, rc.deviceID)
		relayNames[rc.deviceID] = rc.deviceName
	}

	replyCh, cleanup := s.hub.registerWoLWaiter(requestID, expectedIDs)
	defer cleanup()

	payload := protocol.WoLRequestPayload{
		RequestID:      requestID,
		TargetDeviceID: target.ID,
		TargetName:     target.Name,
		MACAddress:     normMAC,
		BroadcastAddr:  broadcastAddr,
	}

	resultsByID := make(map[string]wakeRelayResultJSON, len(relays))
	var resultsMu sync.Mutex
	dispatched := 0
	var sendWG sync.WaitGroup
	for _, rc := range relays {
		relayClient := rc
		env, envErr := protocol.NewEnvelope(protocol.TypeWoLRequest, "", "", relayClient.deviceID, payload)
		if envErr != nil {
			continue
		}
		dispatched++
		sendWG.Add(1)
		go func() {
			defer sendWG.Done()
			sendCtx, cancel := context.WithTimeout(r.Context(), wolSendTimeout)
			defer cancel()
			if sendErr := relayClient.send(sendCtx, env); sendErr != nil {
				resultsMu.Lock()
				resultsByID[relayClient.deviceID] = wakeRelayResultJSON{
					RelayDeviceID:   relayClient.deviceID,
					RelayDeviceName: relayClient.deviceName,
					OK:              false,
					Error:           "failed to deliver wake command",
				}
				resultsMu.Unlock()
			}
		}()
	}
	sendWG.Wait()

	resultsMu.Lock()
	pending := dispatched - len(resultsByID)
	resultsMu.Unlock()

	if pending > 0 {
		timer := time.NewTimer(wolReplyTimeout)
		defer timer.Stop()
		for pending > 0 {
			select {
			case <-r.Context().Done():
				pending = 0
			case <-timer.C:
				pending = 0
			case rep := <-replyCh:
				resultsMu.Lock()
				if _, exists := resultsByID[rep.deviceID]; !exists {
					resultsByID[rep.deviceID] = wakeRelayResultJSON{
						RelayDeviceID:   rep.deviceID,
						RelayDeviceName: relayNames[rep.deviceID],
						OK:              rep.payload.OK,
						Method:          strings.TrimSpace(rep.payload.Method),
						Error:           strings.TrimSpace(rep.payload.Error),
					}
					pending--
				}
				resultsMu.Unlock()
			}
		}
	}

	out := make([]wakeRelayResultJSON, 0, len(relays))
	succeeded := 0
	resultsMu.Lock()
	for _, rc := range relays {
		res, ok := resultsByID[rc.deviceID]
		if !ok {
			res = wakeRelayResultJSON{
				RelayDeviceID:   rc.deviceID,
				RelayDeviceName: rc.deviceName,
				OK:              false,
				Error:           "relay response timed out",
			}
		}
		if res.OK {
			succeeded++
		}
		out = append(out, res)
	}
	resultsMu.Unlock()

	s.audit(r, user.ID, target.ID, "device.wake", `{"relays_tried":`+strconv.Itoa(len(out))+`,"relays_succeeded":`+strconv.Itoa(succeeded)+`}`)
	writeJSON(w, http.StatusOK, wakeDeviceResponse{
		TargetDeviceID:  target.ID,
		MACAddress:      normMAC,
		RelaysTried:     len(out),
		RelaysSucceeded: succeeded,
		Results:         out,
	})
}

func (s *Server) selectWoLRelays(ctx context.Context, userID string, target store.Device, requestedRelayID string) []*client {
	candidates := s.hub.onlineWoLRelays(userID, target.ID)
	if len(candidates) == 0 {
		return nil
	}
	if requestedRelayID != "" {
		for _, c := range candidates {
			if c.deviceID == requestedRelayID {
				return []*client{c}
			}
		}
		return nil
	}
	groupByID := make(map[string]string)
	targetGroup := strings.TrimSpace(target.GroupName)
	if targetGroup != "" && s.store != nil {
		if devices, err := s.store.ListDevices(ctx, userID); err == nil {
			for _, d := range devices {
				groupByID[d.ID] = strings.TrimSpace(d.GroupName)
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		ci, cj := candidates[i], candidates[j]
		ri := strings.EqualFold(ci.deviceRole, store.DeviceRoleWoLRelay)
		rj := strings.EqualFold(cj.deviceRole, store.DeviceRoleWoLRelay)
		if ri != rj {
			return ri
		}
		if targetGroup != "" {
			gi := strings.EqualFold(groupByID[ci.deviceID], targetGroup)
			gj := strings.EqualFold(groupByID[cj.deviceID], targetGroup)
			if gi != gj {
				return gi
			}
		}
		return ci.deviceID < cj.deviceID
	})
	if len(candidates) > maxWoLRelayFanout {
		candidates = candidates[:maxWoLRelayFanout]
	}
	return candidates
}

func (s *Server) handleWoLResult(_ context.Context, c *client, env protocol.Envelope) error {
	if c.deviceID == "" {
		return errors.New("send client.hello first")
	}
	if c.guest != nil || c.share != nil || c.user.ID == "" {
		return errors.New("wol.result requires signed-in device")
	}
	var payload protocol.WoLResultPayload
	if err := env.DecodePayload(&payload); err != nil {
		return err
	}
	s.hub.resolveWoLResult(c.deviceID, payload)
	return nil
}
