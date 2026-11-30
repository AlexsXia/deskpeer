package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBundledMinimalArchive(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate test source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	archive := filepath.Join(root, filepath.FromSlash(defaultArchivePath))
	sum, err := fileSHA256(archive)
	if err != nil {
		t.Fatalf("read bundled FFmpeg archive: %v", err)
	}
	if sum != defaultArchiveSHA256 {
		t.Fatalf("bundled FFmpeg SHA-256 = %s, want %s", sum, defaultArchiveSHA256)
	}
}

func TestExtractFFmpegCopiesRuntimeAndLicense(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "ffmpeg.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	files := map[string]string{
		"ffmpeg-build/bin/ffmpeg.exe":            "ffmpeg",
		"ffmpeg-build/bin/avcodec-62.dll":        "codec",
		"ffmpeg-build/bin/ffplay.exe":            "unused",
		"ffmpeg-build/LICENSE.txt":               "LGPL",
		"ffmpeg-build/FFMPEG-LICENSE.md":         "license",
		"ffmpeg-build/LIBVPX-LICENSE.txt":        "BSD",
		"ffmpeg-build/libwinpthread-COPYING.txt": "license",
		"ffmpeg-build/BUILD.txt":                 "build",
	}
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "runtime")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractFFmpeg(archivePath, destination); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ffmpeg.exe", "avcodec-62.dll", "LICENSE.txt", "FFMPEG-LICENSE.md", "LIBVPX-LICENSE.txt", "libwinpthread-COPYING.txt", "BUILD.txt"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("%s was not extracted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(destination, "ffplay.exe")); !os.IsNotExist(err) {
		t.Fatalf("ffplay.exe should not be bundled: %v", err)
	}
}

func TestExtractFFmpegAcceptsWindowsZipPaths(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "ffmpeg.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	for name, content := range map[string]string{
		`bin\ffmpeg.exe`:            "ffmpeg",
		`bin\avcodec-62.dll`:        "codec",
		`LICENSE.txt`:               "LGPL",
		`LIBVPX-LICENSE.txt`:        "BSD",
		`libwinpthread-COPYING.txt`: "license",
	} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "runtime")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractFFmpeg(archivePath, destination); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ffmpeg.exe", "avcodec-62.dll", "LICENSE.txt"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("%s was not extracted: %v", name, err)
		}
	}
}
