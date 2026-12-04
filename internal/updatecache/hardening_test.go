package updatecache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStallReaderReturnsErrDownloadStalledNotCanceledAndPreservesPart(t *testing.T) {
	payload := deterministicPayload(32 * 1024)
	partial := 16 * 1024
	releaseServer := make(chan struct{})
	defer close(releaseServer)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"stall-v1"`)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload[:partial])
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-releaseServer:
		}
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		StallTimeout:     80 * time.Millisecond,
		DisableAutoRetry: true,
	})

	rc, err := src.Open(context.Background(), srv.URL+"/stalled.tar.gz")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	_, readErr := io.ReadAll(rc)
	_ = rc.Close()

	if readErr == nil {
		t.Fatal("expected stall error, got nil")
	}
	if !errors.Is(readErr, ErrDownloadStalled) {
		t.Fatalf("expected errors.Is(err, ErrDownloadStalled), got %v", readErr)
	}
	if errors.Is(readErr, context.Canceled) {
		t.Fatalf("stall error must NOT wrap context.Canceled, got %v", readErr)
	}
	var dlErr *DownloadError
	if !errors.As(readErr, &dlErr) {
		t.Fatalf("expected *DownloadError, got %T (%v)", readErr, readErr)
	}

	partPath := filepath.Join(cacheDir, cacheKey(srv.URL+"/stalled.tar.gz")+".part")
	info, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("expected .part preserved after stall: %v", err)
	}
	if info.Size() != int64(partial) {
		t.Fatalf("preserved .part size = %d, want %d", info.Size(), partial)
	}
}

func TestStallTimerWaitsUntilPrefixReplayFinishes(t *testing.T) {
	payload := deterministicPayload(24 * 1024)
	cachedLen := 16 * 1024
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cachedLen) {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		w.Header().Set("ETag", `"prefix-v1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cachedLen, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-cachedLen))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[cachedLen:])
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rawURL := srv.URL + "/prefix.tar.gz"
	key := cacheKey(rawURL)
	if err := os.WriteFile(filepath.Join(cacheDir, key+".part"), payload[:cachedLen], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(filepath.Join(cacheDir, key+".meta.json"), partMeta{
		URL:       rawURL,
		ETag:      `"prefix-v1"`,
		TotalSize: int64(len(payload)),
	}); err != nil {
		t.Fatal(err)
	}

	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		StallTimeout:     60 * time.Millisecond,
		DisableAutoRetry: true,
	})

	rc, err := src.Open(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer rc.Close()

	// Replay prefix slower than StallTimeout to confirm timer is not armed yet.
	var got bytes.Buffer
	buf := make([]byte, 4096)
	for got.Len() < cachedLen {
		time.Sleep(35 * time.Millisecond)
		n, rerr := rc.Read(buf)
		if n > 0 {
			got.Write(buf[:n])
		}
		if rerr != nil {
			t.Fatalf("unexpected error during slow prefix replay: %v", rerr)
		}
	}
	rest, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("reading network tail after slow prefix replay failed: %v", err)
	}
	got.Write(rest)
	if !bytes.Equal(got.Bytes(), payload) {
		t.Fatalf("payload mismatch after slow prefix replay: got %d, want %d", got.Len(), len(payload))
	}
}

func TestCheckRedirectBlocksHTTPSDowngradeAndNonLoopbackHTTP(t *testing.T) {
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("insecure"))
	}))
	defer plainSrv.Close()

	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/downgrade":
			http.Redirect(w, r, plainSrv.URL+"/pkg.tar.gz", http.StatusFound)
		case "/ext-http":
			http.Redirect(w, r, "http://example.com/pkg.tar.gz", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer tlsSrv.Close()

	src := NewResumableSource(Options{
		CacheDir:         filepath.Join(t.TempDir(), "updates"),
		Client:           tlsSrv.Client(),
		DisableAutoRetry: true,
	})

	for _, path := range []string{"/downgrade", "/ext-http", "/loop"} {
		rc, err := src.Open(context.Background(), tlsSrv.URL+path)
		if err == nil {
			_ = rc.Close()
			t.Fatalf("Open(%s) unexpectedly succeeded", path)
		}
		if !errors.Is(err, errInsecureURL) {
			t.Fatalf("Open(%s) error = %v, want wrapped errInsecureURL", path, err)
		}
	}
}

