package updatecache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// DefaultUpdatesRepo is the GitHub repository hosting signed DeskPeer desktop updates.
const DefaultUpdatesRepo = "Syngnat/deskpeer-updates"

const (
	defaultStallTimeout   = 60 * time.Second
	defaultHeaderTimeout  = 30 * time.Second
	defaultMaxAutoRetries = 3
	defaultUserAgent      = "mygo-updater"
)

var defaultRetryBackoff = []time.Duration{
	500 * time.Millisecond,
	1500 * time.Millisecond,
	3 * time.Second,
}

// DownloadError wraps network, HTTP status, or stream I/O failures from Open
// so callers can preserve partial update cache files for resumable retry while
// purging corrupt caches on signature or integrity failures.
type DownloadError struct {
	Op  string
	Err error
}

func (e *DownloadError) Error() string {
	if e == nil {
		return ""
	}
	if e.Op == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("%s: %v", e.Op, e.Err)
}

func (e *DownloadError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Options configures a ResumableSource.
type Options struct {
	ManifestURL      string
	CacheDir         string
	Client           *http.Client
	StallTimeout     time.Duration
	MaxAutoRetries   int
	DisableAutoRetry bool
	RetryBackoff     []time.Duration
}

type partMeta struct {
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	TotalSize    int64  `json:"total_size,omitempty"`
	UpdatedAt    int64  `json:"updated_at"`
}

// ResumableSource implements mygo.UpdateSource with persistent .part caching,
// HTTP Range/If-Range resumption, and bounded mid-stream reconnect retries.
type ResumableSource struct {
	manifestURL    string
	cacheDir       string
	client         *http.Client
	stallTimeout   time.Duration
	maxAutoRetries int
	retryBackoff   []time.Duration

	mu           sync.Mutex
	resumedBytes atomic.Int64
}

// DefaultManifestURL returns the GitHub Releases latest manifest URL for goos/goarch.
func DefaultManifestURL(repo, goos, goarch string) string {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		repo = DefaultUpdatesRepo
	}
	return "https://github.com/" + repo + "/releases/latest/download/update-" + goos + "-" + goarch + ".json"
}

// DefaultCacheDir returns the OS cache directory used for partial update archives.
func DefaultCacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(dir) != "" {
		return filepath.Join(dir, "DeskPeer", "updates")
	}
	return filepath.Join(os.TempDir(), "DeskPeer", "updates")
}

// NewResumableSource creates a resumable update source with safe defaults.
func NewResumableSource(opts Options) *ResumableSource {
	manifestURL := strings.TrimSpace(opts.ManifestURL)
	if manifestURL == "" {
		manifestURL = DefaultManifestURL(DefaultUpdatesRepo, runtime.GOOS, runtime.GOARCH)
	}
	cacheDir := strings.TrimSpace(opts.CacheDir)
	if cacheDir == "" {
		cacheDir = DefaultCacheDir()
	}
	client := opts.Client
	if client == nil {
		tr := netproxy.Transport().Clone()
		tr.ResponseHeaderTimeout = defaultHeaderTimeout
		client = &http.Client{Transport: tr}
	}
	stallTimeout := opts.StallTimeout
	if stallTimeout <= 0 {
		stallTimeout = defaultStallTimeout
	}
	maxRetries := opts.MaxAutoRetries
	switch {
	case opts.DisableAutoRetry || opts.MaxAutoRetries < 0:
		maxRetries = 0
	case opts.MaxAutoRetries == 0:
		maxRetries = defaultMaxAutoRetries
	}
	backoff := opts.RetryBackoff
	if len(backoff) == 0 {
		backoff = defaultRetryBackoff
	}
	return &ResumableSource{
		manifestURL:    manifestURL,
		cacheDir:       cacheDir,
		client:         client,
		stallTimeout:   stallTimeout,
		maxAutoRetries: maxRetries,
		retryBackoff:   append([]time.Duration(nil), backoff...),
	}
}

