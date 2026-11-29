package main

import "testing"

func TestCurrentVersionDistinguishesDevelopmentBuilds(t *testing.T) {
	originalVersion, originalIsDev := appVersion, appIsDev
	t.Cleanup(func() {
		appVersion = originalVersion
		appIsDev = originalIsDev
	})

	tests := []struct {
		name    string
		version string
		dev     bool
		want    string
	}{
		{name: "release build", version: "0.0.4", dev: false, want: "0.0.4"},
		{name: "development build", version: "0.0.4", dev: true, want: "0.0.4-dev"},
		{name: "already marked development build", version: "0.0.4-dev", dev: true, want: "0.0.4-dev"},
		{name: "development build without package version", version: "", dev: true, want: "dev"},
		{name: "release build without package version", version: "", dev: false, want: "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appVersion = func() string { return tt.version }
			appIsDev = func() bool { return tt.dev }
			if got := currentVersion(); got != tt.want {
				t.Fatalf("currentVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}
