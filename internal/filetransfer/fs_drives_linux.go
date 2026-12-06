//go:build !windows && !darwin

package filetransfer

import (
	"os"
	"path/filepath"
	"strings"
)

func listOSDrives() []FSRoot {
	out := []FSRoot{
		{ID: "vol:/", Label: "Root (/)", Path: "/", Kind: "drive"},
	}
	scanMountRoot := func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := strings.TrimSpace(entry.Name())
			if name == "" || strings.HasPrefix(name, ".") {
				continue
			}
			full := filepath.Join(dir, name)
			info, err := os.Stat(full)
			if err != nil || !info.IsDir() {
				continue
			}
			out = append(out, FSRoot{
				ID:    "vol:" + full,
				Label: name,
				Path:  full,
				Kind:  "drive",
			})
		}
	}
	scanMountRoot("/mnt")
	if user := strings.TrimSpace(os.Getenv("USER")); user != "" {
		scanMountRoot(filepath.Join("/media", user))
		scanMountRoot(filepath.Join("/run/media", user))
	}
	return out
}
