//go:build darwin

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
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return out
	}
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name())
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join("/Volumes", name)
		// Skip the symlink pointing back to "/" (typically "Macintosh HD"),
		// while promoting its friendlier volume name onto the "/" entry.
		if target, err := os.Readlink(full); err == nil && filepath.Clean(target) == "/" {
			out[0].Label = name + " (/)"
			continue
		}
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
	return out
}
