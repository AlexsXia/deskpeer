package main

import "testing"

func TestUpdateProgressClamps(t *testing.T) {
	a := &app{}
	a.updates.downloaded = 5
	a.updates.total = 10
	if got := a.updateProgress(); got != 0.5 {
		t.Fatalf("updateProgress() = %v, want 0.5", got)
	}
	a.updates.downloaded = 20
	if got := a.updateProgress(); got != 1 {
		t.Fatalf("updateProgress() = %v, want 1", got)
	}
	a.updates.total = 0
	if got := a.updateProgress(); got != 0 {
		t.Fatalf("updateProgress() = %v, want 0 for unknown total", got)
	}
}

func TestUpdateSize(t *testing.T) {
	if got := updateSize(0); got != "—" {
		t.Fatalf("updateSize(0) = %q", got)
	}
	if got := updateSize(1024 * 1024); got != "1.0 MB" {
		t.Fatalf("updateSize(1MiB) = %q", got)
	}
}
