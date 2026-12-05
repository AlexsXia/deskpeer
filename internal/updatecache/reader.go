package updatecache

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// ErrDownloadStalled is returned when an active update download stops receiving
// bytes for longer than StallTimeout. It intentionally does not wrap
// context.Canceled so callers can distinguish network stalls from user cancellation.
var ErrDownloadStalled = errors.New("update download stalled")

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
	rangeEnd        int64
	subRangeChunks  int
	prefixRemaining int64
	prefixFile      *os.File
	appendFile      *os.File
	appendBuf       *bufio.Writer
	respBody        io.ReadCloser
	reqCancel       context.CancelFunc
	autoRetries     int
	totalRecoveries int
	bytesSinceRetry int64
	closed          bool
}

func (r *resumableReader) initAppendBuf() {
	if r.appendFile != nil && r.appendBuf == nil {
		r.appendBuf = bufio.NewWriterSize(r.appendFile, diskBufferSize)
	}
}

func (r *resumableReader) flushAppendFile(syncDisk bool) {
	if r.appendBuf != nil {
		_ = r.appendBuf.Flush()
	}
	if syncDisk && r.appendFile != nil {
		_ = r.appendFile.Sync()
	}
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
			info, err := os.Lstat(r.partPath)
			if err != nil {
				return 0, &DownloadError{Op: "stat cached prefix", Err: err}
			}
			if !info.Mode().IsRegular() {
				return 0, &DownloadError{Op: "stat cached prefix", Err: errors.New("cached part file is not a regular file")}
			}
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
		if r.respBody == nil {
			return 0, &DownloadError{Op: "stream update", Err: errors.New("download stream is closed")}
		}
		if r.appendFile == nil {
			if err := r.openAppendFile(); err != nil {
				return 0, err
			}
		}

		n, err := r.respBody.Read(p)
		if n > 0 {
			limit := r.src.maxBytes
			if r.totalSize > 0 && r.totalSize < limit {
				limit = r.totalSize
			}
			if r.rangeEnd >= 0 && r.rangeEnd+1 < limit {
				limit = r.rangeEnd + 1
			}
			nextOffset, okAdd := checkedAddInt64(r.offset, int64(n))
			if !okAdd || nextOffset > limit {
				r.closeActiveResponse()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return 0, &DownloadError{
					Op:  "stream update",
					Err: fmt.Errorf("download exceeded byte limit (%d > %d)", nextOffset, limit),
				}
			}
			r.initAppendBuf()
			if _, werr := r.appendBuf.Write(p[:n]); werr != nil {
				return 0, &DownloadError{Op: "write part file", Err: werr}
			}
			r.offset = nextOffset
			r.bytesSinceRetry += int64(n)
			if r.bytesSinceRetry >= retryProgressResetBytes {
				r.autoRetries = 0
			}
			r.src.reportProgress(r.offset, r.totalSize, false)
		}

		if err == nil {
			return n, nil
		}
		if errors.Is(err, io.EOF) {
			if r.rangeEnd >= 0 && r.totalSize > 0 && r.offset == r.rangeEnd+1 && r.offset < r.totalSize {
				r.flushAppendFile(true)
				r.subRangeChunks++
				if r.subRangeChunks > maxSubRangeChunks {
					r.closeActiveResponse()
					return n, &DownloadError{Op: "stream update", Err: errors.New("exceeded maximum 206 sub-range chunks")}
				}
				eof, reconnected, recErr := r.reconnect(true)
				if eof {
					r.finishAppendFile()
					return n, io.EOF
				}
				if reconnected {
					if n > 0 {
						return n, nil
					}
					continue
				}
				if r.ctx.Err() != nil {
					return n, r.ctx.Err()
				}
				return n, &DownloadError{Op: "stream update", Err: recErr}
			}
			if r.totalSize > 0 && r.offset < r.totalSize {
				err = io.ErrUnexpectedEOF
			} else {
				r.finishAppendFile()
				r.closeActiveResponse()
				r.src.reportProgress(r.offset, r.totalSize, true)
				return n, io.EOF
			}
		}

		if r.ctx.Err() != nil {
			r.flushAppendFile(false)
			return n, r.ctx.Err()
		}
		r.flushAppendFile(true)
		if !r.canAutoRetry() {
			r.closeActiveResponse()
			return n, &DownloadError{Op: "stream update", Err: err}
		}

		eof, reconnected, recErr := r.reconnect(false)
		if eof {
			r.finishAppendFile()
			return n, io.EOF
		}
		if reconnected {
			if n > 0 {
				return n, nil
			}
			continue
		}
		if r.ctx.Err() != nil {
			return n, r.ctx.Err()
		}
		if recErr != nil && !errors.Is(err, ErrDownloadStalled) {
			return n, &DownloadError{Op: "stream update", Err: recErr}
		}
		return n, &DownloadError{Op: "stream update", Err: err}
	}
}

