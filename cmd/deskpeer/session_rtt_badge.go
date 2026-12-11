package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/ui/desktop/motion"
)

// compactRTTSuffix separates the trailing latency segment ("RTT 14ms") from the
// compact session meta string so the top bar can paint it with a health color
// instead of the same neutral tone as resolution/FPS/transport.
const compactRTTSuffix = " · RTT "

// splitCompactRTT splits "1440p · 30fps · P2P · RTT 14ms" into the main label
// and the latency segment. ok is false when the meta carries no latency yet.
func splitCompactRTT(label string) (main, rtt string, ok bool) {
	idx := strings.LastIndex(label, compactRTTSuffix)
	if idx < 0 {
		return label, "", false
	}
	main = label[:idx]
	rtt = strings.TrimSpace(label[idx+len(compactRTTSuffix):])
	if rtt == "" {
		return label, "", false
	}
	return main, "RTT " + rtt, true
}

// parseCompactRTTMillis extracts the millisecond value from a "14ms" segment.
func parseCompactRTTMillis(rtt string) int {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rtt), "RTT "))
	trimmed = strings.TrimSuffix(trimmed, "ms")
	ms, err := strconv.Atoi(strings.TrimSpace(trimmed))
	if err != nil {
		return 0
	}
	return ms
}

// localizedRTTLabel renders the ASCII "RTT 14ms" segment with the localized
// latency word (zh: "延迟 14ms"). The wire/meta string stays ASCII so
// splitCompactRTT and parseCompactRTTMillis keep working in every locale.
func localizedRTTLabel(segment string) string {
	trimmed := strings.TrimSpace(segment)
	value := strings.TrimSpace(strings.TrimPrefix(trimmed, "RTT"))
	if value == "" {
		return tr("RTT")
	}
	return tr("RTT") + " " + value
}

// compactMetaIsTelemetry reports whether label is the live telemetry capsule
// ("1440p · 30fps · P2P · RTT 14ms") rather than a static action label such as
// "Display" or "Disconnect". Only telemetry re-renders new digits every second,
// so only it gets the odometer roll.
func compactMetaIsTelemetry(label string) bool {
	return strings.Contains(label, " · ")
}

// applyCompactMetaRoll rolls the digits of a telemetry label as they change,
// with the same numeric ContentTransition the diagnostics metric wells use
// (LESSONS L-027: motion comes from internal/ui/desktop/motion, never from an
// inline spring; L-028: only glyphs roll, the capsule never resizes or jumps).
// Static action labels stay still so pressing them has no phantom motion.
func applyCompactMetaRoll(el ui.Element, label string, reduceMotion bool) {
	if !compactMetaIsTelemetry(label) {
		return
	}
	motion.ApplyNumericTransition(el, reduceMotion)
}

// rttToneColor maps latency to a legibility-safe semantic color: <=60 ms is
// "direct and healthy", <=120 ms is usable but worth noticing, above that is a
// degraded path (usually a relay detour or a congested uplink).
func rttToneColor(p palette, ms int) ui.Color {
	switch compactRTTRange(ms) {
	case compactRTTGood:
		return p.Success
	case compactRTTWarn:
		return p.Warning
	case compactRTTBad:
		return p.Danger
	default:
		return p.TextMuted
	}
}

const (
	compactRTTNone uint8 = iota
	compactRTTGood
	compactRTTWarn
	compactRTTBad
)

// compactRTTRange buckets latency for both themes so the desktop 12T pill and
// the N4 keycap paint the same threshold with their own token colors.
func compactRTTRange(ms int) uint8 {
	switch {
	case ms <= 0:
		return compactRTTNone
	case ms <= 60:
		return compactRTTGood
	case ms <= 120:
		return compactRTTWarn
	default:
		return compactRTTBad
	}
}
