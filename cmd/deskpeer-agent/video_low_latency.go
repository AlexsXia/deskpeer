package main

import "context"

// lowLatencyCaptureKey is the context key carrying the session's low-latency
// preset down to the native capture pumps. A context value keeps the plumbing
// additive: every existing capture entry point keeps its signature, so the
// balanced default path stays byte-for-byte identical when the flag is absent.
type lowLatencyCaptureKey struct{}

// withLowLatencyCapture marks ctx as requesting damage-driven capture with only
// an interval/3 floor (P1 of the latency plan).
func withLowLatencyCapture(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, lowLatencyCaptureKey{}, true)
}

// lowLatencyCaptureRequested reports whether the capture pump should run in
// low-latency mode. Absent or false keeps today's balanced phase gate.
func lowLatencyCaptureRequested(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	on, _ := ctx.Value(lowLatencyCaptureKey{}).(bool)
	return on
}