func (r *resumableReader) canAutoRetry() bool {
	if r.src.maxAutoRetries <= 0 {
		return false
	}
	return r.autoRetries < r.src.maxAutoRetries && r.totalRecoveries < r.src.maxTotalRecover
}

func (r *resumableReader) openAppendFile() error {
	if r.offset == 0 {
		f, err := os.OpenFile(r.partPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return &DownloadError{Op: "open part append", Err: err}
		}
		r.appendFile = f
		r.appendBuf = bufio.NewWriterSize(f, diskBufferSize)
		return nil
	}
	info, err := os.Lstat(r.partPath)
	if err != nil {
		return &DownloadError{Op: "stat part file", Err: err}
	}
	if !info.Mode().IsRegular() {
		return &DownloadError{Op: "stat part file", Err: errors.New("part file is not a regular file")}
	}
	if info.Size() < r.offset {
		return &DownloadError{Op: "verify part file", Err: fmt.Errorf("cached part file shrank (%d < %d)", info.Size(), r.offset)}
	}
	f, err := os.OpenFile(r.partPath, os.O_WRONLY, 0o600)
	if err != nil {
		return &DownloadError{Op: "open part append", Err: err}
	}
	if info.Size() > r.offset {
		if err := f.Truncate(r.offset); err != nil {
			_ = f.Close()
			return &DownloadError{Op: "truncate part file", Err: err}
		}
	}
	if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
		_ = f.Close()
		return &DownloadError{Op: "seek part file", Err: err}
	}
	r.appendFile = f
	r.appendBuf = bufio.NewWriterSize(f, diskBufferSize)
	return nil
}

