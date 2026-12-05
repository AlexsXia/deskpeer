package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestFFmpegSourceNoticeMentionsBundledLibraries(t *testing.T) {
	notice := ffmpegSourceNotice("runtime.zip", defaultArchiveSHA256)
	for _, want := range []string{
		"libvpx/tree/v1.17.0",
		"SVT-AV1/-/tree/v4.3.1",
		"dav1d/-/tree/1.5.5",
		"SVT-AV1-LICENSE.md",
		"DAV1D-LICENSE.txt",
	} {
		if !strings.Contains(notice, want) {
			t.Fatalf("FFmpeg source notice missing %q:\n%s", want, notice)
		}
	}
}

func TestFFmpegMarkerTracksSourceNoticeContent(t *testing.T) {
	first := ffmpegMarker("archive-sha", "source-v1")
	second := ffmpegMarker("archive-sha", "source-v2")
	if first == second {
		t.Fatal("marker must change when the source notice changes")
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
		"ffmpeg-build/SVT-AV1-LICENSE.md":        "BSD-3-Clause-Clear",
		"ffmpeg-build/DAV1D-LICENSE.txt":         "BSD-2-Clause",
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
	for _, name := range []string{"ffmpeg.exe", "avcodec-62.dll", "LICENSE.txt", "FFMPEG-LICENSE.md", "LIBVPX-LICENSE.txt", "SVT-AV1-LICENSE.md", "DAV1D-LICENSE.txt", "libwinpthread-COPYING.txt", "BUILD.txt"} {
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
		`SVT-AV1-LICENSE.md`:        "BSD-3-Clause-Clear",
		`DAV1D-LICENSE.txt`:         "BSD-2-Clause",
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
	for _, name := range []string{"ffmpeg.exe", "avcodec-62.dll", "LICENSE.txt", "LIBVPX-LICENSE.txt", "SVT-AV1-LICENSE.md", "DAV1D-LICENSE.txt", "libwinpthread-COPYING.txt"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("%s was not extracted: %v", name, err)
		}
	}
}
