//go:build darwin && cgo

package input

import "testing"

func TestDarwinScrollLinesPreservesSignAndClamps(t *testing.T) {
	cases := []struct {
		delta int32
		want  int32
	}{
		{delta: 0, want: 0},
		{delta: 60, want: 1},
		{delta: -60, want: -1},
		{delta: 120, want: 1},
		{delta: -240, want: -2},
		{delta: 10_000, want: 20},
		{delta: -10_000, want: -20},
	}
	for _, tc := range cases {
		if got := darwinScrollLines(tc.delta); got != tc.want {
			t.Errorf("darwinScrollLines(%d) = %d, want %d", tc.delta, got, tc.want)
		}
	}
	if got := darwinScrollPixels(120); got != 36 {
		t.Errorf("darwinScrollPixels(120) = %d, want 36", got)
	}
	if got := darwinScrollPixels(-2); got != -1 {
		t.Errorf("darwinScrollPixels(-2) = %d, want -1", got)
	}
}