func (r *resumableReader) reconnect(immediateFirst bool) (eof bool, ok bool, lastErr error) {
	r.closeActiveResponse()
	for {
		if immediateFirst {
			immediateFirst = false
		} else {
			if !r.canAutoRetry() {
				return false, false, lastErr
			}
			delay := r.src.backoffDuration(r.autoRetries)
			r.autoRetries++
			r.totalRecoveries++
			r.bytesSinceRetry = 0
			if err := sleepWithContext(r.ctx, delay); err != nil {
				return false, false, err
			}
		}
		if r.ctx.Err() != nil {
			return false, false, r.ctx.Err()
		}

		headers := http.Header{}
		headers.Set("Accept-Encoding", "identity")
		if r.offset > 0 {
			headers.Set("Range", fmt.Sprintf("bytes=%d-", r.offset))
			if ifRange := ifRangeValidator(r.meta); ifRange != "" {
				headers.Set("If-Range", ifRange)
			}
		}
		resp, reqCancel, err := r.src.doRequest(r.ctx, r.rawURL, headers)
		if err != nil {
			lastErr = err
			if errors.Is(err, errInsecureURL) {
				return false, false, err
			}
			continue
		}

		switch resp.StatusCode {
		case http.StatusPartialContent:
			if r.offset <= 0 {
				_ = resp.Body.Close()
				reqCancel()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return false, false, errors.New("unexpected HTTP 206 at offset 0")
			}
			start, end, total, parsedOK := parseContentRange(resp.Header.Get("Content-Range"))
			if !parsedOK || start != r.offset || end < start {
				_ = resp.Body.Close()
				reqCancel()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return false, false, fmt.Errorf("invalid 206 Content-Range: %q", resp.Header.Get("Content-Range"))
			}
			if strongETagsConflict(r.meta.ETag, resp.Header.Get("ETag")) {
				_ = resp.Body.Close()
				reqCancel()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return false, false, errors.New("upstream ETag changed mid-download")
			}
			effectiveTotal := total
			if effectiveTotal <= 0 && resp.ContentLength > 0 {
				sum, okAdd := checkedAddInt64(r.offset, resp.ContentLength)
				if !okAdd {
					_ = resp.Body.Close()
					reqCancel()
					r.closeAppendFile()
					r.src.removePartFiles(r.partPath, r.metaPath)
					return false, false, errors.New("206 response size overflow")
				}
				effectiveTotal = sum
			}
			if (r.totalSize > 0 && effectiveTotal > 0 && effectiveTotal != r.totalSize) ||
				(r.totalSize > 0 && end >= r.totalSize) {
				_ = resp.Body.Close()
				reqCancel()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return false, false, errors.New("upstream total size changed mid-download")
			}
			if effectiveTotal > r.src.maxBytes || end >= r.src.maxBytes {
				_ = resp.Body.Close()
				reqCancel()
				r.closeAppendFile()
				r.src.removePartFiles(r.partPath, r.metaPath)
				return false, false, fmt.Errorf("update archive exceeds max allowed size (%d)", r.src.maxBytes)
			}
			if effectiveTotal > 0 {
				r.totalSize = effectiveTotal
			}
			r.rangeEnd = end
			r.meta = mergeResponseMeta(r.rawURL, resp.Header, r.totalSize, r.meta)
			_ = r.src.writeMeta(r.metaPath, r.meta)
			r.respBody = wrapStallReader(resp.Body, reqCancel, r.src.stallTimeout, true)
			r.reqCancel = reqCancel
			return false, true, nil

		case http.StatusOK:
			if r.offset == 0 {
				if resp.ContentLength > r.src.maxBytes {
					_ = resp.Body.Close()
					reqCancel()
					r.closeAppendFile()
					r.src.removePartFiles(r.partPath, r.metaPath)
					return false, false, fmt.Errorf("update archive exceeds max allowed size (%d)", r.src.maxBytes)
				}
				r.closeAppendFile()
				var total int64
				if resp.ContentLength > 0 {
					total = resp.ContentLength
				}
				r.totalSize = total
				r.rangeEnd = -1
				r.meta = mergeResponseMeta(r.rawURL, resp.Header, total, partMeta{URL: r.rawURL})
				_ = r.src.writeMeta(r.metaPath, r.meta)
				r.respBody = wrapStallReader(resp.Body, reqCancel, r.src.stallTimeout, true)
				r.reqCancel = reqCancel
				return false, true, nil
			}
			_ = resp.Body.Close()
			reqCancel()
			r.closeAppendFile()
			r.src.removePartFiles(r.partPath, r.metaPath)
			return false, false, errors.New("upstream asset changed mid-download (HTTP 200)")

		case http.StatusRequestedRangeNotSatisfiable:
			contentRange := resp.Header.Get("Content-Range")
			_ = resp.Body.Close()
			reqCancel()
			start, _, total, parsedOK := parseContentRange(contentRange)
			if parsedOK && start == -1 && total > 0 && r.offset == total && (r.totalSize <= 0 || total == r.totalSize) {
				r.totalSize = total
				r.meta = mergeResponseMeta(r.rawURL, resp.Header, total, r.meta)
				_ = r.src.writeMeta(r.metaPath, r.meta)
				return true, false, nil
			}
			r.closeAppendFile()
			r.src.removePartFiles(r.partPath, r.metaPath)
			return false, false, fmt.Errorf("HTTP 416 range not satisfiable (%q)", contentRange)

		case http.StatusNotFound, http.StatusGone:
			_ = resp.Body.Close()
			reqCancel()
			r.closeAppendFile()
			r.src.removePartFiles(r.partPath, r.metaPath)
			return false, false, fmt.Errorf("unexpected HTTP %d downloading update", resp.StatusCode)

		default:
			_ = resp.Body.Close()
			reqCancel()
			lastErr = fmt.Errorf("HTTP %d from update server", resp.StatusCode)
			if !isRetryableStatus(resp.StatusCode) {
				return false, false, lastErr
			}
		}
	}
}

