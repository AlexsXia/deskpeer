package main

import (
	"encoding/json"
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestResolveSessionMonitorDefaultsToPrimaryAndSyncsLegacyAgent(t *testing.T) {
	display2Primary := []protocol.MonitorInfo{
		{ID: 0, Name: "Display 1", Width: 1920, Height: 1080, Primary: false},
		{ID: 1, Name: "Display 2", Width: 2560, Height: 1440, Primary: true},
	}

	// New agent reports monitor_id=1 (primary) -> select 1 with no extra monitor.select.
	if sel, req := resolveSessionMonitor(display2Primary, -1, 1); sel != 1 || req {
		t.Fatalf("new agent primary display 2: got (%d, %v), want (1, false)", sel, req)
	}
	// Legacy agent omits monitor_id (0) while Display 2 is primary -> select 1 and request monitor.select.
	if sel, req := resolveSessionMonitor(display2Primary, -1, 0); sel != 1 || !req {
		t.Fatalf("legacy agent primary display 2: got (%d, %v), want (1, true)", sel, req)
	}
	// User explicitly switched to Display 1 -> keep Display 1.
	if sel, req := resolveSessionMonitor(display2Primary, 0, 1); sel != 0 || req {
		t.Fatalf("explicit display 1 selection: got (%d, %v), want (0, false)", sel, req)
	}
	// Stale selection -> fall back to primary Display 2.
	if sel, req := resolveSessionMonitor(display2Primary, 7, 1); sel != 1 || req {
		t.Fatalf("stale selection fallback: got (%d, %v), want (1, false)", sel, req)
	}

	display1Primary := []protocol.MonitorInfo{
		{ID: 0, Name: "Display 1", Width: 1920, Height: 1080, Primary: true},
		{ID: 1, Name: "Display 2", Width: 2560, Height: 1440, Primary: false},
	}
	if sel, req := resolveSessionMonitor(display1Primary, -1, 0); sel != 0 || req {
		t.Fatalf("display 1 primary: got (%d, %v), want (0, false)", sel, req)
	}
}

func TestTransientDesktopUnavailableDoesNotStopDecoderAndClearsOnFrame(t *testing.T) {
	origLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = origLocale })

	cases := []struct {
		name string
		code protocol.ErrorCode
		msg  string
	}{
		{
			name: "new_desktop_unavailable_code",
			code: protocol.ErrorCodeDesktopUnavailable,
			msg:  "Remote desktop is temporarily unavailable (UAC or lock screen). Waiting to resume...",
		},
		{
			name: "legacy_v0_0_55_video_failed_transient_message",
			code: protocol.ErrorCodeVideo,
			msg:  "Remote desktop is temporarily unavailable (UAC or lock screen). Waiting to resume...",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := &controllerSession{
				selectedMonitor: -1,
				targetName:      "Office-Win",
				status:          "Connected; waiting for screen…",
			}
			payload, err := json.Marshal(protocol.ControlMessage{
				Type:    protocol.ControlError,
				Code:    tc.code,
				Message: tc.msg,
			})
			if err != nil {
				t.Fatal(err)
			}
			cs.handleControl(payload)

			if cs.videoFallbackPending.Load() {
				t.Fatal("transient desktop unavailable warning must NOT stop video decoder / set videoFallbackPending")
			}
			warnCode, warnMsg := cs.activeRemoteWarning()
			if warnCode != protocol.ErrorCodeDesktopUnavailable || warnMsg == "" {
				t.Fatalf("activeRemoteWarning = (%q, %q), want non-empty desktop_unavailable warning", warnCode, warnMsg)
			}
			stage := buildSessionStageStatus(cs, "", "")
			if !stage.ShowProgress || stage.StatusTone == badgeDanger {
				t.Fatalf("stage status while waiting on lock/UAC = %+v, want progress kept active (not session-ended error)", stage)
			}

			// As soon as a video frame renders, the transient warning clears.
			cs.clearTransientDesktopWarningIfActive()
			if code, msg := cs.activeRemoteWarning(); code != "" || msg != "" {
				t.Fatalf("expected transient warning cleared after frame render, got (%q, %q)", code, msg)
			}
		})
	}
}

func TestFatalVideoErrorStillStopsDecoder(t *testing.T) {
	origLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = origLocale })

	cs := &controllerSession{selectedMonitor: 0}
	payload, err := json.Marshal(protocol.ControlMessage{
		Type:    protocol.ControlError,
		Code:    protocol.ErrorCodeVideo,
		Message: "RTP screen video failed: encoder unavailable",
	})
	if err != nil {
		t.Fatal(err)
	}
	cs.handleControl(payload)
	if !cs.videoFallbackPending.Load() {
		t.Fatal("genuine fatal video_failed must still set videoFallbackPending")
	}
}
