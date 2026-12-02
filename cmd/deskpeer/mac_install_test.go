package main

import (
	"strings"
	"testing"
)

func TestClassifyMacInstallPath(t *testing.T) {
	cases := []struct {
		name     string
		goos     string
		exePath  string
		isDev    bool
		writable bool
		want     macInstallIssue
	}{
		{
			name:     "dev build",
			goos:     "darwin",
			exePath:  "/Users/dev/DeskPeer.app/Contents/MacOS/DeskPeer",
			isDev:    true,
			writable: true,
			want:     macInstallDev,
		},
		{
			name:     "dmg volume",
			goos:     "darwin",
			exePath:  "/Volumes/DeskPeer/DeskPeer.app/Contents/MacOS/DeskPeer",
			isDev:    false,
			writable: false,
			want:     macInstallFromDMG,
		},
		{
			name:     "app translocation",
			goos:     "darwin",
			exePath:  "/private/var/folders/2b/abc/T/AppTranslocation/1234/d/DeskPeer.app/Contents/MacOS/DeskPeer",
			isDev:    false,
			writable: false,
			want:     macInstallTranslocated,
		},
		{
			name:     "applications writable",
			goos:     "darwin",
			exePath:  "/Applications/DeskPeer.app/Contents/MacOS/DeskPeer",
			isDev:    false,
			writable: true,
			want:     macInstallOK,
		},
		{
			name:     "applications read-only",
			goos:     "darwin",
			exePath:  "/Applications/DeskPeer.app/Contents/MacOS/DeskPeer",
			isDev:    false,
			writable: false,
			want:     macInstallReadOnly,
		},
		{
			name:     "windows writable",
			goos:     "windows",
			exePath:  `C:\Program Files\DeskPeer\DeskPeer.exe`,
			isDev:    false,
			writable: true,
			want:     macInstallOK,
		},
		{
			name:     "windows read-only",
			goos:     "windows",
			exePath:  `C:\Program Files\DeskPeer\DeskPeer.exe`,
			isDev:    false,
			writable: false,
			want:     macInstallReadOnly,
		},
	}

	for _, tc := range cases {
		if got := classifyMacInstallPath(tc.goos, tc.exePath, tc.isDev, tc.writable); got != tc.want {
			t.Errorf("%s: classifyMacInstallPath() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDisabledUpdateMessageDistinctByIssue(t *testing.T) {
	prevLocale := appLocale
	defer func() { appLocale = prevLocale }()

	issues := []macInstallIssue{
		macInstallDev,
		macInstallFromDMG,
		macInstallTranslocated,
		macInstallReadOnly,
		macInstallOK,
	}
	for _, locale := range []string{"en", "zh-Hans"} {
		appLocale = func() string { return locale }
		seen := make(map[string]macInstallIssue, len(issues))
		for _, issue := range issues {
			msg := strings.TrimSpace(disabledUpdateMessage(issue))
			if msg == "" {
				t.Fatalf("locale %s: disabledUpdateMessage(%v) is empty", locale, issue)
			}
			if prev, dup := seen[msg]; dup {
				t.Fatalf("locale %s: disabledUpdateMessage(%v) duplicated %v: %q", locale, issue, prev, msg)
			}
			seen[msg] = issue
		}
	}
}
