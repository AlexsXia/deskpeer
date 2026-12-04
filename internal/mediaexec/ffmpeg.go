package mediaexec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"syngnat.top/deskpeer/internal/winlock"
)

var (
	isRunningAsSystemFn = winlock.IsRunningAsSystem
	osExecutableFn      = os.Executable
)

func FindFFmpeg() (string, error) {
	candidates := FindFFmpegCandidates()
	if len(candidates) == 0 {
		return "", errors.New("ffmpeg is not available")
	}
	return candidates[0], nil
}

// FindFFmpegCandidates returns existing, executable FFmpeg paths in priority order.
// When running as Windows LocalSystem, resolution is strictly confined to the
// executable's directory tree (ignoring DESKPEER_FFMPEG_PATH, CWD, and PATH)
// to prevent standard-user binary planting.
func FindFFmpegCandidates() []string {
	systemMode := isRunningAsSystemFn()
	var candidates []string
	if !systemMode {
		if path := strings.TrimSpace(os.Getenv("DESKPEER_FFMPEG_PATH")); path != "" {
			candidates = append(candidates, path)
		}
	}
	names := []string{"ffmpeg", "ffmpeg.exe"}
	if systemMode && runtime.GOOS == "windows" {
		names = []string{"ffmpeg.exe"}
	}
	platformDir := runtime.GOOS + "-" + runtime.GOARCH
	if executable, err := osExecutableFn(); err == nil {
		dir := filepath.Dir(executable)
		for _, name := range names {
			candidates = append(candidates,
				filepath.Join(dir, name),
				filepath.Join(dir, "ffmpeg", name),
			)
			if !systemMode {
				candidates = append(candidates,
					filepath.Join(dir, "..", "Resources", "ffmpeg", name),
					filepath.Join(dir, "..", "Resources", name),
					filepath.Join(dir, "..", "Resources", "DeskPeerAgent.app", "Contents", "Resources", "ffmpeg", name),
				)
			}
			candidates = append(candidates,
				filepath.Join(dir, "resources", platformDir, name),
				filepath.Join(dir, "resources", platformDir, "ffmpeg", name),
				filepath.Join(dir, "resources", name),
			)
			if runtime.GOOS == "windows" {
				candidates = append(candidates,
					filepath.Join(dir, "resources", "windows-amd64", name),
					filepath.Join(dir, "resources", "windows-amd64", "ffmpeg", name),
				)
			}
		}
	}
	if !systemMode {
		if strings.TrimSpace(os.Getenv("DESKPEER_DEV_CWD")) == "1" {
			if cwd, err := os.Getwd(); err == nil {
				for _, name := range names {
					candidates = append(candidates,
						filepath.Join(cwd, "resources", platformDir, name),
						filepath.Join(cwd, "resources", platformDir, "ffmpeg", name),
						filepath.Join(cwd, "resources", platformDir, "DeskPeerAgent.app", "Contents", "Resources", "ffmpeg", name),
						filepath.Join(cwd, "build", platformDir, name),
						filepath.Join(cwd, "build", platformDir, "ffmpeg", name),
						filepath.Join(cwd, name),
					)
					if runtime.GOOS == "windows" {
						candidates = append(candidates,
							filepath.Join(cwd, "resources", "windows-amd64", name),
							filepath.Join(cwd, "resources", "windows-amd64", "ffmpeg", name),
							filepath.Join(cwd, "build", "windows-amd64", name),
							filepath.Join(cwd, "build", "windows-amd64", "ffmpeg", name),
						)
					}
				}
			}
		}
		if runtime.GOOS == "darwin" {
			candidates = append(candidates,
				"/opt/homebrew/bin/ffmpeg",
				"/usr/local/bin/ffmpeg",
				"/opt/local/bin/ffmpeg",
			)
		}
		for _, name := range names {
			if path, err := exec.LookPath(name); err == nil {
				candidates = append(candidates, path)
			}
		}
	}
	seen := map[string]bool{}
	var found []string
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
				continue
			}
			found = append(found, candidate)
		}
	}
	return found
}
