package updatecache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func deterministicPayload(size int) []byte {
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = byte((i*31 + i/257 + 7) & 0xff)
	}
	return buf
}

func TestResumableSourceDropsAt90PercentAndResumes(t *testing.T) {
	payload := deterministicPayload(256 * 1024)
	dropAt := (len(payload) * 9) / 10
	wantSum := sha256.Sum256(payload)
	const etag = `"v0.0.51-archive"`

	var requests atomic.Int32
	var resumedRangeHeader atomic.Value
	var resumedIfRangeHeader atomic.Value
	var bytesServed atomic.Int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n == 1 {
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:dropAt])
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			// Abruptly close TCP connection at 90%.
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			return
		}

		rng := r.Header.Get("Range")
		resumedRangeHeader.Store(rng)
		resumedIfRangeHeader.Store(r.Header.Get("If-Range"))

		wantRange := fmt.Sprintf("bytes=%d-", dropAt)
		if rng != wantRange {
			http.Error(w, fmt.Sprintf("unexpected Range %q, want %q", rng, wantRange), http.StatusBadRequest)
			return
		}
		if r.Header.Get("If-Range") != etag {
			http.Error(w, fmt.Sprintf("unexpected If-Range %q", r.Header.Get("If-Range")), http.StatusBadRequest)
			return
		}

		rest := payload[dropAt:]
		bytesServed.Add(int64(len(rest)))
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", dropAt, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(rest)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(rest)
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		DisableAutoRetry: true,
	})

	ctx := context.Background()
	rc1, err := src.Open(ctx, srv.URL+"/deskpeer.tar.gz")
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	got1, readErr := io.ReadAll(rc1)
	_ = rc1.Close()
	if readErr == nil {
		t.Fatalf("expected error on 90%% drop, got nil (read %d bytes)", len(got1))
	}
	var dlErr *DownloadError
	if !errors.As(readErr, &dlErr) {
		t.Fatalf("expected *DownloadError, got %T (%v)", readErr, readErr)
	}

	partPath := filepath.Join(cacheDir, cacheKey(srv.URL+"/deskpeer.tar.gz")+".part")
	info, err := os.Stat(partPath)
	if err != nil {
		t.Fatalf("expected .part file preserved after drop: %v", err)
	}
	if info.Size() != int64(dropAt) {
		t.Fatalf("preserved .part size = %d, want %d", info.Size(), dropAt)
	}

	// Second attempt must resume seamlessly from 90%.
	rc2, err := src.Open(ctx, srv.URL+"/deskpeer.tar.gz")
	if err != nil {
		t.Fatalf("second Open failed: %v", err)
	}
	defer rc2.Close()
	if gotResumed := src.ActiveResumedBytes(); gotResumed != int64(dropAt) {
		t.Fatalf("ActiveResumedBytes() = %d, want %d", gotResumed, dropAt)
	}

	got2, err := io.ReadAll(rc2)
	if err != nil {
		t.Fatalf("second ReadAll failed: %v", err)
	}
	if !bytes.Equal(got2, payload) {
		t.Fatalf("resumed payload mismatch: got %d bytes, want %d", len(got2), len(payload))
	}
	if gotSum := sha256.Sum256(got2); gotSum != wantSum {
		t.Fatalf("SHA-256 mismatch after resume")
	}
	if bytesServed.Load() != int64(len(payload)-dropAt) {
		t.Fatalf("server transferred %d bytes on resume, want only remaining %d bytes", bytesServed.Load(), len(payload)-dropAt)
	}
}

func TestResumableSourceAutoReconnectsMidStream(t *testing.T) {
	payload := deterministicPayload(180 * 1024)
	cut1 := (len(payload) * 4) / 10
	cut2 := (len(payload) * 85) / 100

	var attempt atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempt.Add(1)
		switch n {
		case 1:
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:cut1])
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
		case 2:
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut1, len(payload)-1, len(payload)))
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-cut1))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[cut1:cut2])
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
		default:
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut2, len(payload)-1, len(payload)))
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-cut2))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[cut2:])
		}
	}))
	defer srv.Close()

	src := NewResumableSource(Options{
		CacheDir:       filepath.Join(t.TempDir(), "updates"),
		Client:         srv.Client(),
		MaxAutoRetries: 3,
		RetryBackoff:   []time.Duration{5 * time.Millisecond},
	})

	rc, err := src.Open(context.Background(), srv.URL+"/archive.tar.gz")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer rc.Close()

	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll with auto-reconnect failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %d bytes, want %d", len(got), len(payload))
	}
	if attempt.Load() != 3 {
		t.Fatalf("expected 3 server requests (2 auto-reconnects), got %d", attempt.Load())
	}
}

