package repoguard

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func extractFFmpegConfigureTokens(content, flag string) map[string]bool {
	re := regexp.MustCompile(regexp.QuoteMeta(flag) + `=([A-Za-z0-9_,]+)`)
	tokens := make(map[string]bool)
	for _, match := range re.FindAllStringSubmatch(content, -1) {
		if len(match) < 2 {
			continue
		}
		for _, tok := range strings.Split(match[1], ",") {
			if trimmed := strings.TrimSpace(tok); trimmed != "" {
				tokens[trimmed] = true
			}
		}
	}
	return tokens
}

func assertFFmpegConfigureTokens(t *testing.T, rel, content, flag string, wants ...string) {
	t.Helper()
	got := extractFFmpegConfigureTokens(content, flag)
	for _, want := range wants {
		if !got[want] {
			t.Errorf("%s missing %q in %s=...", rel, want, flag)
		}
	}
}

func TestMinimalFFmpegHardwareDecodeAndRawVideoContracts(t *testing.T) {
	t.Run("macos", func(t *testing.T) {
		rel := filepath.Join("tools", "build-ffmpeg-minimal-macos.sh")
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal-macos.sh")
		if !strings.Contains(content, "--enable-videotoolbox") {
			t.Errorf("%s must enable --enable-videotoolbox for macOS hardware decode", rel)
		}
		assertFFmpegConfigureTokens(t, rel, content, "--enable-hwaccel", "vp9_videotoolbox", "av1_videotoolbox")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder", "libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-muxer", "ivf", "yuv4mpegpipe", "rawvideo")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-filter", "scale", "format", "hwdownload")
		for _, smoke := range []string{
			`-hwaccels | grep -Fi videotoolbox`,
			`-h decoder=vp9 | grep -Fi videotoolbox`,
			`-h decoder=av1 | grep -Fi videotoolbox`,
			`-filters | grep -E ' hwdownload '`,
			`-encoders | grep -E ' rawvideo '`,
			`-muxers | grep -E ' rawvideo '`,
			`-f rawvideo -pix_fmt nv12`,
			`-f rawvideo -pix_fmt rgba`,
		} {
			if !strings.Contains(content, smoke) {
				t.Errorf("%s missing self-test smoke check %q", rel, smoke)
			}
		}
	})

	t.Run("windows", func(t *testing.T) {
		rel := filepath.Join("tools", "build-ffmpeg-minimal.ps1")
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal.ps1")
		if !strings.Contains(content, "--enable-d3d11va") {
			t.Errorf("%s must enable --enable-d3d11va for Windows hardware decode", rel)
		}
		assertFFmpegConfigureTokens(t, rel, content, "--enable-hwaccel", "av1_d3d11va", "av1_d3d11va2", "vp9_d3d11va", "vp9_d3d11va2")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder", "libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-muxer", "ivf", "yuv4mpegpipe", "rawvideo")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-filter", "scale", "format", "hwdownload")
		for _, smoke := range []string{
			`Args = @('-encoders'); Pattern = 'rawvideo'`,
			`Args = @('-muxers'); Pattern = 'rawvideo'`,
			`Args = @('-hwaccels'); Pattern = 'd3d11va'`,
			`Args = @('-h', 'decoder=vp9'); Pattern = 'd3d11va'`,
			`Args = @('-h', 'decoder=av1'); Pattern = 'd3d11va'`,
			`Args = @('-filters'); Pattern = 'hwdownload'`,
			`-f rawvideo -pix_fmt nv12`,
			`-f rawvideo -pix_fmt rgba`,
		} {
			if !strings.Contains(content, smoke) {
				t.Errorf("%s missing self-test smoke check %q", rel, smoke)
			}
		}
	})

	t.Run("linux", func(t *testing.T) {
		rel := filepath.Join("tools", "build-ffmpeg-minimal-linux.sh")
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal-linux.sh")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder", "libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-muxer", "ivf", "yuv4mpegpipe", "rawvideo")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-filter", "scale", "format", "hwdownload")
		for _, smoke := range []string{
			`-encoders | grep -E ' rawvideo '`,
			`-filters | grep -E ' hwdownload '`,
			`-muxers | grep -E ' rawvideo '`,
			`-f rawvideo -pix_fmt nv12`,
			`-f rawvideo -pix_fmt rgba`,
		} {
			if !strings.Contains(content, smoke) {
				t.Errorf("%s missing self-test smoke check %q", rel, smoke)
			}
		}
	})

	t.Run("release_workflow_smoke_checks", func(t *testing.T) {
		rel := filepath.Join(".github", "workflows", "release.yml")
		content := readRepoFile(t, ".github", "workflows", "release.yml")
		for _, want := range []string{
			`-hwaccels | grep -Fi "d3d11va"`,
			`-h decoder=vp9 | grep -Fi "d3d11va"`,
			`-h decoder=av1 | grep -Fi "d3d11va"`,
			`-filters | grep -E " hwdownload "`,
			`-encoders | grep -E " rawvideo "`,
			`-muxers | grep -E " rawvideo "`,
			`-hwaccels | grep -Fi 'videotoolbox'`,
			`-h decoder=vp9 | grep -Fi 'videotoolbox'`,
			`-h decoder=av1 | grep -Fi 'videotoolbox'`,
			`-filters | grep -E ' hwdownload '`,
			`-encoders | grep -E ' rawvideo '`,
			`-muxers | grep -E ' rawvideo '`,
		} {
			if !strings.Contains(content, want) {
				t.Errorf("%s missing required FFmpeg release smoke check %q", rel, want)
			}
		}
	})
}
