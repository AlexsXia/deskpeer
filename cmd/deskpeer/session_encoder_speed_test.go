package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestDesktopEncoderSpeedChoicePersistsAndPropagatesToVideoSettings(t *testing.T) {
	t.Setenv("DESKPEER_UI_PREFS_PATH", filepath.Join(t.TempDir(), "ui-prefs.json"))
	origLocale := appLocale
	appLocale = func() string { return "zh-Hans" }
	t.Cleanup(func() { appLocale = origLocale })
	a := &app{localPrefs: defaultLocalUIPrefs()}
	cs := &controllerSession{
		app:               a,
		videoFPSIndex:     protocol.FPSIndex(60),
		resolutionPresets: protocol.ResolutionPresets(1920, 1080),
		videoSettings:     protocol.VideoSettings{EncoderSpeedActive: protocol.EncoderSpeedQuality},
	}

	// Default is auto (index 0), omitted on the wire.
	if got := desktopEncoderSpeedIndex(cs.encoderSpeed); got != 0 {
		t.Fatalf("default index = %d, want 0", got)
	}
	vset, ok := cs.currentVideoSettings()
	if !ok || vset.EncoderSpeed != "" {
		t.Fatalf("default video settings = (%+v, %v), want empty EncoderSpeed", vset, ok)
	}

	var st uibridge.SessionState
	ui.NewTester(func(c *ui.Context) {
		st = a.buildN4SessionState(c, cs, sessionStageStatus{})
	}, 800, 600)
	// Bridge exposes the agent-reported active level when Auto is selected.
	if st.SelectedEncoderSpeedIdx != 0 || st.ActiveEncoderSpeedLabel == "" || len(st.EncoderSpeedOptions) != 4 {
		t.Fatalf("bridge auto state = (idx=%d, active=%q, opts=%v), want (0, non-empty, len 4)", st.SelectedEncoderSpeedIdx, st.ActiveEncoderSpeedLabel, st.EncoderSpeedOptions)
	}

	// Switching to Quality (1) updates session, local pref, and wire payload.
	cs.applyEncoderSpeedChoice(1)
	if cs.encoderSpeed != protocol.EncoderSpeedQuality {
		t.Fatalf("cs.encoderSpeed = %q, want quality", cs.encoderSpeed)
	}
	if a.localPrefs.EncoderSpeed != protocol.EncoderSpeedQuality {
		t.Fatalf("localPrefs.EncoderSpeed = %q, want quality", a.localPrefs.EncoderSpeed)
	}
	vset, ok = cs.currentVideoSettings()
	if !ok || vset.EncoderSpeed != protocol.EncoderSpeedQuality {
		t.Fatalf("quality video settings = (%+v, %v), want quality", vset, ok)
	}
	// When manually selected, active pill is hidden.
	ui.NewTester(func(c *ui.Context) {
		st = a.buildN4SessionState(c, cs, sessionStageStatus{})
	}, 800, 600)
	if st.SelectedEncoderSpeedIdx != 1 || st.ActiveEncoderSpeedLabel != "" {
		t.Fatalf("bridge manual state = (idx=%d, active=%q), want (1, empty)", st.SelectedEncoderSpeedIdx, st.ActiveEncoderSpeedLabel)
	}

	// Switching to Smooth (3) maps to "fast".
	actions := a.buildN4SessionActions(cs)
	actions.SetEncoderSpeedIdx(3)
	if cs.encoderSpeed != protocol.EncoderSpeedFast {
		t.Fatalf("after action SetEncoderSpeedIdx(3) = %q, want fast", cs.encoderSpeed)
	}

	// Reload from disk preserves normalized preference.
	reloaded := loadLocalPrefs()
	if reloaded.EncoderSpeed != protocol.EncoderSpeedFast {
		t.Fatalf("reloaded local pref EncoderSpeed = %q, want fast", reloaded.EncoderSpeed)
	}

	// Switching back to Auto (0) clears wire value.
	actions.SetEncoderSpeedIdx(0)
	if cs.encoderSpeed != "" || a.localPrefs.EncoderSpeed != "" {
		t.Fatalf("after reset to auto: session=%q pref=%q, want empty", cs.encoderSpeed, a.localPrefs.EncoderSpeed)
	}
}
