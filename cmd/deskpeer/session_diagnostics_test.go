package main

import (
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/clipboard"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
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

type failingClipboardBackend struct {
	err error
}

func (f failingClipboardBackend) Read() (clipboard.Kind, []byte, error) {
	return 0, nil, f.err
}

func (f failingClipboardBackend) Write(clipboard.Kind, []byte) error {
	return f.err
}

func TestSessionDiagnosticsCopyReportMatchesBetween12TAndN4(t *testing.T) {
	newSession := func(a *app, backend clipboard.Backend) *controllerSession {
		cs := &controllerSession{
			app:              a,
			id:               "9984d6564d0610bfd24427d66e6a7907",
			targetID:         "16d3eff12d1fac6ae63dff00d6160567",
			targetName:       "公司台式机",
			targetPlatform:   "windows",
			targetPublicKey:  "dGVzdC1wdWJsaWMta2V5LWZvci1kaWFnbm9zdGljcw==",
			activeVideoCodec: protocol.VideoCodecVP9,
			fitMode:          sessionFitContain,
			videoSettings: protocol.VideoSettings{
				Width:  2560,
				Height: 1440,
				FPS:    60,
			},
			bitmap:           ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2560, 1440))),
			clipboardBackend: backend,
			displayPanelFn:   func() capture.DisplayPanelInfo { return capture.DisplayPanelInfo{} },
			telemetry: session.TelemetrySnapshot{
				RTTMs:           12.1,
				JitterMs:        1.19,
				PacketsReceived: 10000,
				PacketsLost:     0,
				LocalCandidate:  "srflx 14.218.56.99:10290",
				RemoteCandidate: "srflx 120.235.65.34:7171",
			},
			bitrateMbps: 1.38,
			done:        make(chan struct{}),
		}
		cs.mediaConnected.Store(true)
		cs.firstFrameReady.Store(true)
		cs.videoChroma444Active.Store(true)
		cs.targetVideoFPSAtomic.Store(60)
		cs.hasMeasuredFPS.Store(true)
		cs.renderedFPS.Store(59)
		cs.decodedFPS.Store(62)
		cs.diagnosticsOpen.Store(true)
		a.session = cs
		a.sessions = []*controllerSession{cs}
		return cs
	}

	stripDynamicLines := func(md string) string {
		lines := strings.Split(md, "\n")
		out := make([]string, 0, len(lines))
		for _, ln := range lines {
			switch {
			case strings.HasPrefix(ln, "- **Generated At**:"):
				out = append(out, "- **Generated At**: <ts>")
			case strings.HasPrefix(ln, "- **Display Scale**:"):
				// N4 and 12T have slightly different chrome padding around the video stage,
				// so the live viewport scale percentage can differ by a couple points.
				out = append(out, "- **Display Scale**: <scale>")
			case strings.HasPrefix(ln, "- **Clarity Hint**:"):
				// On non-HiDPI platforms, Clarity Hint embeds the live scale percentage.
				out = append(out, "- **Clarity Hint**: <hint>")
			default:
				out = append(out, ln)
			}
		}
		return strings.Join(out, "\n")
	}

	for _, locale := range []string{"zh-Hans", "en"} {
		t.Run(locale, func(t *testing.T) {
			copied := make(map[string]string, 2)
			for _, preset := range []string{PresetID12T, PresetIDN4} {
				a := newTestWorkbenchApp(t, locale)
				a.accountPrefs.ThemePreset = preset
				clip := &fakeClipboardBackend{}
				cs := newSession(a, clip)

				tt := ui.NewTester(a.sessionView, 1280, 800)
				wantLabel := tr("Copy diagnostics")
				if !tt.HasText(wantLabel) {
					t.Fatalf("%s (%s) diagnostics drawer missing %q; texts=%v", preset, locale, wantLabel, tt.Texts())
				}
				if oldLabel := tr("Export Markdown Diagnostics"); oldLabel != wantLabel && tt.HasText(oldLabel) {
					t.Fatalf("%s (%s) diagnostics drawer still shows legacy %q", preset, locale, oldLabel)
				}
				if err := tt.Click(wantLabel); err != nil {
					t.Fatalf("%s (%s) click %q failed: %v", preset, locale, wantLabel, err)
				}

				_, _, writes := clip.stats()
				if len(writes) != 1 || writes[0].kind != clipboard.KindText {
					t.Fatalf("%s (%s) expected 1 text clipboard write, got %d", preset, locale, len(writes))
				}
				report := string(writes[0].data)
				for _, want := range []string{
					"# DeskPeer Session Diagnostics",
					"- **Session ID**: `9984d6564d0610bfd24427d66e6a7907`",
					"- **Target**: 公司台式机 (`16d3eff12d1fac6ae63dff00d6160567`, `windows`)",
					"- **Remote Ed25519 Fingerprint**:",
					"- **Transport**: P2P Direct",
					"- **Active Codec**: `VP9 4:4:4`",
					"- **Stream Resolution**: `2560x1440 @ 60 fps`",
					"- **Fit Mode**: `Fit`",
					"- **RTT / Jitter / Loss**: 12.1 ms / 1.19 ms / 0.00%",
					"- **Inbound Video Bitrate**: 1.38 Mbps",
					"- **Video FPS (Presented / Decoded)**: 59 / 62 fps",
					"- **Display Scale**:",
					"- **Selected ICE Pair**: `srflx 14.218.56.99:10290` <-> `srflx 120.235.65.34:7171`",
					"- **Generated At**:",
				} {
					if !strings.Contains(report, want) {
						t.Fatalf("%s (%s) copied diagnostics missing %q:\n%s", preset, locale, want, report)
					}
				}
				if cs.sessionToastText != tr("Diagnostics copied to clipboard") || cs.sessionToastTone != badgeSuccess {
					t.Fatalf("%s (%s) toast = (%q, %v), want (%q, %v)",
						preset, locale, cs.sessionToastText, cs.sessionToastTone, tr("Diagnostics copied to clipboard"), badgeSuccess)
				}
				copied[preset] = stripDynamicLines(report)
			}

			if copied[PresetIDN4] != copied[PresetID12T] {
				t.Fatalf("%s N4 copied diagnostics differs from 12T:\n--- N4 ---\n%s\n--- 12T ---\n%s",
					locale, copied[PresetIDN4], copied[PresetID12T])
			}
		})
	}

	// Clipboard write errors must surface a failure toast in both themes.
	for _, preset := range []string{PresetID12T, PresetIDN4} {
		t.Run("error_"+preset, func(t *testing.T) {
			a := newTestWorkbenchApp(t, "zh-Hans")
			a.accountPrefs.ThemePreset = preset
			cs := newSession(a, failingClipboardBackend{err: errors.New("clipboard unavailable")})

			tt := ui.NewTester(a.sessionView, 1280, 800)
			if err := tt.Click(tr("Copy diagnostics")); err != nil {
				t.Fatalf("%s click failed: %v", preset, err)
			}
			if cs.sessionToastText != tr("Copy failed") || cs.sessionToastTone != badgeDanger {
				t.Fatalf("%s error toast = (%q, %v), want (%q, %v)",
					preset, cs.sessionToastText, cs.sessionToastTone, tr("Copy failed"), badgeDanger)
			}
		})
	}
}
