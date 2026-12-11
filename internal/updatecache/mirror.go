package updatecache

import (
	"net/url"
	"strings"
)

// DefaultMirrorBase is the Alibaba Cloud ShenZhen mirror that serves DeskPeer
// release assets. It mirrors github.com's path layout verbatim, so switching
// hosts is a pure host swap. HTTPS is provided by a public Let's Encrypt IP-SAN
// certificate (the host has no ICP-filed domain), and the traffic is unmetered
// at 200 Mbps.
const DefaultMirrorBase = "https://47.112.134.33:8443"

// Update source preference values persisted in client preferences.
const (
	// SourceAuto tries the mirror first and falls back to GitHub. Default.
	SourceAuto = "auto"
	// SourceMirror uses the mirror only.
	SourceMirror = "mirror"
	// SourceGitHub uses GitHub only.
	SourceGitHub = "github"
)

// NormalizeSourceMode maps arbitrary user input to one of the Source* values.
func NormalizeSourceMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SourceMirror:
		return SourceMirror
	case SourceGitHub:
		return SourceGitHub
	default:
		return SourceAuto
	}
}

// MirrorURL maps a GitHub release URL to the equivalent mirror URL. It returns
// ("", false) for anything that is not a DeskPeer GitHub release path so callers
// can keep the original URL untouched.
func MirrorURL(rawURL, mirrorBase string) (string, bool) {
	mirrorBase = strings.TrimRight(strings.TrimSpace(mirrorBase), "/")
	if mirrorBase == "" {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") {
		return "", false
	}
	segments := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(segments) < 4 || !strings.EqualFold(segments[0], "Syngnat") {
		return "", false
	}
	repo := strings.ToLower(segments[1])
	if repo != "deskpeer" && repo != "deskpeer-updates" {
		return "", false
	}
	if segments[2] != "releases" {
		return "", false
	}
	return mirrorBase + u.Path, true
}

// sourceCandidates returns the URLs to try, in order, for rawURL under mode.
func sourceCandidates(rawURL, mirrorBase, mode string) []string {
	rawURL = strings.TrimSpace(rawURL)
	switch NormalizeSourceMode(mode) {
	case SourceGitHub:
		return []string{rawURL}
	case SourceMirror:
		if mirrored, ok := MirrorURL(rawURL, mirrorBase); ok {
			return []string{mirrored}
		}
		return []string{rawURL}
	default:
		mirrored, ok := MirrorURL(rawURL, mirrorBase)
		if !ok || mirrored == rawURL {
			return []string{rawURL}
		}
		return []string{mirrored, rawURL}
	}
}
