package protocol

import (
	"encoding/json"
	"testing"
)

func TestControlErrorCodeRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:    ControlError,
		Code:    ErrorCodeScreenPermission,
		Message: "permission required",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != ControlError || got.Code != ErrorCodeScreenPermission {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestControlVideoCodecRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:      ControlVideoStatus,
		Transport: "vp8-rtp",
		Codec:     VideoCodecVP8,
		Codecs:    []VideoCodec{VideoCodecVP9, VideoCodecVP8},
		Video:     &VideoSettings{FPS: 60, Width: 1920, Height: 1080, Codec: VideoCodecVP8},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Codec != VideoCodecVP8 || len(got.Codecs) != 2 || got.Video == nil || got.Video.Codec != VideoCodecVP8 {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestControlCursorRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:   ControlCursor,
		Cursor: "resize-nwse",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != ControlCursor || got.Cursor != "resize-nwse" {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestControlSystemActionAndPermissionsRoundTrip(t *testing.T) {
	if !IsValidSystemAction(SystemActionShowAllWindows) || !IsValidSystemAction(SystemActionShowDesktop) {
		t.Fatal("expected built-in system actions to be valid")
	}
	if IsValidSystemAction("unknown") {
		t.Fatal("unexpected validity for unknown system action")
	}

	actionPayload, err := json.Marshal(ControlMessage{
		Type:   ControlSystemAction,
		Action: SystemActionShowAllWindows,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotAction ControlMessage
	if err := json.Unmarshal(actionPayload, &gotAction); err != nil {
		t.Fatal(err)
	}
	if gotAction.Type != ControlSystemAction || gotAction.Action != SystemActionShowAllWindows {
		t.Fatalf("decoded action = %#v", gotAction)
	}

	perms := AllPermissions()
	permPayload, err := json.Marshal(ControlMessage{
		Type:          ControlPermissions,
		Permissions:   &perms,
		SystemActions: SupportedSystemActions(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotPerm ControlMessage
	if err := json.Unmarshal(permPayload, &gotPerm); err != nil {
		t.Fatal(err)
	}
	if len(gotPerm.SystemActions) != 2 || gotPerm.SystemActions[0] != SystemActionShowAllWindows || gotPerm.SystemActions[1] != SystemActionShowDesktop {
		t.Fatalf("decoded system_actions = %#v", gotPerm.SystemActions)
	}

	// Legacy permissions message without system_actions must still decode cleanly.
	var legacyPerm ControlMessage
	if err := json.Unmarshal([]byte(`{"type":"permissions","permissions":{"screen":true,"mouse":true,"keyboard":true}}`), &legacyPerm); err != nil {
		t.Fatal(err)
	}
	if legacyPerm.Permissions == nil || !legacyPerm.Permissions.Keyboard || len(legacyPerm.SystemActions) != 0 {
		t.Fatalf("decoded legacy permissions = %#v", legacyPerm)
	}
}

func TestMobileSystemActionsAndControlScreenOff(t *testing.T) {
	// Desktop SupportedSystemActions must remain unchanged (2 desktop actions).
	desktop := SupportedSystemActions()
	if len(desktop) != 2 || desktop[0] != SystemActionShowAllWindows || desktop[1] != SystemActionShowDesktop {
		t.Fatalf("SupportedSystemActions() = %#v", desktop)
	}

	rootless := SupportedMobileSystemActions(false)
	wantRootless := []string{
		SystemActionNavBack,
		SystemActionNavHome,
		SystemActionNavRecents,
		SystemActionNavNotifications,
		SystemActionNavQuickSettings,
		SystemActionScreenLock,
		SystemActionVolumeUp,
		SystemActionVolumeDown,
	}
	if len(rootless) != len(wantRootless) {
		t.Fatalf("rootless actions = %#v, want %#v", rootless, wantRootless)
	}
	for i, want := range wantRootless {
		if rootless[i] != want {
			t.Fatalf("rootless[%d] = %q, want %q", i, rootless[i], want)
		}
		if !IsValidSystemAction(want) {
			t.Fatalf("expected %q to be valid system action", want)
		}
	}

	privileged := SupportedMobileSystemActions(true)
	if len(privileged) != len(wantRootless)+3 {
		t.Fatalf("privileged actions len = %d, want %d (%#v)", len(privileged), len(wantRootless)+3, privileged)
	}
	for _, privAction := range []string{SystemActionPowerToggle, SystemActionScreenWake, SystemActionRotateScreen} {
		if !IsValidSystemAction(privAction) {
			t.Fatalf("expected privileged action %q to be valid", privAction)
		}
	}

	// ControlScreenOff + ErrorCodeScreenOffUnsupported + ScreenOffSupported/Active + MonitorInfo.Rotation round-trip.
	enabled := true
	rawOff, err := json.Marshal(ControlMessage{
		Type:    ControlScreenOff,
		Enabled: &enabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotOff ControlMessage
	if err := json.Unmarshal(rawOff, &gotOff); err != nil {
		t.Fatal(err)
	}
	if gotOff.Type != ControlScreenOff || gotOff.Enabled == nil || !*gotOff.Enabled {
		t.Fatalf("decoded screen.off = %#v", gotOff)
	}

	rawErr, err := json.Marshal(ControlMessage{
		Type:    ControlError,
		Code:    ErrorCodeScreenOffUnsupported,
		Message: "requires privileged host",
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotErr ControlMessage
	if err := json.Unmarshal(rawErr, &gotErr); err != nil {
		t.Fatal(err)
	}
	if gotErr.Code != ErrorCodeScreenOffUnsupported {
		t.Fatalf("decoded error code = %q, want %q", gotErr.Code, ErrorCodeScreenOffUnsupported)
	}

	perms := DefaultAttendedPermissions()
	rawPerm, err := json.Marshal(ControlMessage{
		Type:               ControlPermissions,
		Permissions:        &perms,
		SystemActions:      privileged,
		ScreenOffSupported: true,
		ScreenOffActive:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotPerm ControlMessage
	if err := json.Unmarshal(rawPerm, &gotPerm); err != nil {
		t.Fatal(err)
	}
	if !gotPerm.ScreenOffSupported || !gotPerm.ScreenOffActive || len(gotPerm.SystemActions) != len(privileged) {
		t.Fatalf("decoded mobile permissions = %#v", gotPerm)
	}

	rawMon, err := json.Marshal(ControlMessage{
		Type: ControlMonitors,
		Monitors: []MonitorInfo{
			{ID: 0, Name: "Android Display", Width: 1080, Height: 2400, RefreshRate: 120, Primary: true, Rotation: 90},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var gotMon ControlMessage
	if err := json.Unmarshal(rawMon, &gotMon); err != nil {
		t.Fatal(err)
	}
	if len(gotMon.Monitors) != 1 || gotMon.Monitors[0].Rotation != 90 {
		t.Fatalf("decoded monitor = %#v", gotMon.Monitors)
	}
}