func TestResumableSourceFallsBackWhenServerIgnoresRangeOrETagChanges(t *testing.T) {
	oldPayload := deterministicPayload(64 * 1024)
	newPayload := deterministicPayload(96 * 1024)
	newPayload[0] ^= 0xff

	var phase atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if phase.Load() == 0 {
			w.Header().Set("ETag", `"old"`)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(oldPayload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(oldPayload[:40000])
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		// Simulate server returning 200 OK (If-Range mismatch / Range unsupported).
		w.Header().Set("ETag", `"new"`)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(newPayload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(newPayload)
	}))
	defer srv.Close()

	src := NewResumableSource(Options{
		CacheDir:         filepath.Join(t.TempDir(), "updates"),
		Client:           srv.Client(),
		DisableAutoRetry: true,
	})

	rc1, err := src.Open(context.Background(), srv.URL+"/pkg.tar.gz")
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	_, _ = io.ReadAll(rc1)
	_ = rc1.Close()

	phase.Store(1)
	rc2, err := src.Open(context.Background(), srv.URL+"/pkg.tar.gz")
	if err != nil {
		t.Fatalf("fallback Open failed: %v", err)
	}
	defer rc2.Close()

	if src.ActiveResumedBytes() != 0 {
		t.Fatalf("expected ActiveResumedBytes() == 0 on 200 OK fallback, got %d", src.ActiveResumedBytes())
	}
	got, err := io.ReadAll(rc2)
	if err != nil {
		t.Fatalf("fallback ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, newPayload) {
		t.Fatalf("fallback payload mismatch: got %d bytes, want %d", len(got), len(newPayload))
	}
}

func TestResumableSourceHandles416AlreadyCompleteAndOversized(t *testing.T) {
	payload := deterministicPayload(32 * 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(payload)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	rawURL := srv.URL + "/exact.tar.gz"
	key := cacheKey(rawURL)
	partPath := filepath.Join(cacheDir, key+".part")
	metaPath := filepath.Join(cacheDir, key+".meta.json")

	// Case 1: .part already has exact total bytes, meta has TotalSize=0 -> server answers 416 bytes */total -> serves local file.
	if err := os.WriteFile(partPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(metaPath, partMeta{URL: rawURL}); err != nil {
		t.Fatal(err)
	}

	src := NewResumableSource(Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		DisableAutoRetry: true,
	})
	rc, err := src.Open(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("Open on exact 416 failed: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("exact 416 mismatch: err=%v, len=%d", err, len(got))
	}

	// Case 2: oversized .part -> server answers 416 bytes */len -> discards corrupt .part and downloads cleanly.
	oversized := append(append([]byte(nil), payload...), []byte("garbage")...)
	if err := os.WriteFile(partPath, oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(metaPath, partMeta{URL: rawURL}); err != nil {
		t.Fatal(err)
	}
	rc2, err := src.Open(context.Background(), rawURL)
	if err != nil {
		t.Fatalf("Open on oversized 416 failed: %v", err)
	}
	defer rc2.Close()
	got2, err := io.ReadAll(rc2)
	if err != nil || !bytes.Equal(got2, payload) {
		t.Fatalf("oversized 416 recovery mismatch: err=%v, len=%d", err, len(got2))
	}
}

func TestResumableSourceFollowsRedirectOnResume(t *testing.T) {
	payload := deterministicPayload(80 * 1024)
	dropAt := 48 * 1024
	var calls atomic.Int32

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/release/download" {
			http.Redirect(w, r, srv.URL+"/cdn/asset.tar.gz", http.StatusFound)
			return
		}
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("ETag", `"cdn1"`)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:dropAt])
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		if r.Header.Get("Range") != fmt.Sprintf("bytes=%d-", dropAt) {
			http.Error(w, "missing range after redirect: "+r.Header.Get("Range"), http.StatusBadRequest)
			return
		}
		w.Header().Set("ETag", `"cdn1"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", dropAt, len(payload)-1, len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[dropAt:])
	}))
	defer srv.Close()

	src := NewResumableSource(Options{
		CacheDir:       filepath.Join(t.TempDir(), "updates"),
		Client:         srv.Client(),
		MaxAutoRetries: 2,
		RetryBackoff:   []time.Duration{5 * time.Millisecond},
	})
	rc, err := src.Open(context.Background(), srv.URL+"/release/download")
	if err != nil {
		t.Fatalf("Open via redirect failed: %v", err)
	}
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("redirect resume mismatch: err=%v, len=%d", err, len(got))
	}
}

func TestResumableSourcePurgeAllRemovesPartialFiles(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "updates")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"abc.part", "abc.meta.json", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(cacheDir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := NewResumableSource(Options{CacheDir: cacheDir})
	if err := src.PurgeAll(); err != nil {
		t.Fatalf("PurgeAll failed: %v", err)
	}
	for _, removed := range []string{"abc.part", "abc.meta.json"} {
		if _, err := os.Stat(filepath.Join(cacheDir, removed)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s removed, stat err = %v", removed, err)
		}
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "keep.txt")); err != nil {
		t.Fatalf("expected unrelated keep.txt preserved, stat err = %v", err)
	}
}

func TestDefaultUpdatesRepoMatchesMyGoConfig(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg struct {
		Updates struct {
			GitHub string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Updates.GitHub != DefaultUpdatesRepo {
		t.Fatalf("DefaultUpdatesRepo = %q, mygo.json updates.github = %q", DefaultUpdatesRepo, cfg.Updates.GitHub)
	}
}
