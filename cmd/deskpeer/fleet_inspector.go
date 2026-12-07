package main

import (
	"context"
	"net"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
)

func (a *app) syncFleetInspectorFields(dev client.Device) {
	policy := dev.AuthPolicy
	if policy == "" {
		policy = "trusted"
	}
	codec := dev.PreferredCodec
	if codec == "" {
		codec = "auto"
	}
	if a.fleetInspectorSyncedID != dev.ID {
		a.fleetInspectorSyncedID = dev.ID
		a.fleetInspectorGroup = dev.GroupName
		a.fleetInspectorMAC = dev.MACAddress
		a.fleetInspectorPolicy = policy
		a.fleetInspectorCodec = codec
		a.fleetInspectorSyncedGroup = dev.GroupName
		a.fleetInspectorSyncedMAC = dev.MACAddress
		a.fleetInspectorSyncedPolicy = policy
		a.fleetInspectorSyncedCodec = codec
		a.unattendedPassword = ""
		a.sessionAuthErr = ""
		return
	}
	// Preserve unsaved user edits while syncing newly auto-reported or externally updated fields.
	if a.fleetInspectorGroup == a.fleetInspectorSyncedGroup {
		a.fleetInspectorGroup = dev.GroupName
	}
	if a.fleetInspectorMAC == a.fleetInspectorSyncedMAC {
		a.fleetInspectorMAC = dev.MACAddress
	}
	if a.fleetInspectorPolicy == a.fleetInspectorSyncedPolicy {
		a.fleetInspectorPolicy = policy
	}
	if a.fleetInspectorCodec == a.fleetInspectorSyncedCodec {
		a.fleetInspectorCodec = codec
	}
	a.fleetInspectorSyncedGroup = dev.GroupName
	a.fleetInspectorSyncedMAC = dev.MACAddress
	a.fleetInspectorSyncedPolicy = policy
	a.fleetInspectorSyncedCodec = codec
}

func (a *app) toggleDeviceFavorite(device client.Device) {
	if a.user.ID == "" {
		return
	}
	next := !device.Favorite
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c := a.apiClient()
		updated, err := c.UpdateDevice(ctx, device.ID, client.DevicePatch{Favorite: &next})
		if err != nil && sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				updated, err = c.UpdateDevice(ctx, device.ID, client.DevicePatch{Favorite: &next})
			}
		}
		a.update(func() {
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			for i := range a.devices {
				if a.devices[i].ID == updated.ID {
					a.devices[i] = updated
					break
				}
			}
		})
	}()
}

func (a *app) saveDeviceMetadata(deviceID string) bool {
	if a.fleetInspectorSaving || a.user.ID == "" {
		return false
	}
	group := strings.TrimSpace(a.fleetInspectorGroup)
	mac := strings.TrimSpace(a.fleetInspectorMAC)
	if mac != "" {
		if _, err := net.ParseMAC(mac); err != nil {
			a.showToast(tr("Enter a valid MAC address (e.g. AA:BB:CC:DD:EE:FF)"), badgeDanger)
			return false
		}
	}
	policy := strings.TrimSpace(a.fleetInspectorPolicy)
	codec := strings.TrimSpace(a.fleetInspectorCodec)
	a.fleetInspectorSaving = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c := a.apiClient()
		patch := client.DevicePatch{
			GroupName:      &group,
			MACAddress:     &mac,
			AuthPolicy:     &policy,
			PreferredCodec: &codec,
		}
		updated, err := c.UpdateDevice(ctx, deviceID, patch)
		if err != nil && sessionInvalid(err) {
			if refErr := a.refreshAccessToken(ctx); refErr == nil {
				updated, err = c.UpdateDevice(ctx, deviceID, patch)
			}
		}
		a.update(func() {
			a.fleetInspectorSaving = false
			if err != nil {
				a.showToast(readableError(err), badgeDanger)
				return
			}
			for i := range a.devices {
				if a.devices[i].ID == updated.ID {
					a.devices[i] = updated
					break
				}
			}
			if a.fleetInspectorEditing == updated.ID {
				a.fleetInspectorEditing = ""
			}
			if a.fleetInspectorSyncedID == updated.ID {
				a.fleetInspectorSyncedID = ""
				a.syncFleetInspectorFields(updated)
			}
			a.showToast(tr("Device metadata saved"), badgeSuccess)
		})
	}()
	return true
}
