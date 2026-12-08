package repoguard

import (
	"regexp"
	"strings"
	"testing"
)

func TestFFmpegBuildScriptsAreStrictlyRoyaltyFreeRouteB(t *testing.T) {
	scripts := []string{
		"tools/build-ffmpeg-minimal.ps1",
		"tools/build-ffmpeg-minimal-macos.sh",
		"tools/build-ffmpeg-minimal-linux.sh",
	}
	forbiddenSubstrings := []string{
		"h264",
		"hevc",
		"h265",
		"libx264",
		"libx265",
		"h264_mp4toannexb",
		"hevc_mp4toannexb",
	}
	enableFlagRe := regexp.MustCompile(`--enable-[A-Za-z0-9_=${}-]+(?:=[A-Za-z0-9_.,${}-]+)?`)
	codecArgRe := regexp.MustCompile(`(?:^|\s)-c:v\s+([A-Za-z0-9_.-]+)`)

	for _, rel := range scripts {
		parts := strings.Split(rel, "/")
		content := readRepoFile(t, parts...)

		for _, match := range enableFlagRe.FindAllString(content, -1) {
			lower := strings.ToLower(match)
			for _, bad := range forbiddenSubstrings {
				if strings.Contains(lower, bad) {
					t.Errorf("%s contains forbidden patent-encumbered configure flag %q (matched %q)", rel, match, bad)
				}
			}
		}
		for _, match := range codecArgRe.FindAllStringSubmatch(content, -1) {
			if len(match) < 2 {
				continue
			}
			lower := strings.ToLower(match[1])
			for _, bad := range forbiddenSubstrings {
				if strings.Contains(lower, bad) {
					t.Errorf("%s contains forbidden -c:v %q in smoke check", rel, match[1])
				}
			}
		}
	}

	t.Run("windows_royalty_free_and_no_vendor_runtime_dlls", func(t *testing.T) {
		rel := "tools/build-ffmpeg-minimal.ps1"
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal.ps1")

		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder",
			"libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe",
			"av1_nvenc", "av1_amf", "av1_qsv",
		)
		if !strings.Contains(content, "av1_mf") || !strings.Contains(content, "CONFIG_AV1_MF_ENCODER=yes") {
			t.Errorf("%s must conditionally probe and enable av1_mf when supported", rel)
		}
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-hwaccel", "av1_d3d11va", "av1_d3d11va2", "vp9_d3d11va", "vp9_d3d11va2")

		// Ensure no Copy-Item / pattern staging copies vendor runtime DLLs.
		copyRe := regexp.MustCompile(`(?im)^.*Copy-Item.*$`)
		for _, line := range copyRe.FindAllString(content, -1) {
			lower := strings.ToLower(line)
			for _, forbiddenDLL := range []string{"vpl", "mfx", "nvencodeapi", "nvcuda", "amfrt"} {
				if strings.Contains(lower, forbiddenDLL) {
					t.Errorf("%s must not copy vendor runtime DLL (%q) in line: %s", rel, forbiddenDLL, strings.TrimSpace(line))
				}
			}
		}
		// Verify explicit forbiddenRuntimeDlls exclusion guard stays intact.
		for _, wantGuard := range []string{
			`$forbiddenRuntimeDlls`,
			`^(lib)?(vpl|mfx)|^nvEncodeAPI|^nvcuda|^amfrt`,
			`defined(_MSC_VER)`,
			`libdir=\${prefix}/lib`,
			`includedir=\${prefix}/include`,
			`Libs: -L\${libdir} -lvpl`,
			`Cflags: -I\${includedir}`,
			`pkg-config --cflags --libs vpl`,
		} {
			if !strings.Contains(content, wantGuard) {
				t.Errorf("%s missing guard %q", rel, wantGuard)
			}
		}
	})

	t.Run("macos_royalty_free_preserved", func(t *testing.T) {
		rel := "tools/build-ffmpeg-minimal-macos.sh"
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal-macos.sh")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder", "libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-hwaccel", "av1_videotoolbox", "vp9_videotoolbox")
		if strings.Contains(content, "grep -E ' av1_frame_split '") || strings.Contains(content, "grep -E ' vp9_superframe_split '") {
			t.Errorf("%s uses space-padded grep for bare ffmpeg -bsfs lines", rel)
		}
	})

	t.Run("linux_royalty_free_preserved", func(t *testing.T) {
		rel := "tools/build-ffmpeg-minimal-linux.sh"
		content := readRepoFile(t, "tools", "build-ffmpeg-minimal-linux.sh")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-encoder", "libsvtav1", "libvpx_vp8", "libvpx_vp9", "rawvideo", "wrapped_avframe", "av1_vaapi", "av1_nvenc")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-decoder", "rawvideo", "libdav1d", "vp8", "vp9", "av1")
		assertFFmpegConfigureTokens(t, rel, content, "--enable-hwaccel", "av1_vaapi", "vp9_vaapi")
		if strings.Contains(content, "grep -E ' av1_frame_split '") || strings.Contains(content, "grep -E ' vp9_superframe_split '") {
			t.Errorf("%s uses space-padded grep for bare ffmpeg -bsfs lines", rel)
		}

		releaseYML := readRepoFile(t, ".github", "workflows", "release.yml")
		for _, pkg := range []string{"libva-dev", "libdrm-dev", "libva2", "libva-drm2"} {
			if !strings.Contains(releaseYML, pkg) {
				t.Errorf(".github/workflows/release.yml missing required Linux VA-API package %q", pkg)
			}
		}
	})
}
