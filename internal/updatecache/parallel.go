package updatecache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
)

// openSegmentedResume resumes an existing segmented .part file by probing the
// first missing range with If-Range validation and spawning parallel workers
// for all remaining missing ranges.
func (s *ResumableSource) openSegmentedResume(
	ctx context.Context,
	rawURL, partPath, metaPath string,
	meta partMeta,
) (rc io.ReadCloser, fallbackFresh bool, err error) {
	completed := normalizeRanges(meta.CompletedRanges, meta.TotalSize)
	missing := missingRanges(completed, meta.TotalSize)
	if len(missing) == 0 {
		s.resumedBytes.Store(meta.TotalSize)
		f, openErr := os.Open(partPath)
		if openErr != nil {
			s.removePartFiles(partPath, metaPath)
			return nil, true, nil
		}
		return &localPartReader{f: f}, false, nil
	}

	firstChunks := planChunks(missing, s.chunkSize)
	first := firstChunks[0]
	headers := http.Header{}
	headers.Set("Accept-Encoding", "identity")
	headers.Set("Range", fmt.Sprintf("bytes=%d-%d", first.Start, first.End))
	if ifRange := ifRangeValidator(meta); ifRange != "" {
		headers.Set("If-Range", ifRange)
	}

	resp, reqCancel, reqErr := s.doRequestWithRetry(ctx, rawURL, headers)
	if reqErr != nil {
		return nil, false, reqErr
	}

	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, end, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != first.Start || end < start || end > first.End ||
			(total > 0 && total != meta.TotalSize) ||
			strongETagsConflict(meta.ETag, resp.Header.Get("ETag")) {
			_ = resp.Body.Close()
			reqCancel()
			s.removePartFiles(partPath, metaPath)
			return nil, true, nil
		}
		newMeta := mergeResponseMeta(rawURL, resp.Header, meta.TotalSize, meta)
		pr, startErr := s.startParallelReader(ctx, rawURL, partPath, metaPath, newMeta, completed, resp, reqCancel, start, end, false)
		if startErr != nil {
			_ = resp.Body.Close()
			reqCancel()
			return nil, false, startErr
		}
		return pr, false, nil

	case http.StatusOK:
		if resp.ContentLength > s.maxBytes {
			_ = resp.Body.Close()
			reqCancel()
			s.removePartFiles(partPath, metaPath)
			return nil, false, &DownloadError{Op: "open", Err: fmt.Errorf("update archive exceeds max allowed size (%d)", s.maxBytes)}
		}
		s.removePartFiles(partPath, metaPath)
		var total int64
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
		newMeta := mergeResponseMeta(rawURL, resp.Header, total, partMeta{URL: rawURL})
		if s.shouldUseParallel(resp, newMeta.TotalSize) {
			pr, startErr := s.startParallelReader(ctx, rawURL, partPath, metaPath, newMeta, nil, resp, reqCancel, 0, newMeta.TotalSize-1, true)
			if startErr != nil {
				_ = resp.Body.Close()
				reqCancel()
				return nil, false, startErr
			}
			return pr, false, nil
		}
		f, openErr := os.OpenFile(partPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if openErr != nil {
			_ = resp.Body.Close()
			reqCancel()
			return nil, false, &DownloadError{Op: "create part file", Err: openErr}
		}
		_ = s.writeMeta(metaPath, newMeta)
		s.resumedBytes.Store(0)
		r := &resumableReader{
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
		}
		r.initAppendBuf()
		return r, false, nil

	case http.StatusRequestedRangeNotSatisfiable:
		_ = resp.Body.Close()
		reqCancel()
		s.removePartFiles(partPath, metaPath)
		return nil, true, nil

	default:
		_ = resp.Body.Close()
		reqCancel()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			s.removePartFiles(partPath, metaPath)
		}
		return nil, false, &DownloadError{
			Op:  "open",
			Err: fmt.Errorf("unexpected HTTP %d downloading update", resp.StatusCode),
		}
	}
}

