//go:build windows

package main

import "testing"

func TestProcessUsesPerMonitorDpiAwareness(t *testing.T) {
	if awareness := currentDpiAwareness(); awareness < 2 {
		t.Fatalf("DPI awareness = %d, want per-monitor (2)", awareness)
	}
}
