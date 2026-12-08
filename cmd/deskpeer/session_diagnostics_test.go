package main

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestClarityDiagnosticHintForState(t *testing.T) {
	stubTestLocale(t, "en")

	if got := clarityDiagnosticHintForState(false, 0, 100); got != "" {
		t.Fatalf("P2P at 100%% scale should have empty hint, got %q", got)
	}
	if got := clarityDiagnosticHintForState(false, 0, 65); !strings.Contains(got, "65%") {
		t.Fatalf("P2P at 65%% scale should mention 65%%, got %q", got)
	}
	if got := clarityDiagnosticHintForState(true, 2400, 100); !strings.Contains(got, "2.4 Mbps") || !strings.Contains(got, "4:4:4") {
		t.Fatalf("narrow TURN at 100%% scale should mention cap & 4:4:4, got %q", got)
	}
	if got := clarityDiagnosticHintForState(true, 2400, 65); !strings.Contains(got, "2.4 Mbps") || !strings.Contains(got, "65%") {
		t.Fatalf("narrow TURN + 65%% scale should mention both, got %q", got)
	}
	if got := formatRenderScaleLabel(65, 1238, 696); got != "65% (1238x696)" {
		t.Fatalf("formatRenderScaleLabel = %q, want 65%% (1238x696)", got)
	}
	if got := formatRenderScaleLabel(0, 0, 0); got != "—" {
		t.Fatalf("formatRenderScaleLabel(0) = %q, want —", got)
	}
}

func TestSessionDiagnosticsDrawerShowsScaleAndClarityHintIn12TAndN4(t *testing.T) {
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run(preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset

			cs := &controllerSession{
				app:              a,
				id:               "sess-clarity-diag",
				targetID:         "win-1",
				targetName:       "DESKTOP-TEST",
				targetPlatform:   "windows",
				forceRelay:       true,
				activeVideoCodec: protocol.VideoCodecAV1,
				videoSettings: protocol.VideoSettings{
					Width:  1920,
					Height: 1080,
					FPS:    60,
				},
				bitmap: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1920, 1080))),
				done:   make(chan struct{}),
			}
			cs.mediaConnected.Store(true)
			cs.firstFrameReady.Store(true)
			cs.videoRelayActive.Store(true)
			cs.diagnosticsOpen.Store(true)
			a.session = cs
			a.sessions = []*controllerSession{cs}

			tt := ui.NewTester(a.sessionView, 1238, 800)
			if !tt.HasText(tr("Display scale")) {
				t.Fatalf("%s diagnostics drawer missing %q; texts=%v", preset, tr("Display scale"), tt.Texts())
			}
			if !tt.HasText(tr("Clarity hint")) {
				t.Fatalf("%s diagnostics drawer missing %q; texts=%v", preset, tr("Clarity hint"), tt.Texts())
			}
			md := cs.diagnosticsMarkdownReport()
			if !strings.Contains(md, "**Clarity Hint**:") {
				t.Fatalf("markdown report missing clarity hint:\n%s", md)
			}
		})
	}
}
