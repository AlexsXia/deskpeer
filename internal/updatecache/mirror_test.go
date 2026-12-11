package updatecache

import "testing"

func TestMirrorURLRewritesOnlyDeskPeerReleasePaths(t *testing.T) {
	const base = "https://47.112.134.33:8443"

	cases := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{
			in:     "https://github.com/Syngnat/deskpeer-updates/releases/latest/download/update-darwin-arm64.json",
			want:   base + "/Syngnat/deskpeer-updates/releases/latest/download/update-darwin-arm64.json",
			wantOK: true,
		},
		{
			in:     "https://github.com/Syngnat/deskpeer/releases/download/v0.1.8/deskpeer-android-0.1.8-arm64-v8a.apk",
			want:   base + "/Syngnat/deskpeer/releases/download/v0.1.8/deskpeer-android-0.1.8-arm64-v8a.apk",
			wantOK: true,
		},
		// Not a DeskPeer release: must stay on GitHub (no mirror hop).
		{in: "https://github.com/egoist/mygo/releases/download/v1/x.zip"},
		{in: "https://github.com/Syngnat/deskpeer/issues/1"},
		{in: "https://api.github.com/repos/Syngnat/deskpeer/releases?per_page=1"},
		// Insecure or unrelated hosts are never rewritten.
		{in: "http://github.com/Syngnat/deskpeer/releases/download/v0.1.8/a.apk"},
		{in: "https://example.com/Syngnat/deskpeer/releases/download/v0.1.8/a.apk"},
	}
	for _, tc := range cases {
		got, ok := MirrorURL(tc.in, base)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("MirrorURL(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestSourceCandidatesMirrorFirstWithGitHubFallback(t *testing.T) {
	const gh = "https://github.com/Syngnat/deskpeer-updates/releases/latest/download/update-windows-amd64.json"
	const mirror = DefaultMirrorBase + "/Syngnat/deskpeer-updates/releases/latest/download/update-windows-amd64.json"

	auto := sourceCandidates(gh, DefaultMirrorBase, "")
	if len(auto) != 2 || auto[0] != mirror || auto[1] != gh {
		t.Fatalf("auto candidates = %v, want [mirror github]", auto)
	}

	pinnedMirror := sourceCandidates(gh, DefaultMirrorBase, SourceMirror)
	if len(pinnedMirror) != 1 || pinnedMirror[0] != mirror {
		t.Fatalf("mirror-only candidates = %v, want [mirror]", pinnedMirror)
	}

	pinnedGitHub := sourceCandidates(gh, DefaultMirrorBase, SourceGitHub)
	if len(pinnedGitHub) != 1 || pinnedGitHub[0] != gh {
		t.Fatalf("github-only candidates = %v, want [github]", pinnedGitHub)
	}

	// A non-DeskPeer URL is never mirrored, even in auto mode.
	other := "https://example.com/file.zip"
	if got := sourceCandidates(other, DefaultMirrorBase, ""); len(got) != 1 || got[0] != other {
		t.Fatalf("non-release candidates = %v, want the original URL only", got)
	}
}

func TestNormalizeSourceMode(t *testing.T) {
	for in, want := range map[string]string{
		"":         SourceAuto,
		"auto":     SourceAuto,
		" MIRROR ": SourceMirror,
		"github":   SourceGitHub,
		"banana":   SourceAuto,
	} {
		if got := NormalizeSourceMode(in); got != want {
			t.Fatalf("NormalizeSourceMode(%q) = %q, want %q", in, got, want)
		}
	}
}