func TestWeakETagSkippedInIfRangeAndFallsBackToLastModified(t *testing.T) {
	payload := deterministicPayload(8192)
	cachedLen := 4096
	const lastMod = "Wed, 02 Dec 2026 10:00:00 GMT"

	var sawIfRange atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawIfRange.Store(r.Header.Get("If-Range"))
		w.Header().Set("ETag", `W/"weak-v1"`)
		w.Header().Set("Last-Modified", lastMod)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cachedLen, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-cachedLen))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[cachedLen:])
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rawURL := srv.URL + "/weak.tar.gz"
	key := cacheKey(rawURL)
	if err := os.WriteFile(filepath.Join(cacheDir, key+".part"), payload[:cachedLen], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(filepath.Join(cacheDir, key+".meta.json"), partMeta{
		URL:          rawURL,
		ETag:         `W/"weak-v1"`,
		LastModified: lastMod,
		TotalSize:    int64(len(payload)),
	}); err != nil {
		t.Fatal(err)
	}

	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		DisableAutoRetry: true,
	})
	rc, err := src.Open(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: err=%v, len=%d", err, len(got))
	}
	if gotIfRange, _ := sawIfRange.Load().(string); gotIfRange != lastMod {
		t.Fatalf("If-Range = %q, want Last-Modified fallback %q", gotIfRange, lastMod)
	}

	if isStrongETag(`W/"abc"`) || isStrongETag(`w/"abc"`) || isStrongETag(`abc`) || isStrongETag("") || isStrongETag(`"`) {
		t.Fatal("isStrongETag accepted invalid/weak ETag")
	}
	if !isStrongETag(`"abc"`) || !isStrongETag(` "abc" `) {
		t.Fatal("isStrongETag rejected valid strong ETag")
	}
}

func Test206ValidatorAndTotalSizeMismatchRestartsCleanly(t *testing.T) {
	oldPayload := deterministicPayload(10 * 1024)
	newPayload := deterministicPayload(12 * 1024)
	newPayload[0] ^= 0x5a

	for _, mode := range []string{"etag-mismatch", "total-mismatch"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n == 1 && r.Header.Get("Range") != "" {
					if mode == "etag-mismatch" {
						w.Header().Set("ETag", `"new-strong"`)
						w.Header().Set("Content-Range", fmt.Sprintf("bytes 5120-%d/%d", len(oldPayload)-1, len(oldPayload)))
					} else {
						w.Header().Set("ETag", `"old-strong"`)
						w.Header().Set("Content-Range", fmt.Sprintf("bytes 5120-%d/%d", len(newPayload)-1, len(newPayload)))
					}
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(newPayload[5120:])
					return
				}
				w.Header().Set("ETag", `"new-strong"`)
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(newPayload)))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(newPayload)
			}))
			defer srv.Close()

			cacheDir := filepath.Join(t.TempDir(), "updates")
			if err := os.MkdirAll(cacheDir, 0o700); err != nil {
				t.Fatal(err)
			}
			rawURL := srv.URL + "/mismatch.tar.gz"
			key := cacheKey(rawURL)
			if err := os.WriteFile(filepath.Join(cacheDir, key+".part"), oldPayload[:5120], 0o600); err != nil {
				t.Fatal(err)
			}
			if err := writeMeta(filepath.Join(cacheDir, key+".meta.json"), partMeta{
				URL:       rawURL,
				ETag:      `"old-strong"`,
				TotalSize: int64(len(oldPayload)),
			}); err != nil {
				t.Fatal(err)
			}

			src := NewResumableSource(Options{
				CacheDir:         cacheDir,
				Client:           srv.Client(),
				DisableAutoRetry: true,
			})
			rc, err := src.Open(context.Background(), rawURL)
			if err != nil {
				t.Fatalf("Open failed: %v", err)
			}
			got, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatalf("ReadAll failed: %v", err)
			}
			if !bytes.Equal(got, newPayload) {
				t.Fatalf("expected fresh payload after 206 mismatch, got %d want %d", len(got), len(newPayload))
			}
			if calls.Load() != 2 {
				t.Fatalf("expected 2 requests (mismatch 206 + fresh 200), got %d", calls.Load())
			}
		})
	}
}

func TestParseContentRangeBoundsAndOverflow(t *testing.T) {
	bad := []string{
		"",
		"items 0-1/2",
		"bytes 0-10/10",
		"bytes 0-11/10",
		"bytes 0-0/0",
		"bytes 10-5/20",
		"bytes -1-5/10",
		"bytes */*",
		fmt.Sprintf("bytes 0-%d/*", int64(math.MaxInt64)),
	}
	for _, h := range bad {
		if _, _, _, ok := parseContentRange(h); ok {
			t.Fatalf("parseContentRange(%q) = ok, want false", h)
		}
	}
	if s, e, tot, ok := parseContentRange("bytes 0-9/10"); !ok || s != 0 || e != 9 || tot != 10 {
		t.Fatalf("valid 0-9/10 failed: %d %d %d %v", s, e, tot, ok)
	}
	if s, e, tot, ok := parseContentRange("bytes */10"); !ok || s != -1 || e != -1 || tot != 10 {
		t.Fatalf("valid */10 failed: %d %d %d %v", s, e, tot, ok)
	}
	if _, ok := checkedAddInt64(math.MaxInt64-5, 10); ok {
		t.Fatal("checkedAddInt64 failed to detect int64 overflow")
	}
}