type parallelReader struct {
	parentCtx context.Context
	workCtx   context.Context
	workStop  context.CancelFunc

	src      *ResumableSource
	rawURL   string
	partPath string
	metaPath string
	meta     partMeta

	totalSize int64
	writeFile *os.File
	readFile  *os.File

	mu               sync.Mutex
	cond             *sync.Cond
	completed        []byteRange
	contiguousReady  int64
	completedTotal   int64
	queue            []byteRange
	resolvedURL      string
	totalRecoveries  int
	fatalErr         error
	initial200Active bool
	fallbackToSingle bool
	closed           bool

	readCursor int64
	workers    sync.WaitGroup
	metaDirty  atomic.Bool
	purged     atomic.Bool
}

func (s *ResumableSource) startParallelReader(
	ctx context.Context,
	rawURL, partPath, metaPath string,
	meta partMeta,
	initialCompleted []byteRange,
	initialResp *http.Response,
	initialCancel context.CancelFunc,
	initialStart, initialEnd int64,
	truncateFresh bool,
) (*parallelReader, error) {
	totalSize := meta.TotalSize
	if totalSize <= 0 || totalSize > s.maxBytes {
		return nil, &DownloadError{Op: "open", Err: fmt.Errorf("invalid parallel archive size (%d)", totalSize)}
	}
	normalized := normalizeRanges(initialCompleted, totalSize)
	resumed := completedBytes(normalized)

	// Persist Segmented=true BEFORE pre-allocating .part to totalSize so a crash
	// mid-download can never be mistaken for a 100%-complete contiguous .part.
	meta.Segmented = true
	meta.TotalSize = totalSize
	meta.CompletedRanges = append([]byteRange(nil), normalized...)
	if err := s.writeMeta(metaPath, meta); err != nil {
		return nil, &DownloadError{Op: "write segmented meta", Err: err}
	}

	flags := os.O_RDWR | os.O_CREATE
	if truncateFresh {
		flags |= os.O_TRUNC
	}
	wf, err := os.OpenFile(partPath, flags, 0o600)
	if err != nil {
		return nil, &DownloadError{Op: "open part file", Err: err}
	}
	if err := wf.Truncate(totalSize); err != nil {
		_ = wf.Close()
		return nil, &DownloadError{Op: "preallocate part file", Err: err}
	}
	rf, err := os.Open(partPath)
	if err != nil {
		_ = wf.Close()
		return nil, &DownloadError{Op: "open part reader", Err: err}
	}

	missing := missingRanges(normalized, totalSize)
	chunks := planChunks(missing, s.chunkSize)

	// Carve out chunk0 for Worker 0 to consume directly from initialResp.
	var firstChunk byteRange
	var remainingQueue []byteRange
	if len(chunks) > 0 && chunks[0].Start == initialStart {
		firstChunk = chunks[0]
		if initialEnd < firstChunk.End {
			// Server served a smaller bounded sub-range; push the remainder back to queue.
			remainder := byteRange{Start: initialEnd + 1, End: firstChunk.End}
			firstChunk.End = initialEnd
			remainingQueue = append([]byteRange{remainder}, chunks[1:]...)
		} else {
			remainingQueue = append([]byteRange(nil), chunks[1:]...)
		}
	} else {
		// Unlikely edge case: initial response range differs from planned first chunk.
		firstChunk = byteRange{Start: initialStart, End: initialEnd}
		remainingQueue = chunks
	}

	resolved := rawURL
	if initialResp != nil && initialResp.Request != nil && initialResp.Request.URL != nil {
		cand := initialResp.Request.URL.String()
		if validateUpdateURL(cand) == nil {
			resolved = cand
		}
	}

	workCtx, workStop := context.WithCancel(ctx)
	pr := &parallelReader{
		parentCtx:        ctx,
		workCtx:          workCtx,
		workStop:         workStop,
		src:              s,
		rawURL:           rawURL,
		partPath:         partPath,
		metaPath:         metaPath,
		meta:             meta,
		totalSize:        totalSize,
		writeFile:        wf,
		readFile:         rf,
		completed:        normalized,
		contiguousReady:  contiguousPrefix(normalized),
		completedTotal:   resumed,
		queue:            remainingQueue,
		resolvedURL:      resolved,
		initial200Active: initialResp != nil && initialResp.StatusCode == http.StatusOK,
	}
	pr.cond = sync.NewCond(&pr.mu)

	s.resumedBytes.Store(resumed)
	s.reportProgress(resumed, totalSize, true)

	// Worker 0 reuses the already-open initialResp (zero wasted bytes / zero extra handshake).
	pr.workers.Add(1)
	go func() {
		defer pr.workers.Done()
		pr.runInitialWorker(firstChunk, initialResp, initialCancel, initialStart, initialEnd)
	}()

	extraWorkers := s.concurrency - 1
	if extraWorkers > len(remainingQueue) {
		extraWorkers = len(remainingQueue)
	}
	for i := 0; i < extraWorkers; i++ {
		pr.workers.Add(1)
		go func() {
			defer pr.workers.Done()
			pr.runRangeWorker()
		}()
	}

	// Cancel watcher wakes Read() promptly on parent context cancellation.
	go func() {
		<-workCtx.Done()
		pr.mu.Lock()
		pr.cond.Broadcast()
		pr.mu.Unlock()
	}()

	return pr, nil
}

