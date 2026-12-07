//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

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
	if allowNativeCapture && shouldUseDXGICapture() {
		stream, err := capture.StartDXGIDisplayStream(monitor, hideCursor)
		if err == nil {
			args := applyEncoderSpeed(videoRawStdinArgsWithRelayCap("bgra", stream.Width, stream.Height, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444), encoder, speed)
			keepaliveInterval := dxgiKeepaliveInterval(encoder, fps)
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, stream.Desktop, func(stdin io.WriteCloser) error {
				return pumpDXGIFrames(pumpCtx, stream, monitor.RefreshRate, fps, keepaliveInterval, stdin)
			}, func() {
				pumpCancel()
				_ = stream.Close()
			})
			if encErr == nil {
				return proc, "dxgi", nil
			}
			pumpCancel()
			_ = stream.Close()
			return nil, "", encErr
		}
		if !shouldFallbackFromDXGIStartError(err) {
			return nil, "", fmt.Errorf("%w: %w", errVideoCaptureTransient, err)
		}
		if logger != nil {
			logger.Warn("DXGI desktop duplication unavailable; falling back to gdigrab", "err", err)
		}
	}

	args := applyEncoderSpeed(videoCaptureArgsWithRelayCap(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444, hideCursor), encoder, speed)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "gdigrab", nil
}

func pumpDXGIFrames(ctx context.Context, stream *capture.DXGIDisplayStream, refreshHz, fps int, keepaliveInterval time.Duration, stdin io.WriteCloser) error {
	frameInterval := time.Second / time.Duration(max(fps, 1))
	if keepaliveInterval <= 0 || keepaliveInterval > frameInterval {
		keepaliveInterval = frameInterval
	}
	pacer := newRawFramePacerForRefresh(keepaliveInterval, refreshHz, fps)
	maxTimeoutMs := pacer.maxReadTimeoutMs(40)
	observer := rawFrameObserverFromContext(ctx)

	writer := newAsyncRawPipeWriter(ctx, stream.FrameSize(), stdin)
	defer func() { _ = writer.close() }()

	pendingSlot := -1
	for ctx.Err() == nil {
		if pendingSlot >= 0 {
			// Already hold a fresh frame waiting for minReady: sleep cleanly
			// instead of tight-looping AcquireNextFrame (125-1000 Hz mouse moves
			// previously triggered 2-10x discarded 8-66 MB copies per frame).
			if wait := pacer.waitUntilReady(time.Now()); wait > 0 {
				if !sleepContext(ctx, wait) {
					return nil
				}
			}
			// At most one non-blocking 0ms peek right at minReady so the emitted
			// frame carries the freshest pixels if another present arrived.
			if _, err := stream.ReadFrame(writer.slots[pendingSlot], 0); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
		} else {
			slot, buf, werr := writer.captureBuffer()
			if werr != nil {
				if ctx.Err() != nil {
					return nil
				}
				return werr
			}
			timeoutMs := uint32(pacer.readTimeoutMs(time.Now(), maxTimeoutMs))
			got, err := stream.ReadFrame(buf, timeoutMs)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			if got {
				pendingSlot = slot
			}
		}
		emitNow := time.Now()
		if !pacer.shouldEmit(emitNow, pendingSlot >= 0) {
			continue
		}
		if pendingSlot >= 0 {
			if observer != nil {
				observer(writer.slots[pendingSlot], stream.Width, stream.Height, stream.ProtectedContentMaskedOut())
			}
			if err := writer.submitFresh(pendingSlot); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			pendingSlot = -1
			pacer.markEmitted(emitNow)
			continue
		}
		lastBuf, err := writer.repeatLatest()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if lastBuf != nil {
			if observer != nil {
				observer(lastBuf, stream.Width, stream.Height, stream.ProtectedContentMaskedOut())
			}
			pacer.markEmittedRepeat(emitNow)
		}
	}
	return nil
}
