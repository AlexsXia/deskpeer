package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/updatecache"
)

func TestUpdateProgressClamps(t *testing.T) {
	a := &app{}
	a.updates.downloaded = 5
	a.updates.total = 10
	if got := a.updateProgress(); got != 0.5 {
		t.Fatalf("updateProgress() = %v, want 0.5", got)
	}
	a.updates.downloaded = 20
	if got := a.updateProgress(); got != 1 {
		t.Fatalf("updateProgress() = %v, want 1", got)
	}
	a.updates.total = 0
	if got := a.updateProgress(); got != 0 {
		t.Fatalf("updateProgress() = %v, want 0 for unknown total", got)
	}
}

func TestUpdateSize(t *testing.T) {
	if got := updateSize(0); got != "—" {
		t.Fatalf("updateSize(0) = %q", got)
	}
	if got := updateSize(1024 * 1024); got != "1.0 MB" {
		t.Fatalf("updateSize(1MiB) = %q", got)
	}
}

func TestSelectLocalizedReleaseNotes(t *testing.T) {
	bilingual := `### 中文

- 修复隐私黑屏恢复问题
- 优化连接稳定性

### English

- Fix blackout curtain restoration
- Improve connection stability`

	if got := selectLocalizedReleaseNotes(bilingual, "zh-Hans"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("zh-Hans got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, "zh-CN"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("zh-CN got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, "en"); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("en got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, ""); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("empty locale got = %q", got)
	}

	withDownloads := "## Downloads\n\nDownload installer links\n\n" + bilingual
	if got := selectLocalizedReleaseNotes(withDownloads, "zh-Hans"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("withDownloads zh-Hans got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(withDownloads, "en-US"); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("withDownloads en-US got = %q", got)
	}

	legacy := "- Fix crash\n- Improve speed"
	if got := selectLocalizedReleaseNotes(legacy, "zh-Hans"); got != legacy {
		t.Fatalf("legacy passthrough got = %q", got)
	}

	zhOnly := "### 中文\n\n- 仅中文说明"
	if got := selectLocalizedReleaseNotes(zhOnly, "en"); got != "- 仅中文说明" {
		t.Fatalf("zhOnly fallback got = %q", got)
	}

	enOnly := "### English\n\n- English only note"
	if got := selectLocalizedReleaseNotes(enOnly, "zh-Hans"); got != "- English only note" {
		t.Fatalf("enOnly fallback got = %q", got)
	}
}

func TestRecordUpdateProgressDoesNotSpikeSpeedDuringResumedPrefix(t *testing.T) {
	payload := make([]byte, 1000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=900-" {
			http.Error(w, "missing range", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Range", "bytes 900-999/1000")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[900:])
	}))
	defer srv.Close()

	cacheDir := filepath.Join(t.TempDir(), "updates")
	src := updatecache.NewResumableSource(updatecache.Options{
		CacheDir:         cacheDir,
		Client:           srv.Client(),
		DisableAutoRetry: true,
	})
	// Prime a 900-byte .part file by opening an endpoint that drops after 900 bytes,
	// or drive ActiveResumedBytes directly through two opens.
	srvDrop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=900-" {
			w.Header().Set("Content-Range", "bytes 900-999/1000")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[900:])
			return
		}
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload[:900])
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	}))
	defer srvDrop.Close()

	rc1, err := src.Open(t.Context(), srvDrop.URL+"/pkg.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	for {
		_, rerr := rc1.Read(buf)
		if rerr != nil {
			break
		}
	}
	_ = rc1.Close()

	rc2, err := src.Open(t.Context(), srvDrop.URL+"/pkg.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer rc2.Close()

	a := &app{}
	a.updates.source.Store(src)
	a.updates.downloadSeq = 1
	a.updates.phase = updateDownloading

	a.recordUpdateProgress(1, 900, 1000)
	if got := a.updateProgress(); got != 0.9 {
		t.Fatalf("updateProgress at resumed offset = %v, want 0.9", got)
	}
	if a.updates.speed != 0 {
		t.Fatalf("expected speed == 0 during resumed prefix replay, got %v", a.updates.speed)
	}

	// Simulate first live bytes arriving after the resumed prefix, then 300ms later.
	a.recordUpdateProgress(1, 910, 1000)
	a.updates.sampledAt = a.updates.sampledAt.Add(-500 * time.Millisecond)
	a.recordUpdateProgress(1, 960, 1000)
	if a.updates.speed <= 0 {
		t.Fatalf("expected positive download speed after resumed prefix, got %v", a.updates.speed)
	}
}
