package h264stream

import "testing"

func TestFmtpLineMatchesHardwareEncodingLevel(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		fps           int
		want          string
	}{
		{"1080p60", 1920, 1080, 60, "42e02a"},
		{"1440p60", 2560, 1440, 60, "42e033"},
		{"4k30", 3840, 2160, 30, "42e033"},
		{"4k60", 3840, 2160, 60, "42e034"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := profileLevelID(test.width, test.height, test.fps)
			if got != test.want {
				t.Fatalf("profile-level-id = %s, want %s", got, test.want)
			}
		})
	}
}
