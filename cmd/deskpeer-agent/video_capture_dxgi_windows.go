//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

type dxgiWarmStream interface {
	ReadFrame(out []byte, timeoutMs uint32) (bool, error)
	FrameSize() int
	ProtectedContentMaskedOut() bool
	Close() error
}

type cachedDXGIStream struct {
	stream  dxgiWarmStream
	width   int
	height  int
	desktop string
}

type sessionVideoCaptureCache struct {
	mu        sync.Mutex
	key       warmCaptureKey
	entry     *cachedDXGIStream
	lastFrame []byte
}

func (c *sessionVideoCaptureCache) getIfMatch(key warmCaptureKey) (*cachedDXGIStream, []byte) {
	if c == nil {
		return nil, nil
	}
	c.mu.Lock()
	if c.entry != nil && c.key == key {
		entry := c.entry
		seed := c.lastFrame
		c.mu.Unlock()
		return entry, seed
	}
	old := c.entry
	c.entry = nil
	c.lastFrame = nil
	c.mu.Unlock()
	if old != nil && old.stream != nil {
		_ = old.stream.Close()
	}
	return nil, nil
}

func (c *sessionVideoCaptureCache) store(key warmCaptureKey, entry *cachedDXGIStream) {
	if c == nil || entry == nil {
		return
	}
	c.mu.Lock()
	old := c.entry
	c.key = key
	c.entry = entry
	c.lastFrame = nil
	c.mu.Unlock()
	if old != nil && old != entry && old.stream != nil {
		_ = old.stream.Close()
	}
}

func (c *sessionVideoCaptureCache) saveLastFrame(entry *cachedDXGIStream, frame []byte) {
	if c == nil || entry == nil || len(frame) == 0 {
		return
	}
	c.mu.Lock()
	if c.entry == entry {
		c.lastFrame = frame
	}
	c.mu.Unlock()
}

func (c *sessionVideoCaptureCache) invalidate(target *cachedDXGIStream) {
	if c == nil {
		return
	}
	c.mu.Lock()
	var old *cachedDXGIStream
	if c.entry != nil && (target == nil || c.entry == target) {
		old = c.entry
		c.entry = nil
		c.lastFrame = nil
	}
	c.mu.Unlock()
	if old != nil && old.stream != nil {
		_ = old.stream.Close()
	}
}

func (c *sessionVideoCaptureCache) Release() {
	c.invalidate(nil)
}

func shouldUseDXGICapture() bool {
	// DXGIDisplayStream attaches its dedicated capture thread to the active
	// input desktop (Default or Winlogon), so it works under LocalSystem as
	// well as standard user sessions, with gdigrab remaining as fallback.
	return shouldUseDXGICaptureForEnv(os.Getenv("DESKPEER_CAPTURE_BACKEND"))
}

func dxgiKeepaliveInterval(encoder string, fps int) time.Duration {
	return rawPipeKeepaliveInterval(encoder, fps)
}

func startVideoCapture(
	ctx context.Context,
	logger *slog.Logger,
	ffmpegPath string,
	codec protocol.VideoCodec,
	encoder, speed string,
	monitor capture.Monitor,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	chroma444, hideCursor, allowNativeCapture bool,
	stderr io.Writer,
) (captureProcess, string, error) {
	return startVideoCaptureWithRelayCap(ctx, logger, ffmpegPath, codec, encoder, speed, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, 0, chroma444, hideCursor, allowNativeCapture, stderr)
}

func startVideoCaptureWithRelayCap(
	ctx context.Context,
	logger *slog.Logger,
	ffmpegPath string,
	codec protocol.VideoCodec,
	encoder, speed string,
	monitor capture.Monitor,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps, relayNodeMaxKbps int,
	chroma444, hideCursor, allowNativeCapture bool,
	stderr io.Writer,
) (captureProcess, string, error) {
	cache := videoCaptureCacheFromContext(ctx)
	if allowNativeCapture && shouldUseDXGICapture() {
		key := warmCaptureKey{
			monitorID:   monitor.ID,
			bounds:      monitor.Bounds,
			width:       monitor.Bounds.Dx(),
			height:      monitor.Bounds.Dy(),
			hideCursor:  hideCursor,
			pixelFormat: "bgra",
		}
		entry, seedFrame := cache.getIfMatch(key)
		var err error
		if entry == nil {
			var stream *capture.DXGIDisplayStream
			stream, err = capture.StartDXGIDisplayStream(monitor, hideCursor)
			if err == nil {
				entry = &cachedDXGIStream{
					stream:  stream,
					width:   stream.Width,
					height:  stream.Height,
					desktop: stream.Desktop,
				}
				if cache != nil {
					cache.store(key, entry)
				}
			}
		}
		if err == nil && entry != nil {
			args := applyEncoderSpeed(videoRawStdinArgsWithRelayCap("bgra", entry.width, entry.height, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444), encoder, speed)
			keepaliveInterval := dxgiKeepaliveInterval(encoder, fps)
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			stopFn := func() {
				pumpCancel()
				if cache == nil {
					_ = entry.stream.Close()
				}
			}
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, entry.desktop, func(stdin io.WriteCloser) error {
				lastFrame, readErr, pumpErr := pumpDXGIFramesWithSeed(pumpCtx, entry.stream, entry.width, entry.height, monitor.RefreshRate, fps, keepaliveInterval, stdin, seedFrame)
				if readErr != nil {
					if cache != nil {
						cache.invalidate(entry)
					} else {
						_ = entry.stream.Close()
					}
				} else if cache != nil {
					cache.saveLastFrame(entry, lastFrame)
				}
				return pumpErr
			}, stopFn)
			if encErr == nil {
				return proc, "dxgi", nil
			}
			pumpCancel()
			if cache == nil {
				_ = entry.stream.Close()
			}
			return nil, "", encErr
		}
		if !shouldFallbackFromDXGIStartError(err) {
			return nil, "", fmt.Errorf("%w: %w", errVideoCaptureTransient, err)
		}
		if logger != nil {
			logger.Warn("DXGI desktop duplication unavailable; falling back to gdigrab", "err", err)
		}
	} else {
		cache.Release()
	}

	args := applyEncoderSpeed(videoCaptureArgsWithRelayCap(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444, hideCursor), encoder, speed)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "gdigrab", nil
}

