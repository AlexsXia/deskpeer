package mediaexec

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func FindFFmpeg() (string, error) {
	var candidates []string
	if path := strings.TrimSpace(os.Getenv("DESKPEER_FFMPEG_PATH")); path != "" {
		candidates = append(candidates, path)
	}
	names := []string{"ffmpeg"}
	if runtime.GOOS == "windows" {
		names = []string{"ffmpeg.exe", "ffmpeg"}
	}
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		for _, name := range names {
			candidates = append(candidates,
				filepath.Join(dir, name),
				filepath.Join(dir, "ffmpeg", name),
				filepath.Join(dir, "resources", "windows-amd64", name),
				filepath.Join(dir, "resources", "windows-amd64", "ffmpeg", name),
				filepath.Join(dir, "resources", name),
			)
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		for _, name := range names {
			candidates = append(candidates,
				filepath.Join(cwd, "resources", "windows-amd64", name),
				filepath.Join(cwd, "resources", "windows-amd64", "ffmpeg", name),
				filepath.Join(cwd, "build", "windows-amd64", name),
				filepath.Join(cwd, "build", "windows-amd64", "ffmpeg", name),
				filepath.Join(cwd, name),
			)
		}
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("ffmpeg is not available")
}
