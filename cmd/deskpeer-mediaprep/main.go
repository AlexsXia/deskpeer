package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultArchiveName   = "deskpeer-ffmpeg-8.1.4-win64-lgpl-shared-minimal.zip"
	defaultArchivePath   = "third_party/ffmpeg/" + defaultArchiveName
	defaultArchiveSHA256 = "92247cfbecb85d0f5a38276a9b84eadfb2f1aedea324465f077b4f47301a8b0e"
	markerName           = ".deskpeer-media"
)

func main() {
	dest := flag.String("dest", filepath.Join("resources", "windows-amd64", "ffmpeg"), "directory that receives ffmpeg.exe and its DLLs")
	archive := flag.String("archive", "", "use an existing FFmpeg runtime archive instead of the bundled archive")
	archiveURL := flag.String("url", "", "optional FFmpeg archive URL when the bundled archive is unavailable")
	expected := flag.String("sha256", defaultArchiveSHA256, "SHA-256 of the FFmpeg archive")
	flag.Parse()
	if err := prepare(context.Background(), *dest, *archive, *archiveURL, *expected); err != nil {
		log.Fatal(err)
	}
}

func prepare(ctx context.Context, dest, archive, archiveURL, expected string) error {
	expected = strings.ToLower(strings.TrimSpace(expected))
	if decoded, err := hex.DecodeString(expected); err != nil || len(decoded) != sha256.Size {
		return fmt.Errorf("FFmpeg SHA-256 is invalid")
	}
	if archive == "" {
		archive = filepath.FromSlash(defaultArchivePath)
		if _, err := os.Stat(archive); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("inspect bundled FFmpeg archive: %w", err)
			}
			if strings.TrimSpace(archiveURL) == "" {
				return fmt.Errorf("bundled FFmpeg archive missing: %s", archive)
			}
			cacheDir := filepath.Join(".cache", "ffmpeg")
			if err := os.MkdirAll(cacheDir, 0o755); err != nil {
				return fmt.Errorf("create FFmpeg cache: %w", err)
			}
			archive = filepath.Join(cacheDir, defaultArchiveName)
			if sum, err := fileSHA256(archive); err != nil || sum != expected {
				if err := download(ctx, archiveURL, archive); err != nil {
					return err
				}
			}
		}
	}
	sum, err := fileSHA256(archive)
	if err != nil {
		return fmt.Errorf("read FFmpeg archive: %w", err)
	}
	if sum != expected {
		return fmt.Errorf("FFmpeg archive SHA-256 is %s, want %s", sum, expected)
	}
	source := ffmpegSourceNotice(archive, expected)
	marker := ffmpegMarker(expected, source)
	executable := filepath.Join(dest, "ffmpeg.exe")
	if existing, err := os.ReadFile(filepath.Join(dest, markerName)); err == nil && string(existing) == marker {
		if info, err := os.Stat(executable); err == nil && !info.IsDir() {
			return nil
		}
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create resource directory: %w", err)
	}
	temp, err := os.MkdirTemp(parent, ".ffmpeg-")
	if err != nil {
		return fmt.Errorf("create FFmpeg staging directory: %w", err)
	}
	defer func() {
		if temp != "" {
			_ = os.RemoveAll(temp)
		}
	}()
	if err := extractFFmpeg(archive, temp); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(temp, markerName), []byte(marker), 0o644); err != nil {
		return fmt.Errorf("write FFmpeg marker: %w", err)
	}
	if err := os.WriteFile(filepath.Join(temp, "SOURCE.txt"), []byte(source), 0o644); err != nil {
		return fmt.Errorf("write FFmpeg source notice: %w", err)
	}
	if _, err := os.Stat(dest); err == nil {
		if _, markerErr := os.Stat(filepath.Join(dest, markerName)); markerErr != nil {
			return fmt.Errorf("refusing to replace unmanaged directory %s", dest)
		}
	}
	if err := os.RemoveAll(dest); err != nil {
		return fmt.Errorf("replace FFmpeg resources: %w", err)
	}
	if err := os.Rename(temp, dest); err != nil {
		return fmt.Errorf("install FFmpeg resources: %w", err)
	}
	temp = ""
	fmt.Println("FFmpeg LGPL runtime ready:", dest)
	return nil
}

func ffmpegMarker(expected, source string) string {
	sum := sha256.Sum256([]byte(source))
	return expected + "\n" + hex.EncodeToString(sum[:]) + "\n"
}

func ffmpegSourceNotice(archive, expected string) string {
	return fmt.Sprintf("DeskPeer FFmpeg runtime with libvpx, SVT-AV1 and dav1d\nArchive: %s\nSHA-256: %s\nFFmpeg source: https://github.com/FFmpeg/FFmpeg/tree/8524289d26289716f667e3386378a02c69272332\nlibvpx source: https://github.com/webmproject/libvpx/tree/v1.17.0\nSVT-AV1 source: https://gitlab.com/AOMediaCodec/SVT-AV1/-/tree/v4.3.1\ndav1d source: https://code.videolan.org/videolan/dav1d/-/tree/1.5.5\nBuild profile: third_party/ffmpeg/README.md\nFFmpeg license: LGPL-2.1-or-later; see LICENSE.txt\nlibvpx license: BSD-3-Clause; see LIBVPX-LICENSE.txt\nSVT-AV1 license: BSD-3-Clause-Clear; see SVT-AV1-LICENSE.md\ndav1d license: BSD-2-Clause; see DAV1D-LICENSE.txt\nlibwinpthread license: libwinpthread-COPYING.txt\n", archive, expected)
}