func (pr *parallelReader) runInitialWorker(
	chunk byteRange,
	resp *http.Response,
	reqCancel context.CancelFunc,
	respStart, respEnd int64,
) {
	unbounded200 := resp.StatusCode == http.StatusOK
	body := wrapStallReader(resp.Body, reqCancel, pr.src.stallTimeout, true)
	closeInitial := func() {
		pr.mu.Lock()
		pr.initial200Active = false
		pr.mu.Unlock()
		if body != nil {
			_ = body.Close()
			body = nil
		}
		if reqCancel != nil {
			reqCancel()
			reqCancel = nil
		}
	}
	defer closeInitial()

	cur := chunk
	pos := respStart
	buf := make([]byte, diskBufferSize)
	var writtenInSpan int64

	for {
		if pr.workCtx.Err() != nil {
			return
		}
		// How many bytes remain in current chunk?
		remaining := cur.End - pos + 1
		if remaining <= 0 {
			pr.persistMetaSnapshot(false)
			// If initial response is still open and has more contiguous bytes available,
			// seamlessly claim the next adjacent chunk from queue without closing this TCP flow!
			if pos <= respEnd {
				next, claimed := pr.popAdjacentChunk(pos)
				if claimed {
					cur = next
					writtenInSpan = 0
					continue
				}
			}
			// Done with initial stream; close it and help finish remaining queued chunks.
			closeInitial()
			pr.runRangeWorker()
			return
		}

		// If other workers fell back to single-stream because the server ignored Range,
		// extend cur.End all the way to respEnd if we are on an unbounded 200 OK!
		if unbounded200 && pr.isFallbackSingle() {
			cur.End = respEnd
			remaining = cur.End - pos + 1
		}

		toRead := buf
		if int64(len(toRead)) > remaining {
			toRead = buf[:remaining]
		}
		n, err := body.Read(toRead)
		if n > 0 {
			if int64(n) > remaining {
				n = int(remaining)
			}
			if _, werr := pr.writeFile.WriteAt(toRead[:n], pos); werr != nil {
				pr.fail(&DownloadError{Op: "write part file", Err: werr})
				return
			}
			pr.recordWritten(pos, pos+int64(n)-1)
			pos += int64(n)
			writtenInSpan += int64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) && pos > cur.End {
				continue
			}
			if pr.parentCtx.Err() != nil {
				return
			}
			// Requeue unfinished tail of cur and let standard range worker retry it.
			closeInitial()
			if pos <= cur.End {
				pr.persistMetaSnapshot(true)
				if !pr.retryChunkAfterError(byteRange{Start: pos, End: cur.End}, writtenInSpan, err) {
					return
				}
			}
			pr.runRangeWorker()
			return
		}
	}
}

func (pr *parallelReader) runRangeWorker() {
	buf := make([]byte, diskBufferSize)
	for {
		if pr.workCtx.Err() != nil {
			return
		}
		chunk, ok := pr.popChunk()
		if !ok {
			return
		}
		if !pr.downloadChunk(chunk, buf) {
			return
		}
	}
}

