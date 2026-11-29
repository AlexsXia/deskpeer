package main

import "testing"

func TestNextVideoBitrateScale(t *testing.T) {
	cases := []struct {
		current  int
		fraction uint8
		want     int
	}{
		{100, 0, 100},
		{100, 21, 80},
		{80, 21, 60},
		{40, 21, 40},
		{40, 0, 45},
		{98, 0, 100},
		{0, 21, 80},
		{100, 10, 100},
	}
	for _, tc := range cases {
		if got := nextVideoBitrateScale(tc.current, tc.fraction); got != tc.want {
			t.Errorf("nextVideoBitrateScale(%d, %d) = %d, want %d", tc.current, tc.fraction, got, tc.want)
		}
	}
}