// ActiveResumedBytes returns the number of cached bytes reused at the start of
// the most recent Open call.
func (s *ResumableSource) ActiveResumedBytes() int64 {
	if s == nil {
		return 0
	}
	return s.resumedBytes.Load()
}

// PurgeAll deletes all partial archive and metadata files from CacheDir.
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
		if !strings.HasSuffix(name, ".part") && !strings.HasSuffix(name, ".meta.json") {
			continue
		}
		if err := os.Remove(filepath.Join(s.cacheDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Manifest fetches the platform update manifest JSON stream with transient retries.
func (s *ResumableSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	if err := validateUpdateURL(s.manifestURL); err != nil {
		return nil, &DownloadError{Op: "manifest", Err: err}
	}
	var lastErr error
	for attempt := 0; attempt <= s.maxAutoRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		resp, reqCancel, err := s.doRequest(ctx, s.manifestURL, http.Header{})
		if err != nil {
			lastErr = err
		} else if resp.StatusCode == http.StatusOK {
			return wrapStallReader(resp.Body, reqCancel, s.stallTimeout), nil
		} else {
			_ = resp.Body.Close()
			reqCancel()
			lastErr = fmt.Errorf("unexpected HTTP %d fetching manifest", resp.StatusCode)
			if !isRetryableStatus(resp.StatusCode) {
				return nil, &DownloadError{Op: "manifest", Err: lastErr}
			}
		}
		if attempt < s.maxAutoRetries {
			if err := sleepWithContext(ctx, s.backoffDuration(attempt)); err != nil {
				return nil, err
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, &DownloadError{Op: "manifest", Err: lastErr}
}

// Open opens rawURL for reading, resuming from a verified .part cache if present.
func (s *ResumableSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	if err := validateUpdateURL(rawURL); err != nil {
		return nil, &DownloadError{Op: "open", Err: err}
	}

	s.mu.Lock()
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		s.mu.Unlock()
		return nil, &DownloadError{Op: "prepare cache dir", Err: err}
	}
	key := cacheKey(rawURL)
	s.pruneStaleLocked(key)
	partPath := filepath.Join(s.cacheDir, key+".part")
	metaPath := filepath.Join(s.cacheDir, key+".meta.json")
	cachedSize, meta := s.inspectCacheLocked(rawURL, partPath, metaPath)
	s.mu.Unlock()

	if cachedSize > 0 && meta.TotalSize > 0 && cachedSize == meta.TotalSize {
		s.resumedBytes.Store(cachedSize)
		f, err := os.Open(partPath)
		if err == nil {
			return &localPartReader{f: f}, nil
		}
		cachedSize = 0
		s.resumedBytes.Store(0)
	}

	return s.openWithRangeProbe(ctx, rawURL, partPath, metaPath, cachedSize, meta)
}

func (s *ResumableSource) openWithRangeProbe(
	ctx context.Context,
	rawURL, partPath, metaPath string,
	cachedSize int64,
	meta partMeta,
) (io.ReadCloser, error) {
	for fallbacks := 0; fallbacks < 2; fallbacks++ {
		headers := http.Header{}
		if cachedSize > 0 {
			headers.Set("Range", fmt.Sprintf("bytes=%d-", cachedSize))
			if meta.ETag != "" {
				headers.Set("If-Range", meta.ETag)
			} else if meta.LastModified != "" {
				headers.Set("If-Range", meta.LastModified)
			}
		}

		resp, reqCancel, err := s.doRequestWithRetry(ctx, rawURL, headers)
		if err != nil {
			return nil, err
		}

		switch resp.StatusCode {
		case http.StatusPartialContent:
			if cachedSize <= 0 {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				continue
			}
			start, _, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
			if !ok || start != cachedSize {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				cachedSize = 0
				meta = partMeta{URL: rawURL}
				continue
			}
			if total <= 0 && resp.ContentLength > 0 {
				total = cachedSize + resp.ContentLength
			}
			newMeta := mergeResponseMeta(rawURL, resp.Header, total, meta)
			_ = writeMeta(metaPath, newMeta)
			s.resumedBytes.Store(cachedSize)
			return &resumableReader{
				ctx:             ctx,
				src:             s,
				rawURL:          rawURL,
				partPath:        partPath,
				metaPath:        metaPath,
				meta:            newMeta,
				offset:          cachedSize,
				totalSize:       newMeta.TotalSize,
				prefixRemaining: cachedSize,
				respBody:        wrapStallReader(resp.Body, reqCancel, s.stallTimeout),
				reqCancel:       reqCancel,
			}, nil

		case http.StatusOK:
			s.removePartFiles(partPath, metaPath)
			f, err := os.OpenFile(partPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				_ = resp.Body.Close()
				reqCancel()
				return nil, &DownloadError{Op: "create part file", Err: err}
			}
			var total int64
			if resp.ContentLength > 0 {
				total = resp.ContentLength
			}
			newMeta := mergeResponseMeta(rawURL, resp.Header, total, partMeta{URL: rawURL})
			_ = writeMeta(metaPath, newMeta)
			s.resumedBytes.Store(0)
			return &resumableReader{
				ctx:        ctx,
				src:        s,
				rawURL:     rawURL,
				partPath:   partPath,
				metaPath:   metaPath,
				meta:       newMeta,
				offset:     0,
				totalSize:  newMeta.TotalSize,
				appendFile: f,
				respBody:   wrapStallReader(resp.Body, reqCancel, s.stallTimeout),
				reqCancel:  reqCancel,
			}, nil

		case http.StatusRequestedRangeNotSatisfiable:
			contentRange := resp.Header.Get("Content-Range")
			_ = resp.Body.Close()
			reqCancel()
			_, _, total, ok := parseContentRange(contentRange)
			if ok && total > 0 && cachedSize == total {
				newMeta := mergeResponseMeta(rawURL, resp.Header, total, meta)
				_ = writeMeta(metaPath, newMeta)
				s.resumedBytes.Store(cachedSize)
				f, err := os.Open(partPath)
				if err == nil {
					return &localPartReader{f: f}, nil
				}
			}
			s.removePartFiles(partPath, metaPath)
			cachedSize = 0
			meta = partMeta{URL: rawURL}
			continue

		default:
			_ = resp.Body.Close()
			reqCancel()
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
				s.removePartFiles(partPath, metaPath)
			}
			return nil, &DownloadError{
				Op:  "open",
				Err: fmt.Errorf("unexpected HTTP %d downloading update", resp.StatusCode),
			}
		}
	}
	return nil, &DownloadError{Op: "open", Err: errors.New("exhausted fallback attempts")}
}

func (s *ResumableSource) doRequestWithRetry(ctx context.Context, rawURL string, headers http.Header) (*http.Response, context.CancelFunc, error) {
	var lastErr error
	for attempt := 0; attempt <= s.maxAutoRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		resp, reqCancel, err := s.doRequest(ctx, rawURL, headers)
		if err == nil {
			if !isRetryableStatus(resp.StatusCode) || attempt == s.maxAutoRetries {
				return resp, reqCancel, nil
			}
			_ = resp.Body.Close()
			reqCancel()
			lastErr = fmt.Errorf("HTTP %d from update server", resp.StatusCode)
		} else {
			lastErr = err
		}
		if attempt < s.maxAutoRetries {
			if err := sleepWithContext(ctx, s.backoffDuration(attempt)); err != nil {
				return nil, nil, err
			}
		}
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	return nil, nil, &DownloadError{Op: "request", Err: lastErr}
}

func (s *ResumableSource) doRequest(ctx context.Context, rawURL string, headers http.Header) (*http.Response, context.CancelFunc, error) {
	reqCtx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return resp, cancel, nil
}

func (s *ResumableSource) inspectCacheLocked(rawURL, partPath, metaPath string) (int64, partMeta) {
	meta, err := readMeta(metaPath)
	if err != nil || meta.URL != rawURL {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	info, err := os.Stat(partPath)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		_ = os.Remove(partPath)
		_ = os.Remove(metaPath)
		return 0, partMeta{URL: rawURL}
	}
	if meta.TotalSize > 0 && info.Size() > meta.TotalSize {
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
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".meta.json") {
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

func (s *ResumableSource) backoffDuration(attempt int) time.Duration {
	if attempt < 0 || len(s.retryBackoff) == 0 {
		return 500 * time.Millisecond
	}
	if attempt >= len(s.retryBackoff) {
		return s.retryBackoff[len(s.retryBackoff)-1]
	}
	return s.retryBackoff[attempt]
}

type localPartReader struct {
	f *os.File
}

func (r *localPartReader) Read(p []byte) (int, error) {
	return r.f.Read(p)
}

func (r *localPartReader) Close() error {
	return r.f.Close()
}

type resumableReader struct {
	ctx      context.Context
	src      *ResumableSource
	rawURL   string
	partPath string
	metaPath string
	meta     partMeta

	offset          int64
	totalSize       int64
	prefixRemaining int64
	prefixFile      *os.File
	appendFile      *os.File
	respBody        io.ReadCloser
	reqCancel       context.CancelFunc
	autoRetries     int
	closed          bool
}

func (r *resumableReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.ErrClosedPipe
	}
	if r.ctx.Err() != nil {
		return 0, r.ctx.Err()
	}

	if r.prefixRemaining > 0 {
		if r.prefixFile == nil {
			f, err := os.Open(r.partPath)
			if err != nil {
				return 0, &DownloadError{Op: "open cached prefix", Err: err}
			}
			r.prefixFile = f
		}
		chunk := p
		if int64(len(chunk)) > r.prefixRemaining {
			chunk = p[:r.prefixRemaining]
		}
		n, err := r.prefixFile.Read(chunk)
		r.prefixRemaining -= int64(n)
		if r.prefixRemaining == 0 || errors.Is(err, io.EOF) {
			_ = r.prefixFile.Close()
			r.prefixFile = nil
			if r.prefixRemaining > 0 {
				return n, &DownloadError{Op: "read cached prefix", Err: io.ErrUnexpectedEOF}
			}
			err = nil
		}
		if err != nil {
			return n, &DownloadError{Op: "read cached prefix", Err: err}
		}
		if n > 0 {
			return n, nil
		}
	}

	for {
		if r.ctx.Err() != nil {
			return 0, r.ctx.Err()
		}
		if r.appendFile == nil {
			f, err := os.OpenFile(r.partPath, os.O_WRONLY|os.O_CREATE, 0o600)
			if err != nil {
				return 0, &DownloadError{Op: "open part append", Err: err}
			}
			if err := f.Truncate(r.offset); err != nil {
				_ = f.Close()
				return 0, &DownloadError{Op: "truncate part file", Err: err}
			}
			if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
				_ = f.Close()
				return 0, &DownloadError{Op: "seek part file", Err: err}
			}
			r.appendFile = f
		}

		n, err := r.respBody.Read(p)
		if n > 0 {
			if _, werr := r.appendFile.Write(p[:n]); werr != nil {
				return 0, &DownloadError{Op: "write part file", Err: werr}
			}
			r.offset += int64(n)
		}

		if err == nil {
			return n, nil
		}
		if errors.Is(err, io.EOF) {
			if r.totalSize > 0 && r.offset < r.totalSize {
				err = io.ErrUnexpectedEOF
			} else {
				_ = r.appendFile.Sync()
				_ = r.appendFile.Close()
				r.appendFile = nil
				return n, io.EOF
			}
		}

		if r.ctx.Err() != nil {
			return n, r.ctx.Err()
		}
		if r.appendFile != nil {
			_ = r.appendFile.Sync()
		}
		if r.autoRetries >= r.src.maxAutoRetries {
			return n, &DownloadError{Op: "stream update", Err: err}
		}

		if r.reconnect() {
			if n > 0 {
				return n, nil
			}
			continue
		}
		if r.ctx.Err() != nil {
			return n, r.ctx.Err()
		}
		return n, &DownloadError{Op: "stream update", Err: err}
	}
}

func (r *resumableReader) reconnect() bool {
	r.closeActiveResponse()
	for r.autoRetries < r.src.maxAutoRetries {
		delay := r.src.backoffDuration(r.autoRetries)
		r.autoRetries++
		if err := sleepWithContext(r.ctx, delay); err != nil {
			return false
		}
		headers := http.Header{}
		headers.Set("Range", fmt.Sprintf("bytes=%d-", r.offset))
		if r.meta.ETag != "" {
			headers.Set("If-Range", r.meta.ETag)
		} else if r.meta.LastModified != "" {
			headers.Set("If-Range", r.meta.LastModified)
		}
		resp, reqCancel, err := r.src.doRequest(r.ctx, r.rawURL, headers)
		if err != nil {
			continue
		}
		if resp.StatusCode == http.StatusPartialContent {
			start, _, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
			if ok && start == r.offset {
				if total > 0 {
					r.totalSize = total
				}
				r.meta = mergeResponseMeta(r.rawURL, resp.Header, r.totalSize, r.meta)
				_ = writeMeta(r.metaPath, r.meta)
				r.respBody = wrapStallReader(resp.Body, reqCancel, r.src.stallTimeout)
				r.reqCancel = reqCancel
				return true
			}
		}
		if resp.StatusCode == http.StatusOK {
			// Upstream asset changed mid-download; clear stale part and fail so caller retries cleanly from byte 0.
			_ = resp.Body.Close()
			reqCancel()
			if r.appendFile != nil {
				_ = r.appendFile.Close()
				r.appendFile = nil
			}
			r.src.removePartFiles(r.partPath, r.metaPath)
			return false
		}
		_ = resp.Body.Close()
		reqCancel()
	}
	return false
}

func (r *resumableReader) closeActiveResponse() {
	if r.respBody != nil {
		_ = r.respBody.Close()
		r.respBody = nil
	}
	if r.reqCancel != nil {
		r.reqCancel()
		r.reqCancel = nil
	}
}

func (r *resumableReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	var firstErr error
	if r.prefixFile != nil {
		if err := r.prefixFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.prefixFile = nil
	}
	if r.appendFile != nil {
		if err := r.appendFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.appendFile = nil
	}
	if r.respBody != nil {
		if err := r.respBody.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.respBody = nil
	}
	if r.reqCancel != nil {
		r.reqCancel()
		r.reqCancel = nil
	}
	return firstErr
}

type stallReader struct {
	body   io.ReadCloser
	cancel context.CancelFunc
	timer  *time.Timer
	limit  time.Duration
}

func wrapStallReader(body io.ReadCloser, cancel context.CancelFunc, limit time.Duration) io.ReadCloser {
	if limit <= 0 {
		return body
	}
	return &stallReader{
		body:   body,
		cancel: cancel,
		timer:  time.AfterFunc(limit, cancel),
		limit:  limit,
	}
}

func (s *stallReader) Read(p []byte) (int, error) {
	n, err := s.body.Read(p)
	if n > 0 {
		s.timer.Reset(s.limit)
	}
	return n, err
}

func (s *stallReader) Close() error {
	s.timer.Stop()
	err := s.body.Close()
	s.cancel()
	return err
}

func validateUpdateURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme == "http" && isLoopback(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("refusing to download %s: updates need HTTPS", rawURL)
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || (code >= 500 && code <= 599)
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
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
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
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
	if err1 != nil || err2 != nil || start < 0 || end < start {
		return 0, 0, 0, false
	}
	return start, end, total, true
}
