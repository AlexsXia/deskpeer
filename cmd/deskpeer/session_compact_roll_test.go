package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The live telemetry capsule must roll its digits with the same numeric
// ContentTransition the diagnostics metric wells use; static action labels
// (Display, Disconnect, Close tab) must not, or pressing them would animate
// glyphs that never change (LESSONS L-028: only the changing characters move).
func TestCompactMetaRollOnlyAnimatesTelemetryDigits(t *testing.T) {
	if !compactMetaIsTelemetry("1440p · 30fps · P2P · RTT 14ms") {
		t.Fatal("telemetry label must be detected as telemetry")
	}
	if !compactMetaIsTelemetry("1440p · 30fps · P2P") {
		t.Fatal("telemetry label without latency yet must still be telemetry")
	}
	for _, static := range []string{"Display", "Disconnect", "Close tab", "Retry via TURN", "Diagnostics"} {
		if compactMetaIsTelemetry(static) {
			t.Fatalf("static action label %q must not get the odometer roll", static)
		}
	}
}

// pillTester renders one compact pill whose label the test can change between
// frames, mirroring how the session telemetry loop repaints new digits.
func pillTester(p palette, label *string) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		sessionCompactPillButton(c, p, nil, *label, "Diagnostics", false, false, false, false, nil)
	}, 640, 120)
}

// A frame after the latency digits change must be requested: that request is
// the odometer spring running. The same pill with a static label settles at
// once, proving the roll is opt-in per telemetry string.
func TestTelemetryPillRollsDigitsButStaticPillDoesNot(t *testing.T) {
	p := lightPalette(false, false)

	label := "1440p · 60fps · P2P · RTT 14ms"
	tt := pillTester(p, &label)
	tt.Frame()
	label = "1440p · 60fps · P2P · RTT 27ms"
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("telemetry pill requested no frame after its digits changed; the numeric roll is not attached")
	}
	for i := 0; i < 60; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	if tt.FramePending() {
		t.Fatal("telemetry pill never settled; the spring would repaint forever")
	}

	static := "Display"
	st := pillTester(p, &static)
	st.Frame()
	if st.FramePending() {
		t.Fatal("static action pill requested a frame with nothing changing")
	}
}