func TestBoundedSubRange206AdvancesWithoutBurningRetries(t *testing.T) {
	payload := deterministicPayload(10 * 1024)
	chunkSize := 2048
	initial := chunkSize

	var reqCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		rng := r.Header.Get("Range")
		if !strings.HasPrefix(rng, "bytes=") || !strings.HasSuffix(rng, "-") {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		var start int
		if _, err := fmt.Sscanf(rng, "bytes=%d-", &start); err != nil {
			http.Error(w, "parse range", http.StatusBadRequest)
			return
		}
		end := start + chunkSize - 1
		if end >= len(payload) {
			end = len(payload) - 1
		}
		slice := payload[start : end+1]
		w.Header().Set("ETag", `"chunked-v1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(slice)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(slice)
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rawURL := srv.URL + "/subrange.tar.gz"
	key := cacheKey(rawURL)
	if err := os.WriteFile(filepath.Join(cacheDir, key+".part"), payload[:initial], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(filepath.Join(cacheDir, key+".meta.json"), partMeta{
		URL:       rawURL,
		ETag:      `"chunked-v1"`,
		TotalSize: int64(len(payload)),
	}); err != nil {
		t.Fatal(err)
	}

	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		DisableAutoRetry: true, // 0 retries allowed, yet 4 sub-range 206 chunks must succeed!
	})
	rc, err := src.Open(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll across sub-range 206 chunks failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %d, want %d", len(got), len(payload))
	}
	if reqCount.Load() != 4 {
		t.Fatalf("expected 4 bounded 206 requests, got %d", reqCount.Load())
	}
}

func TestReconnectEdgeCases416And404And200AtZeroAndNilGuard(t *testing.T) {
	t.Run("416-at-exact-eof-on-reconnect", func(t *testing.T) {
		payload := deterministicPayload(4096)
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				// Send full payload without Content-Length then drop connection before sending chunked terminator.
				w.Header().Set("ETag", `"eof-416"`)
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)+100)) // lie about extra bytes so client expects more?
				// Better: hijack after full payload with chunked/unknown length? Wait: if Content-Length == len(payload)+1, totalSize mismatches 416.
				// Use unknown Content-Length (Transfer-Encoding: chunked) and close abruptly after sending all bytes.
				w.Header().Del("Content-Length")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload)
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(payload)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer srv.Close()

		src := NewResumableSource(Options{
			CacheDir:       filepath.Join(t.TempDir(), "updates"),
			Client:         srv.Client(),
			MaxAutoRetries: 2,
			RetryBackoff:   []time.Duration{5 * time.Millisecond},
		})
		rc, err := src.Open(context.Background(), srv.URL+"/eof416.tar.gz")
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("expected clean EOF via 416 on reconnect, got %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("payload mismatch: got %d want %d", len(got), len(payload))
		}
	})

	t.Run("404-on-reconnect-fails-fast-and-cleans-part", func(t *testing.T) {
		payload := deterministicPayload(8192)
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload[:4096])
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		cacheDir := filepath.Join(t.TempDir(), "updates")
		src := NewResumableSource(Options{
			CacheDir:       cacheDir,
			Client:         srv.Client(),
			MaxAutoRetries: 5,
			RetryBackoff:   []time.Duration{5 * time.Millisecond},
		})
		rawURL := srv.URL + "/gone.tar.gz"
		rc, err := src.Open(context.Background(), rawURL)
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		_, err = io.ReadAll(rc)
		if err == nil {
			t.Fatal("expected error on 404 reconnect")
		}
		// Calling Read again after failed reconnect must NOT panic on nil respBody!
		if _, err2 := rc.Read(make([]byte, 16)); err2 == nil {
			t.Fatal("expected error on Read after failed reconnect")
		}
		_ = rc.Close()

		if calls.Load() != 2 {
			t.Fatalf("expected fast fail on 404 (2 total requests), got %d", calls.Load())
		}
		key := cacheKey(rawURL)
		if _, statErr := os.Stat(filepath.Join(cacheDir, key+".part")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("expected .part removed on 404 reconnect, stat err=%v", statErr)
		}
	})

	t.Run("200-at-offset-0-adopted-on-reconnect", func(t *testing.T) {
		payload := deterministicPayload(4096)
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
				w.WriteHeader(http.StatusOK)
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
				// Drop before sending any body bytes (offset == 0).
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		}))
		defer srv.Close()

		src := NewResumableSource(Options{
			CacheDir:       filepath.Join(t.TempDir(), "updates"),
			Client:         srv.Client(),
			MaxAutoRetries: 2,
			RetryBackoff:   []time.Duration{5 * time.Millisecond},
		})
		rc, err := src.Open(context.Background(), srv.URL+"/zero.tar.gz")
		if err != nil {
			t.Fatalf("Open failed: %v", err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("expected clean 200 adoption at offset 0: err=%v, len=%d", err, len(got))
		}
	})
}

func TestAcceptEncodingIdentityAndMaxBytesGuard(t *testing.T) {
	var sawAcceptEncoding atomic.Value
	payload := deterministicPayload(4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAcceptEncoding.Store(r.Header.Get("Accept-Encoding"))
		if r.URL.Path == "/too-big-header" {
			w.Header().Set("Content-Length", "10000")
			w.WriteHeader(http.StatusOK)
			return
		}
		// Chunked stream exceeding cap without Content-Length
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		MaxBytes:         2048,
		DisableAutoRetry: true,
	})

	if rc, err := src.Open(context.Background(), srv.URL+"/too-big-header"); err == nil {
		_ = rc.Close()
		t.Fatal("expected error when Content-Length exceeds MaxBytes")
	}
	if got, _ := sawAcceptEncoding.Load().(string); got != "identity" {
		t.Fatalf("Accept-Encoding = %q, want %q", got, "identity")
	}

	rc, err := src.Open(context.Background(), srv.URL+"/too-big-stream")
	if err != nil {
		t.Fatalf("Open stream failed: %v", err)
	}
	_, err = io.ReadAll(rc)
	_ = rc.Close()
	if err == nil {
		t.Fatal("expected error when streamed body exceeds MaxBytes")
	}
}

func TestCacheMetaHardeningSymlinkTmpCleanupAndNoSparsePart(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	src := NewResumableSource(Options{CacheDir: cacheDir})

	// PurgeAll cleans .meta.json.tmp and .meta.json.*.tmp artifacts.
	for _, name := range []string{"a.part", "a.meta.json", "a.meta.json.tmp", "a.meta.json.12345.tmp", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(cacheDir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := src.PurgeAll(); err != nil {
		t.Fatalf("PurgeAll failed: %v", err)
	}
	for _, removed := range []string{"a.part", "a.meta.json", "a.meta.json.tmp", "a.meta.json.12345.tmp"} {
		if _, err := os.Stat(filepath.Join(cacheDir, removed)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s removed, stat err=%v", removed, err)
		}
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "keep.txt")); err != nil {
		t.Fatalf("keep.txt should remain: %v", err)
	}

	// Symlink .part must be rejected by inspectCacheLocked.
	if runtime.GOOS != "windows" {
		target := filepath.Join(t.TempDir(), "secret.txt")
		if err := os.WriteFile(target, []byte("secret-bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
		rawURL := "https://example.com/symlink.tar.gz"
		key := cacheKey(rawURL)
		partPath := filepath.Join(cacheDir, key+".part")
		metaPath := filepath.Join(cacheDir, key+".meta.json")
		if err := os.Symlink(target, partPath); err != nil {
			t.Fatal(err)
		}
		if err := writeMeta(metaPath, partMeta{URL: rawURL, TotalSize: 100}); err != nil {
			t.Fatal(err)
		}
		src.mu.Lock()
		size, _ := src.inspectCacheLocked(rawURL, partPath, metaPath)
		src.mu.Unlock()
		if size != 0 {
			t.Fatalf("expected symlink .part rejected (size=0), got %d", size)
		}
		if _, err := os.Stat(target); err != nil {
			t.Fatalf("symlink target should not be deleted: %v", err)
		}
	}

	// openAppendFile must NOT silently create a sparse file when offset > 0 and .part disappeared.
	missingPart := filepath.Join(cacheDir, "missing.part")
	r := &resumableReader{
		src:      src,
		partPath: missingPart,
		offset:   4096,
	}
	if err := r.openAppendFile(); err == nil {
		r.closeAppendFile()
		t.Fatal("expected error when .part is missing at offset > 0")
	}
	if _, err := os.Stat(missingPart); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no sparse .part created, stat err=%v", err)
	}
}