func pumpDXGIFrames(ctx context.Context, stream *capture.DXGIDisplayStream, refreshHz, fps int, keepaliveInterval time.Duration, stdin io.WriteCloser) error {
	_, _, err := pumpDXGIFramesWithSeed(ctx, stream, stream.Width, stream.Height, refreshHz, fps, keepaliveInterval, stdin, nil)
	return err
}

func pumpDXGIFramesWithSeed(ctx context.Context, stream dxgiWarmStream, width, height, refreshHz, fps int, keepaliveInterval time.Duration, stdin io.WriteCloser, seedFrame []byte) (lastFrame []byte, captureErr error, err error) {
	frameInterval := time.Second / time.Duration(max(fps, 1))
	if keepaliveInterval <= 0 || keepaliveInterval > frameInterval {
		keepaliveInterval = frameInterval
	}
	pacer := newRawFramePacerForRefresh(keepaliveInterval, refreshHz, fps)
	maxTimeoutMs := pacer.maxReadTimeoutMs(40)
	observer := rawFrameObserverFromContext(ctx)

	writer := newAsyncRawPipeWriter(ctx, stream.FrameSize(), stdin)
	if len(seedFrame) == stream.FrameSize() {
		writer.seedLatest(seedFrame)
	}
	defer func() {
		_ = writer.close()
		if captureErr == nil {
			lastFrame = writer.snapshotLatest()
		}
	}()

	pendingSlot := -1
	seededPending := len(seedFrame) == stream.FrameSize()
	for ctx.Err() == nil {
		if pendingSlot >= 0 {
			// Already hold a fresh frame waiting for minReady: sleep cleanly
			// instead of tight-looping AcquireNextFrame (125-1000 Hz mouse moves
			// previously triggered 2-10x discarded 8-66 MB copies per frame).
			if wait := pacer.waitUntilReady(time.Now()); wait > 0 {
				if !sleepContext(ctx, wait) {
					return nil, nil, nil
				}
			}
			// At most one non-blocking 0ms peek right at minReady so the emitted
			// frame carries the freshest pixels if another present arrived.
			if _, rerr := stream.ReadFrame(writer.slots[pendingSlot], 0); rerr != nil {
				if ctx.Err() != nil {
					return nil, nil, nil
				}
				return nil, rerr, rerr
			}
		} else {
			slot, buf, werr := writer.captureBuffer()
			if werr != nil {
				if ctx.Err() != nil {
					return nil, nil, nil
				}
				return nil, nil, werr
			}
			timeoutMs := uint32(pacer.readTimeoutMs(time.Now(), maxTimeoutMs))
			if seededPending {
				timeoutMs = 0
			}
			got, rerr := stream.ReadFrame(buf, timeoutMs)
			if rerr != nil {
				if ctx.Err() != nil {
					return nil, nil, nil
				}
				return nil, rerr, rerr
			}
			if got {
				pendingSlot = slot
				seededPending = false
			} else if seededPending {
				seededPending = false
				lastBuf, repErr := writer.repeatLatest()
				if repErr != nil {
					if ctx.Err() != nil {
						return nil, nil, nil
					}
					return nil, nil, repErr
				}
				if lastBuf != nil {
					if observer != nil {
						observer(lastBuf, width, height, stream.ProtectedContentMaskedOut())
					}
					pacer.markEmittedRepeat(time.Now())
				}
				continue
			}
		}
		emitNow := time.Now()
		if !pacer.shouldEmit(emitNow, pendingSlot >= 0) {
			continue
		}
		if pendingSlot >= 0 {
			if observer != nil {
				observer(writer.slots[pendingSlot], width, height, stream.ProtectedContentMaskedOut())
			}
			if werr := writer.submitFresh(pendingSlot); werr != nil {
				if ctx.Err() != nil {
					return nil, nil, nil
				}
				return nil, nil, werr
			}
			pendingSlot = -1
			pacer.markEmitted(emitNow)
			continue
		}
		lastBuf, repErr := writer.repeatLatest()
		if repErr != nil {
			if ctx.Err() != nil {
				return nil, nil, nil
			}
			return nil, nil, repErr
		}
		if lastBuf != nil {
			if observer != nil {
				observer(lastBuf, width, height, stream.ProtectedContentMaskedOut())
			}
			pacer.markEmittedRepeat(emitNow)
		}
	}
	return nil, nil, nil
}