func (r *resumableReader) finishAppendFile() {
	if r.appendBuf != nil {
		_ = r.appendBuf.Flush()
		r.appendBuf = nil
	}
	if r.appendFile != nil {
		_ = r.appendFile.Sync()
		_ = r.appendFile.Close()
		r.appendFile = nil
	}
}

func (r *resumableReader) closeAppendFile() {
	if r.appendBuf != nil {
		_ = r.appendBuf.Flush()
		r.appendBuf = nil
	}
	if r.appendFile != nil {
		_ = r.appendFile.Close()
		r.appendFile = nil
	}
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
	if r.appendBuf != nil {
		if err := r.appendBuf.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
		r.appendBuf = nil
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

// stallReader enforces an inactivity deadline on body.Read without taking locks
// or resetting timers on every Read call: Read updates an atomic timestamp, and
// a periodic watchdog timer cancels the request if idle time reaches limit.
type stallReader struct {
	body         io.ReadCloser
	cancel       context.CancelFunc
	limit        time.Duration
	lastActivity atomic.Int64
	armed        atomic.Bool
	stalled      atomic.Bool
	closed       atomic.Bool

	mu    sync.Mutex
	timer *time.Timer
}

func wrapStallReader(body io.ReadCloser, cancel context.CancelFunc, limit time.Duration, armImmediately bool) io.ReadCloser {
	if limit <= 0 {
		return body
	}
	sr := &stallReader{
		body:   body,
		cancel: cancel,
		limit:  limit,
	}
	if armImmediately {
		sr.ensureArmed()
	}
	return sr
}

func (s *stallReader) ensureArmed() {
	now := time.Now().UnixNano()
	s.lastActivity.Store(now)
	if !s.armed.CompareAndSwap(false, true) {
		return
	}
	s.mu.Lock()
	if !s.closed.Load() {
		s.timer = time.AfterFunc(s.limit, s.checkStall)
	}
	s.mu.Unlock()
}

func (s *stallReader) checkStall() {
	if s.closed.Load() {
		return
	}
	last := s.lastActivity.Load()
	elapsed := time.Duration(time.Now().UnixNano() - last)
	if remaining := s.limit - elapsed; remaining > 0 {
		s.mu.Lock()
		if !s.closed.Load() {
			s.timer = time.AfterFunc(remaining, s.checkStall)
		}
		s.mu.Unlock()
		return
	}
	s.stalled.Store(true)
	s.cancel()
}

func (s *stallReader) stopTimer() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
}

func (s *stallReader) Read(p []byte) (int, error) {
	if !s.armed.Load() {
		s.ensureArmed()
	}
	n, err := s.body.Read(p)
	if errors.Is(err, io.EOF) {
		s.stopTimer()
		return n, err
	}
	if n > 0 {
		s.lastActivity.Store(time.Now().UnixNano())
	}
	if err != nil && s.stalled.Load() {
		return n, ErrDownloadStalled
	}
	return n, err
}

func (s *stallReader) Close() error {
	s.closed.Store(true)
	s.stopTimer()
	err := s.body.Close()
	s.cancel()
	return err
}