func (pr *parallelReader) downloadChunk(chunk byteRange, buf []byte) bool {
	consecutiveFails := 0
	refreshedURL := false

	for chunk.Start <= chunk.End {
		if pr.workCtx.Err() != nil {
			return false
		}
		targetURL := pr.currentResolvedURL()
		headers := http.Header{}
		headers.Set("Accept-Encoding", "identity")
		headers.Set("Range", fmt.Sprintf("bytes=%d-%d", chunk.Start, chunk.End))
		if ifRange := ifRangeValidator(pr.meta); ifRange != "" {
			headers.Set("If-Range", ifRange)
		}

		resp, reqCancel, err := pr.src.doRequest(pr.workCtx, targetURL, headers)
		if err != nil {
			if pr.parentCtx.Err() != nil {
				return false
			}
			if errors.Is(err, errInsecureURL) {
				pr.fail(&DownloadError{Op: "request", Err: err})
				return false
			}
			// If cached CDN URL failed to connect/respond, fall back to rawURL once.
			if targetURL != pr.rawURL && !refreshedURL {
				refreshedURL = true
				pr.resetResolvedURL()
				continue
			}
			if !pr.waitAndConsumeRetry(&consecutiveFails, err) {
				return false
			}
			continue
		}

		// Handle signed GitHub CDN URL expiry cleanly by re-resolving rawURL.
		if (resp.StatusCode == http.StatusUnauthorized ||
			resp.StatusCode == http.StatusForbidden ||
			resp.StatusCode == http.StatusNotFound ||
			resp.StatusCode == http.StatusGone) && targetURL != pr.rawURL && !refreshedURL {
			_ = resp.Body.Close()
			reqCancel()
			refreshedURL = true
			pr.resetResolvedURL()
			continue
		}

		if resp.StatusCode == http.StatusOK {
			etag := resp.Header.Get("ETag")
			cl := resp.ContentLength
			_ = resp.Body.Close()
			reqCancel()
			if strongETagsConflict(pr.meta.ETag, etag) || (cl > 0 && cl != pr.totalSize) {
				pr.purgeAndFail(&DownloadError{Op: "stream update", Err: errors.New("upstream asset changed mid-download (HTTP 200)")})
				return false
			}
			// Server ignored Range on this worker. If Worker 0 can finish single-stream, yield;
			// otherwise fail cleanly so retry runs single-stream.
			if pr.tryActivateFallbackSingle(chunk) {
				return false
			}
			pr.fail(&DownloadError{Op: "stream update", Err: errors.New("server rejected parallel range request (HTTP 200)")})
			return false
		}

		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			_ = resp.Body.Close()
			reqCancel()
			pr.purgeAndFail(&DownloadError{Op: "stream update", Err: fmt.Errorf("unexpected HTTP %d downloading update", resp.StatusCode)})
			return false
		}

		if resp.StatusCode != http.StatusPartialContent {
			code := resp.StatusCode
			_ = resp.Body.Close()
			reqCancel()
			statusErr := fmt.Errorf("HTTP %d from update server", code)
			if !isRetryableStatus(code) {
				pr.fail(&DownloadError{Op: "stream update", Err: statusErr})
				return false
			}
			if !pr.waitAndConsumeRetry(&consecutiveFails, statusErr) {
				return false
			}
			continue
		}

		start, end, total, parsedOK := parseContentRange(resp.Header.Get("Content-Range"))
		if !parsedOK || start != chunk.Start || end < start || end > chunk.End ||
			(total > 0 && total != pr.totalSize) ||
			strongETagsConflict(pr.meta.ETag, resp.Header.Get("ETag")) {
			_ = resp.Body.Close()
			reqCancel()
			pr.purgeAndFail(&DownloadError{Op: "stream update", Err: fmt.Errorf("invalid 206 Content-Range: %q", resp.Header.Get("Content-Range"))})
			return false
		}

		// Update cached resolved CDN URL if we re-resolved via rawURL.
		if targetURL == pr.rawURL && resp.Request != nil && resp.Request.URL != nil {
			if cand := resp.Request.URL.String(); validateUpdateURL(cand) == nil {
				pr.setResolvedURL(cand)
			}
		}

		body := wrapStallReader(resp.Body, reqCancel, pr.src.stallTimeout, true)
		pos := start
		var spanBytes int64
		var readErr error
		for pos <= end {
			if pr.workCtx.Err() != nil {
				_ = body.Close()
				reqCancel()
				return false
			}
			remaining := end - pos + 1
			toRead := buf
			if int64(len(toRead)) > remaining {
				toRead = buf[:remaining]
			}
			n, rerr := body.Read(toRead)
			if n > 0 {
				if int64(n) > remaining {
					n = int(remaining)
				}
				if _, werr := pr.writeFile.WriteAt(toRead[:n], pos); werr != nil {
					_ = body.Close()
					reqCancel()
					pr.fail(&DownloadError{Op: "write part file", Err: werr})
					return false
				}
				pr.recordWritten(pos, pos+int64(n)-1)
				pos += int64(n)
				spanBytes += int64(n)
			}
			if rerr != nil {
				if !errors.Is(rerr, io.EOF) || pos <= end {
					readErr = rerr
				}
				break
			}
		}
		_ = body.Close()
		reqCancel()

		if readErr == nil && pos > end {
			// Full sub-range [start, end] completed cleanly.
			pr.persistMetaSnapshot(false)
			chunk.Start = end + 1
			consecutiveFails = 0
			refreshedURL = false
			continue
		}

		if pr.parentCtx.Err() != nil {
			return false
		}

		// Partial progress within this chunk is already recorded via recordWritten.
		chunk.Start = pos
		pr.persistMetaSnapshot(true)
		if spanBytes >= retryProgressResetBytes {
			consecutiveFails = 0
		}
		if readErr == nil || errors.Is(readErr, io.EOF) {
			readErr = io.ErrUnexpectedEOF
		}
		if !pr.waitAndConsumeRetry(&consecutiveFails, readErr) {
			return false
		}
	}
	return true
}

