package main

import (
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestBuildSessionStageStatusHiddenAfterFirstFrame(t *testing.T) {
	cs := &controllerSession{
		targetName: "Office-Mac",
		status:     "VP9 stream: 60 fps · 1920x1080",
	}
	cs.firstFrameReady.Store(true)

	got := buildSessionStageStatus(cs, "", "")
	if got.Visible {
		t.Fatalf("expected centered overlay hidden after first frame, got %+v", got)
	}
}

func TestBuildSessionStageStatusTransitionsBeforeFirstFrame(t *testing.T) {
	prevLocale := appLocale
	prevChosen := appChosenLocale
	appLocale = func() string { return "en-US" }
	appChosenLocale = func() string { return "en" }
	t.Cleanup(func() {
		appLocale = prevLocale
		appChosenLocale = prevChosen
	})

	t.Run("nil session uses app status during retry", func(t *testing.T) {
		got := buildSessionStageStatus(nil, "P2P direct connection blocked; retrying once automatically…", "")
		if !got.Visible || !got.ShowProgress {
			t.Fatalf("expected visible progressing overlay, got %+v", got)
		}
		if got.Title != "P2P direct connection blocked; retrying once automatically…" {
			t.Fatalf("Title = %q", got.Title)
		}
		if got.ActionLabel != "Cancel connection" {
			t.Fatalf("ActionLabel = %q, want Cancel connection", got.ActionLabel)
		}
	})

	t.Run("accepted status maps to prominent connecting card", func(t *testing.T) {
		cs := &controllerSession{
			targetName: "Studio-Mac",
			status:     "Accepted",
			forceRelay: true,
			pathLabel:  "relay ↔ srflx",
		}
		got := buildSessionStageStatus(cs, "", "")
		if !got.Visible || !got.ShowProgress {
			t.Fatalf("expected visible progressing overlay for Accepted, got %+v", got)
		}
		if got.TargetName != "Studio-Mac" || got.TransportTag != "TURN" || got.TransportTone != badgeAccent {
			t.Fatalf("unexpected header metadata: %+v", got)
		}
		if got.Title != "Request accepted" || got.Detail == "" {
			t.Fatalf("unexpected title/detail: %+v", got)
		}
		if got.PathLabel != "relay ↔ srflx" {
			t.Fatalf("PathLabel = %q, want relay ↔ srflx", got.PathLabel)
		}
	})

	t.Run("connected waiting for screen uses success tone", func(t *testing.T) {
		cs := &controllerSession{
			targetName: "Work-PC",
			status:     "Connected; waiting for screen…",
		}
		cs.mediaConnected.Store(true)
		got := buildSessionStageStatus(cs, "", "")
		if !got.Visible || !got.ShowProgress || got.StatusTone != badgeSuccess {
			t.Fatalf("expected visible success waiting overlay, got %+v", got)
		}
		if got.Title != "Connected — waiting for first video frame…" {
			t.Fatalf("Title = %q", got.Title)
		}
	})

	t.Run("remote warning switches card to danger and stops progress", func(t *testing.T) {
		cs := &controllerSession{
			targetName:         "Office-Mac",
			status:             "Connected; waiting for screen…",
			remoteWarningCode:  protocol.ErrorCodeScreenPermission,
			remoteWarning:      "Screen Recording access is required.",
			remoteWarningUntil: time.Now().Add(time.Minute),
		}
		cs.mediaConnected.Store(true)
		got := buildSessionStageStatus(cs, "", "")
		if !got.Visible || got.ShowProgress || got.StatusTone != badgeDanger {
			t.Fatalf("expected danger non-progress overlay on remote warning, got %+v", got)
		}
		if got.Warning == "" {
			t.Fatalf("expected warning text populated, got %+v", got)
		}
	})

	t.Run("disconnected session shows close action without spinner", func(t *testing.T) {
		cs := &controllerSession{
			targetName: "Office-Mac",
			status:     "Closed by peer",
		}
		got := buildSessionStageStatus(cs, "", "")
		if !got.Visible || got.ShowProgress || got.StatusTone != badgeDanger {
			t.Fatalf("expected danger terminal overlay, got %+v", got)
		}
		if got.ActionLabel != "Close window" {
			t.Fatalf("ActionLabel = %q, want Close window", got.ActionLabel)
		}
	})
}