func download(ctx context.Context, url, destination string) error {
	fmt.Println("Downloading FFmpeg LGPL runtime:", url)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create FFmpeg download request: %w", err)
	}
	request.Header.Set("User-Agent", "DeskPeer-build")
	client := &http.Client{Timeout: 20 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("download FFmpeg: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download FFmpeg: HTTP %s", response.Status)
	}
	temp, err := os.CreateTemp(filepath.Dir(destination), ".download-*.zip")
	if err != nil {
		return fmt.Errorf("create FFmpeg download file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := io.Copy(temp, response.Body); err != nil {
		_ = temp.Close()
		return fmt.Errorf("download FFmpeg: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close FFmpeg download: %w", err)
	}
	_ = os.Remove(destination)
	if err := os.Rename(tempName, destination); err != nil {
		return fmt.Errorf("save FFmpeg download: %w", err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func extractFFmpeg(archivePath, destination string) error {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open FFmpeg archive: %w", err)
	}
	defer archive.Close()
	prefix := ""
	hasRoot := archiveHas(archive.File, "bin/ffmpeg.exe")
	if !hasRoot {
		for _, entry := range archive.File {
			name := slashZipPath(entry.Name)
			if strings.HasSuffix(name, "/bin/ffmpeg.exe") {
				prefix = strings.TrimSuffix(name, "bin/ffmpeg.exe")
				break
			}
		}
	}
	if !hasRoot && prefix == "" {
		return errors.New("FFmpeg archive has no bin/ffmpeg.exe")
	}
	dlls := 0
	license := false
	libvpxLicense := false
	svtLicense := false
	dav1dLicense := false
	libwinpthreadLicense := false
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := slashZipPath(entry.Name)
		if strings.Contains(name, "..") {
			continue
		}
		base := filepath.Base(name)
		switch {
		case name == prefix+"bin/ffmpeg.exe":
			if err := copyZipEntry(entry, filepath.Join(destination, "ffmpeg.exe"), 0o755); err != nil {
				return err
			}
		case strings.HasPrefix(name, prefix+"bin/") && strings.EqualFold(filepath.Ext(name), ".dll"):
			if err := copyZipEntry(entry, filepath.Join(destination, base), 0o644); err != nil {
				return err
			}
			dlls++
		case strings.EqualFold(name, prefix+"LICENSE.txt"),
			strings.EqualFold(name, prefix+"FFMPEG-LICENSE.md"),
			strings.EqualFold(name, prefix+"LIBVPX-LICENSE.txt"),
			strings.EqualFold(name, prefix+"SVT-AV1-LICENSE.md"),
			strings.EqualFold(name, prefix+"SVT-AV1-LICENSE.txt"),
			strings.EqualFold(name, prefix+"DAV1D-LICENSE.txt"),
			strings.EqualFold(name, prefix+"libwinpthread-COPYING.txt"),
			strings.EqualFold(name, prefix+"BUILD.txt"):
			if err := copyZipEntry(entry, filepath.Join(destination, base), 0o644); err != nil {
				return err
			}
			if strings.EqualFold(base, "LICENSE.txt") {
				license = true
			}
			if strings.EqualFold(base, "LIBVPX-LICENSE.txt") {
				libvpxLicense = true
			}
			if strings.EqualFold(base, "SVT-AV1-LICENSE.md") || strings.EqualFold(base, "SVT-AV1-LICENSE.txt") {
				svtLicense = true
			}
			if strings.EqualFold(base, "DAV1D-LICENSE.txt") {
				dav1dLicense = true
			}
			if strings.EqualFold(base, "libwinpthread-COPYING.txt") {
				libwinpthreadLicense = true
			}
		}
	}
	if dlls == 0 {
		return errors.New("FFmpeg archive has no runtime DLLs")
	}
	if !license {
		return errors.New("FFmpeg archive has no LICENSE.txt")
	}
	if !libvpxLicense {
		return errors.New("FFmpeg archive has no LIBVPX-LICENSE.txt")
	}
	if !svtLicense {
		return errors.New("FFmpeg archive has no SVT-AV1 license")
	}
	if !dav1dLicense {
		return errors.New("FFmpeg archive has no DAV1D-LICENSE.txt")
	}
	if !libwinpthreadLicense {
		return errors.New("FFmpeg archive has no libwinpthread-COPYING.txt")
	}
	return nil
}

func archiveHas(entries []*zip.File, name string) bool {
	for _, entry := range entries {
		if slashZipPath(entry.Name) == name {
			return true
		}
	}
	return false
}

func slashZipPath(name string) string {
	return strings.ReplaceAll(filepath.ToSlash(name), `\`, "/")
}

func copyZipEntry(entry *zip.File, destination string, mode os.FileMode) error {
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open %s in FFmpeg archive: %w", entry.Name, err)
	}
	defer source.Close()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", destination, err)
	}
	if _, err := io.Copy(output, source); err != nil {
		_ = output.Close()
		return fmt.Errorf("extract %s: %w", entry.Name, err)
	}
	if err := output.Close(); err != nil {
		return fmt.Errorf("close %s: %w", destination, err)
	}
	return nil
}
