package updatecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var errInsecureURL = errors.New("insecure update URL")

type partMeta struct {
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	TotalSize    int64  `json:"total_size,omitempty"`
	UpdatedAt    int64  `json:"updated_at"`
}

// DefaultCacheDir returns the OS cache directory used for partial update archives.
func DefaultCacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(dir) != "" {
		return filepath.Join(dir, "DeskPeer", "updates")
	}
	if runtime.GOOS != "windows" {
		return filepath.Join(os.TempDir(), fmt.Sprintf("DeskPeer-%d", os.Getuid()), "updates")
	}
	return filepath.Join(os.TempDir(), "DeskPeer", "updates")
}

// PurgeAll deletes all partial archive, metadata, and temporary metadata files from CacheDir.
func (s *ResumableSource) PurgeAll() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resumedBytes.Store(0)
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, entry := range entries {
		name := entry.Name()
		if !isCacheArtifact(name) {
			continue
		}
		if err := os.Remove(filepath.Join(s.cacheDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *ResumableSource) inspectCacheLocked(rawURL, partPath, metaPath string) (int64, partMeta) {
	metaInfo, err := os.Lstat(metaPath)
	if err != nil || !metaInfo.Mode().IsRegular() {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	meta, err := readMeta(metaPath)
	if err != nil || meta.URL != rawURL {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	info, err := os.Lstat(partPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > s.maxBytes {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	if meta.TotalSize > 0 && (meta.TotalSize > s.maxBytes || info.Size() > meta.TotalSize) {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	return info.Size(), meta
}

func (s *ResumableSource) pruneStaleLocked(activeKey string) {
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		return
	}
	partName := activeKey + ".part"
	metaName := activeKey + ".meta.json"
	for _, entry := range entries {
		name := entry.Name()
		if name == partName || name == metaName {
			continue
		}
		if isCacheArtifact(name) {
			_ = os.Remove(filepath.Join(s.cacheDir, name))
		}
	}
}

func (s *ResumableSource) removePartFiles(partPath, metaPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.Remove(partPath)
	_ = os.Remove(metaPath)
}

func (s *ResumableSource) writeMeta(path string, m partMeta) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeMeta(path, m)
}

func isCacheArtifact(name string) bool {
	return strings.HasSuffix(name, ".part") ||
		strings.HasSuffix(name, ".meta.json") ||
		strings.HasSuffix(name, ".meta.json.tmp") ||
		(strings.Contains(name, ".meta.json.") && strings.HasSuffix(name, ".tmp"))
}

func validateUpdateURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if u.Scheme == "https" && u.Host != "" {
		return nil
	}
	if u.Scheme == "http" && isLoopback(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("%w: refusing to download %s: updates need HTTPS", errInsecureURL, rawURL)
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isStrongETag reports whether s is a strong HTTP entity-tag (RFC 9110),
// i.e. quoted and not weak (W/...).
func isStrongETag(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return false
	}
	if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
		return false
	}
	return s[0] == '"' && s[len(s)-1] == '"'
}

func ifRangeValidator(m partMeta) string {
	if isStrongETag(m.ETag) {
		return strings.TrimSpace(m.ETag)
	}
	if lm := strings.TrimSpace(m.LastModified); lm != "" {
		return lm
	}
	return ""
}

func strongETagsConflict(cached, resp string) bool {
	return isStrongETag(cached) && isStrongETag(resp) && strings.TrimSpace(cached) != strings.TrimSpace(resp)
}

func checkedAddInt64(a, b int64) (int64, bool) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, false
	}
	return a + b, true
}

func cacheKey(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])[:24]
}

func mergeResponseMeta(rawURL string, h http.Header, total int64, prev partMeta) partMeta {
	meta := partMeta{
		URL:          rawURL,
		ETag:         strings.TrimSpace(h.Get("ETag")),
		LastModified: strings.TrimSpace(h.Get("Last-Modified")),
		TotalSize:    total,
		UpdatedAt:    time.Now().Unix(),
	}
	if meta.ETag == "" {
		meta.ETag = prev.ETag
	}
	if meta.LastModified == "" {
		meta.LastModified = prev.LastModified
	}
	if meta.TotalSize <= 0 {
		meta.TotalSize = prev.TotalSize
	}
	return meta
}

func readMeta(path string) (partMeta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return partMeta{}, err
	}
	var m partMeta
	if err := json.Unmarshal(data, &m); err != nil {
		return partMeta{}, err
	}
	return m, nil
}

func writeMeta(path string, m partMeta) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// parseContentRange parses HTTP Content-Range headers such as:
// - "bytes 900-999/1000"
// - "bytes 900-999/*"
// - "bytes */1000" (ok=true, start=-1, end=-1, total=1000)
func parseContentRange(header string) (start, end, total int64, ok bool) {
	header = strings.TrimSpace(header)
	if len(header) < 6 || !strings.EqualFold(header[:6], "bytes ") {
		return 0, 0, 0, false
	}
	spec := strings.TrimSpace(header[6:])
	rangePart, totalPart, found := strings.Cut(spec, "/")
	if !found {
		return 0, 0, 0, false
	}
	total = -1
	totalPart = strings.TrimSpace(totalPart)
	if totalPart != "*" {
		n, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || n < 0 {
			return 0, 0, 0, false
		}
		total = n
	}
	rangePart = strings.TrimSpace(rangePart)
	if rangePart == "*" {
		if total < 0 {
			return 0, 0, 0, false
		}
		return -1, -1, total, true
	}
	startStr, endStr, found := strings.Cut(rangePart, "-")
	if !found {
		return 0, 0, 0, false
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	if err1 != nil || err2 != nil || start < 0 || end < start || end == math.MaxInt64 {
		return 0, 0, 0, false
	}
	if total >= 0 && (total == 0 || end >= total) {
		return 0, 0, 0, false
	}
	return start, end, total, true
}