func (pr *parallelReader) retryChunkAfterError(rem byteRange, writtenInSpan int64, err error) bool {
	if pr.src.maxAutoRetries <= 0 {
		pr.fail(&DownloadError{Op: "stream update", Err: err})
		return false
	}
	pr.mu.Lock()
	if pr.totalRecoveries >= pr.src.maxTotalRecover {
		pr.mu.Unlock()
		pr.fail(&DownloadError{Op: "stream update", Err: err})
		return false
	}
	pr.totalRecoveries++
	// Put unfinished tail at the front of the queue so lowest-offset prefix recovers first.
	pr.queue = append([]byteRange{rem}, pr.queue...)
	pr.mu.Unlock()

	attempt := 0
	if writtenInSpan < retryProgressResetBytes {
		attempt = 1
	}
	if sleepErr := sleepWithContext(pr.workCtx, pr.src.backoffDuration(attempt)); sleepErr != nil {
		return false
	}
	return true
}

func (pr *parallelReader) waitAndConsumeRetry(consecutiveFails *int, err error) bool {
	if pr.src.maxAutoRetries <= 0 {
		pr.fail(&DownloadError{Op: "stream update", Err: err})
		return false
	}
	pr.mu.Lock()
	if *consecutiveFails >= pr.src.maxAutoRetries || pr.totalRecoveries >= pr.src.maxTotalRecover {
		pr.mu.Unlock()
		pr.fail(&DownloadError{Op: "stream update", Err: err})
		return false
	}
	delay := pr.src.backoffDuration(*consecutiveFails)
	*consecutiveFails++
	pr.totalRecoveries++
	pr.mu.Unlock()

	if sleepErr := sleepWithContext(pr.workCtx, delay); sleepErr != nil {
		return false
	}
	return true
}

func (pr *parallelReader) popChunk() (byteRange, bool) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pr.fatalErr != nil || pr.closed || pr.fallbackToSingle || len(pr.queue) == 0 {
		return byteRange{}, false
	}
	c := pr.queue[0]
	pr.queue = pr.queue[1:]
	return c, true
}

func (pr *parallelReader) popAdjacentChunk(start int64) (byteRange, bool) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pr.fatalErr != nil || pr.closed || len(pr.queue) == 0 {
		return byteRange{}, false
	}
	if pr.queue[0].Start != start {
		return byteRange{}, false
	}
	c := pr.queue[0]
	pr.queue = pr.queue[1:]
	return c, true
}

func (pr *parallelReader) isFallbackSingle() bool {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	return pr.fallbackToSingle
}

func (pr *parallelReader) tryActivateFallbackSingle(_ byteRange) bool {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pr.initial200Active {
		pr.fallbackToSingle = true
		pr.queue = nil
		return true
	}
	return false
}

func (pr *parallelReader) currentResolvedURL() string {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if pr.resolvedURL != "" {
		return pr.resolvedURL
	}
	return pr.rawURL
}

func (pr *parallelReader) setResolvedURL(u string) {
	pr.mu.Lock()
	pr.resolvedURL = u
	pr.mu.Unlock()
}

