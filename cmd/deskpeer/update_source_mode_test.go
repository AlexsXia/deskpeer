package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/updatecache"
)

// TestUpdateSourceModeIndexRoundTrip locks the three-way "Download source"
// segmented control to the persisted preference values. A mismatch here silently
// shows the wrong option selected (or pins GitHub when the user chose the
// mirror), so the mapping is asserted in both directions.
func TestUpdateSourceModeIndexRoundTrip(t *testing.T) {
	cases := []struct {
		mode string
		idx  int
	}{
		{"", 0},
		{updatecache.SourceAuto, 0},
		{updatecache.SourceMirror, 1},
		{updatecache.SourceGitHub, 2},
		{"banana", 0},
	}
	for _, tc := range cases {
		if got := updateSourceModeToIdx(tc.mode); got != tc.idx {
			t.Fatalf("updateSourceModeToIdx(%q) = %d, want %d", tc.mode, got, tc.idx)
		}
	}
	for idx, want := range map[int]string{
		0: updatecache.SourceAuto,
		1: updatecache.SourceMirror,
		2: updatecache.SourceGitHub,
		9: updatecache.SourceAuto,
	} {
		if got := updateSourceIdxToMode(idx); got != want {
			t.Fatalf("updateSourceIdxToMode(%d) = %q, want %q", idx, got, want)
		}
	}
}
