package main

import (
	"strings"
	"testing"
)

func TestLocalizedRTTLabelFollowsLocale(t *testing.T) {
	origLocale := appLocale
	t.Cleanup(func() { appLocale = origLocale })

	appLocale = func() string { return "zh-Hans" }
	if got := localizedRTTLabel("RTT 14ms"); got != "延迟 14ms" {
		t.Errorf("localizedRTTLabel(zh, RTT 14ms) = %q, want %q", got, "延迟 14ms")
	}

	appLocale = func() string { return "en" }
	if got := localizedRTTLabel("RTT 14ms"); got != "RTT 14ms" {
		t.Errorf("localizedRTTLabel(en, RTT 14ms) = %q, want unchanged", got)
	}
	// A bare label (no measured latency yet) must not produce a trailing space.
	if got := localizedRTTLabel("RTT"); got != "RTT" {
		t.Errorf("localizedRTTLabel(en, RTT) = %q, want %q", got, "RTT")
	}
}

// The compact meta string is parsed by splitCompactRTT/parseCompactRTTMillis and
// must stay ASCII inside uibridge.SessionState; only the rendered label is
// localized, otherwise a zh locale would break the latency bucket.
func TestCompactMetaStaysAsciiForParsing(t *testing.T) {
	if strings.ContainsAny(compactRTTSuffix, "延迟") {
		t.Fatalf("compactRTTSuffix must stay ASCII, got %q", compactRTTSuffix)
	}
	origLocale := appLocale
	t.Cleanup(func() { appLocale = origLocale })
	appLocale = func() string { return "zh-Hans" }
	main, rtt, ok := splitCompactRTT("1440p · 2fps · P2P · RTT 10ms")
	if !ok || rtt != "RTT 10ms" || parseCompactRTTMillis(rtt) != 10 {
		t.Fatalf("split/parse under zh locale = (%q, %q, %v), want ASCII parsing to survive", main, rtt, ok)
	}
}

func TestSplitCompactRTT(t *testing.T) {
	main, rtt, ok := splitCompactRTT("1440p · 30fps · P2P · RTT 14ms")
	if !ok || main != "1440p · 30fps · P2P" || rtt != "RTT 14ms" {
		t.Fatalf("splitCompactRTT = (%q, %q, %v), want (\"1440p · 30fps · P2P\", \"RTT 14ms\", true)", main, rtt, ok)
	}
	if _, _, ok := splitCompactRTT("1440p · 30fps · P2P"); ok {
		t.Error("splitCompactRTT reported latency before the first telemetry tick")
	}
	if main, _, ok := splitCompactRTT("1440p · 60fps · TURN · 4:4:4 · RTT 219ms"); !ok || !strings.Contains(main, "4:4:4") {
		t.Errorf("splitCompactRTT lost the 4:4:4 segment: main=%q ok=%t", main, ok)
	}
}

func TestParseCompactRTTMillis(t *testing.T) {
	cases := map[string]int{
		"RTT 14ms":  14,
		"RTT 219ms": 219,
		"14ms":      14,
		"RTT --":    0,
		"":          0,
	}
	for in, want := range cases {
		if got := parseCompactRTTMillis(in); got != want {
			t.Errorf("parseCompactRTTMillis(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestCompactRTTRangeBuckets(t *testing.T) {
	cases := []struct {
		ms   int
		want uint8
	}{
		{0, compactRTTNone},
		{-3, compactRTTNone},
		{1, compactRTTGood},
		{60, compactRTTGood},
		{61, compactRTTWarn},
		{120, compactRTTWarn},
		{121, compactRTTBad},
		{219, compactRTTBad},
	}
	for _, tc := range cases {
		if got := compactRTTRange(tc.ms); got != tc.want {
			t.Errorf("compactRTTRange(%d) = %d, want %d", tc.ms, got, tc.want)
		}
	}
}

func TestRTTToneColorUsesSemanticPalette(t *testing.T) {
	p := lightPalette(false, false)
	good := rttToneColor(p, 14)
	warn := rttToneColor(p, 90)
	bad := rttToneColor(p, 219)
	if good == warn || warn == bad || good == bad {
		t.Fatalf("latency tones collapse to one color: good=%v warn=%v bad=%v", good, warn, bad)
	}
	if good != p.Success {
		t.Errorf("14 ms should use the success tone, got %v", good)
	}
	if warn != p.Warning {
		t.Errorf("90 ms should use the warning tone, got %v", warn)
	}
	if bad != p.Danger {
		t.Errorf("219 ms should use the danger tone, got %v", bad)
	}
	if rttToneColor(p, 0) != p.TextMuted {
		t.Error("unmeasured latency should use the muted tone")
	}
}
