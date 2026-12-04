package updatecache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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
	defaultMaxUpdateBytes = int64(1 << 30) // 1 GiB hard cap
	maxRedirects          = 10
	maxSubRangeChunks     = 4096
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
	MaxBytes         int64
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
	maxBytes       int64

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
	var client *http.Client
	if opts.Client == nil {
		tr := netproxy.Transport().Clone()
		tr.ResponseHeaderTimeout = defaultHeaderTimeout
		client = &http.Client{Transport: tr}
	} else {
		cloned := *opts.Client
		client = &cloned
	}
	origCheckRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("%w: stopped after %d redirects", errInsecureURL, maxRedirects)
		}
		if len(via) > 0 && strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
			return fmt.Errorf("%w: refusing redirect downgrade from https to %s", errInsecureURL, req.URL.Scheme)
		}
		if err := validateUpdateURL(req.URL.String()); err != nil {
			return err
		}
		if origCheckRedirect != nil {
			return origCheckRedirect(req, via)
		}
		return nil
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
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 || maxBytes > defaultMaxUpdateBytes {
		maxBytes = defaultMaxUpdateBytes
	}
	return &ResumableSource{
		manifestURL:    manifestURL,
		cacheDir:       cacheDir,
		client:         client,
		stallTimeout:   stallTimeout,
		maxAutoRetries: maxRetries,
		retryBackoff:   append([]time.Duration(nil), backoff...),
		maxBytes:       maxBytes,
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
			if errors.Is(err, errInsecureURL) {
				return nil, &DownloadError{Op: "manifest", Err: err}
			}
		} else if resp.StatusCode == http.StatusOK {
			return wrapStallReader(resp.Body, reqCancel, s.stallTimeout, true), nil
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
		if info, err := os.Lstat(partPath); err == nil && info.Mode().IsRegular() && info.Size() == cachedSize {
			if f, err := os.Open(partPath); err == nil {
				return &localPartReader{f: f}, nil
			}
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
		headers.Set("Accept-Encoding", "identity")
		if cachedSize > 0 {
			headers.Set("Range", fmt.Sprintf("bytes=%d-", cachedSize))
			if ifRange := ifRangeValidator(meta); ifRange != "" {
				headers.Set("If-Range", ifRange)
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
			start, end, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
			if !ok || start != cachedSize || end < start || strongETagsConflict(meta.ETag, resp.Header.Get("ETag")) {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				cachedSize = 0
				meta = partMeta{URL: rawURL}
				continue
			}
			effectiveTotal := total
			if effectiveTotal <= 0 && resp.ContentLength > 0 {
				sum, okAdd := checkedAddInt64(cachedSize, resp.ContentLength)
				if !okAdd {
					_ = resp.Body.Close()
					reqCancel()
					s.removePartFiles(partPath, metaPath)
					cachedSize = 0
					meta = partMeta{URL: rawURL}
					continue
				}
				effectiveTotal = sum
			}
			if (meta.TotalSize > 0 && effectiveTotal > 0 && effectiveTotal != meta.TotalSize) ||
				(meta.TotalSize > 0 && end >= meta.TotalSize) {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				cachedSize = 0
				meta = partMeta{URL: rawURL}
				continue
			}
			if effectiveTotal > s.maxBytes || end >= s.maxBytes {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				return nil, &DownloadError{Op: "open", Err: fmt.Errorf("update archive exceeds max allowed size (%d)", s.maxBytes)}
			}
			newMeta := mergeResponseMeta(rawURL, resp.Header, effectiveTotal, meta)
			_ = s.writeMeta(metaPath, newMeta)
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
				rangeEnd:        end,
				prefixRemaining: cachedSize,
				respBody:        wrapStallReader(resp.Body, reqCancel, s.stallTimeout, false),
				reqCancel:       reqCancel,
			}, nil

		case http.StatusOK:
			if resp.ContentLength > s.maxBytes {
				_ = resp.Body.Close()
				reqCancel()
				s.removePartFiles(partPath, metaPath)
				return nil, &DownloadError{Op: "open", Err: fmt.Errorf("update archive exceeds max allowed size (%d)", s.maxBytes)}
			}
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
			_ = s.writeMeta(metaPath, newMeta)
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
				rangeEnd:   -1,
				appendFile: f,
				respBody:   wrapStallReader(resp.Body, reqCancel, s.stallTimeout, true),
				reqCancel:  reqCancel,
			}, nil

		case http.StatusRequestedRangeNotSatisfiable:
			contentRange := resp.Header.Get("Content-Range")
			_ = resp.Body.Close()
			reqCancel()
			start, _, total, ok := parseContentRange(contentRange)
			if ok && start == -1 && total > 0 && cachedSize == total && (meta.TotalSize <= 0 || total == meta.TotalSize) && total <= s.maxBytes {
				newMeta := mergeResponseMeta(rawURL, resp.Header, total, meta)
				_ = s.writeMeta(metaPath, newMeta)
				s.resumedBytes.Store(cachedSize)
				if info, err := os.Lstat(partPath); err == nil && info.Mode().IsRegular() && info.Size() == cachedSize {
					if f, err := os.Open(partPath); err == nil {
						return &localPartReader{f: f}, nil
					}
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
			if errors.Is(err, errInsecureURL) {
				return nil, nil, &DownloadError{Op: "request", Err: err}
			}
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

func (s *ResumableSource) backoffDuration(attempt int) time.Duration {
	if attempt < 0 || len(s.retryBackoff) == 0 {
		return 500 * time.Millisecond
	}
	if attempt >= len(s.retryBackoff) {
		return s.retryBackoff[len(s.retryBackoff)-1]
	}
	return s.retryBackoff[attempt]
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