func (pr *parallelReader) resetResolvedURL() {
	pr.mu.Lock()
	pr.resolvedURL = pr.rawURL
	pr.mu.Unlock()
}

func (pr *parallelReader) recordWritten(start, end int64) {
	pr.mu.Lock()
	pr.completed = mergeRange(pr.completed, byteRange{Start: start, End: end}, pr.totalSize)
	newPrefix := contiguousPrefix(pr.completed)
	newTotal := completedBytes(pr.completed)
	pr.completedTotal = newTotal
	prefixAdvanced := newPrefix > pr.contiguousReady
	if prefixAdvanced {
		pr.contiguousReady = newPrefix
	}
	pr.metaDirty.Store(true)
	if prefixAdvanced {
		pr.cond.Broadcast()
	}
	pr.mu.Unlock()

	// Clamp parallel network progress to totalSize-1 until Read() finishes streaming
	// so callers do not transition to "installing" before mygo finishes hashing.
	reported := newTotal
	if pr.totalSize > 0 && reported >= pr.totalSize {
		reported = pr.totalSize - 1
	}
	pr.src.reportProgress(reported, pr.totalSize, false)
}

func (pr *parallelReader) persistMetaSnapshot(syncFile bool) {
	if pr.purged.Load() || !pr.metaDirty.Swap(false) {
		return
	}
	if syncFile && pr.writeFile != nil {
		_ = pr.writeFile.Sync()
	}
	pr.mu.Lock()
	metaCopy := pr.meta
	metaCopy.Segmented = true
	metaCopy.TotalSize = pr.totalSize
	metaCopy.CompletedRanges = append([]byteRange(nil), pr.completed...)
	pr.mu.Unlock()
	if pr.purged.Load() {
		return
	}
	_ = pr.src.writeMeta(pr.metaPath, metaCopy)
}

func (pr *parallelReader) purgeAndFail(err error) {
	pr.purged.Store(true)
	pr.src.removePartFiles(pr.partPath, pr.metaPath)
	pr.fail(err)
}

func (pr *parallelReader) fail(err error) {
	pr.mu.Lock()
	if pr.fatalErr == nil {
		pr.fatalErr = err
		pr.workStop()
		pr.cond.Broadcast()
	}
	pr.mu.Unlock()
}

func (pr *parallelReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if pr.readCursor >= pr.totalSize {
		return 0, io.EOF
	}
	for {
		if pr.parentCtx.Err() != nil {
			return 0, pr.parentCtx.Err()
		}

		pr.mu.Lock()
		for !pr.closed && pr.readCursor >= pr.contiguousReady && pr.fatalErr == nil && pr.parentCtx.Err() == nil {
			pr.cond.Wait()
		}
		closed := pr.closed
		ready := pr.contiguousReady
		ferr := pr.fatalErr
		pr.mu.Unlock()

		if closed {
			return 0, io.ErrClosedPipe
		}
		if pr.parentCtx.Err() != nil {
			return 0, pr.parentCtx.Err()
		}
		if pr.readCursor < ready {
			avail := ready - pr.readCursor
			chunk := p
			if int64(len(chunk)) > avail {
				chunk = p[:avail]
			}
			n, err := pr.readFile.ReadAt(chunk, pr.readCursor)
			pr.readCursor += int64(n)
			if pr.readCursor >= pr.totalSize {
				pr.workers.Wait()
				pr.workStop()
				pr.persistMetaSnapshot(true)
				pr.src.reportProgress(pr.totalSize, pr.totalSize, true)
				return n, io.EOF
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return n, &DownloadError{Op: "read part file", Err: err}
			}
			if n > 0 {
				return n, nil
			}
		}
		if ferr != nil {
			pr.workStop()
			pr.workers.Wait()
			pr.persistMetaSnapshot(true)
			return 0, ferr
		}
	}
}

func (pr *parallelReader) Close() error {
	pr.mu.Lock()
	if pr.closed {
		pr.mu.Unlock()
		return nil
	}
	pr.closed = true
	pr.workStop()
	pr.cond.Broadcast()
	pr.mu.Unlock()

	pr.workers.Wait()
	pr.persistMetaSnapshot(true)

	var firstErr error
	if pr.readFile != nil {
		if err := pr.readFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		pr.readFile = nil
	}
	if pr.writeFile != nil {
		if err := pr.writeFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		pr.writeFile = nil
	}
	return firstErr
}
