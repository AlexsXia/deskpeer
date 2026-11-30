//go:build darwin

package main

import "testing"

func TestMacAppBundleFromExecutable(t *testing.T) {
	tests := []struct {
		name       string
		executable string
		want       string
	}{
		{
			name:       "development app",
			executable: "/tmp/DeskPeer Dev.app/Contents/MacOS/DeskPeer Dev",
			want:       "/tmp/DeskPeer Dev.app",
		},
		{
			name:       "release app",
			executable: "/Applications/DeskPeer.app/Contents/MacOS/DeskPeer",
			want:       "/Applications/DeskPeer.app",
		},
		{
			name:       "raw executable",
			executable: "/tmp/deskpeer",
			want:       "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := macAppBundleFromExecutable(test.executable); got != test.want {
				t.Fatalf("bundle = %q, want %q", got, test.want)
			}
		})
	}
}
