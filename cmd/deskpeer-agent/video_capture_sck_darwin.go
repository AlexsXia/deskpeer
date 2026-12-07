//go:build darwin

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

var (
	startDarwinDisplayStream        = capture.StartDisplayStream
	startDarwinDisplayStreamFormat  = capture.StartDisplayStreamWithFormat
	startDarwinDisplayStreamOptions = capture.StartDisplayStreamWithOptions
	darwinSCKRetryDelay             = 300 * time.Millisecond
	darwinSCKRetryElapsedLimit      = 2500 * time.Millisecond
)

func shouldUseScreenCaptureKitStream() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_CAPTURE_BACKEND")), "avfoundation")
}

func sckKeepaliveInterval(encoder string, fps int) time.Duration {
	return rawPipeKeepaliveInterval(encoder, fps)
}

func shouldRetryDarwinSCKError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	lower := strings.ToLower(err.Error())
	for _, permanent := range []string{
		"timed out",
		"timeout",
		"requires macos 13",
		"requires cgo",
		"unsupported",
		"declined",
		"not permitted",
		"permission",
		"denied",
		"unauthorized",
		"not authorized",
		"tcc",
	} {
		if strings.Contains(lower, permanent) {
			return false
		}
	}
	return true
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
	screenLocked := capture.ScreenLocked()
	backendEnv := os.Getenv("DESKPEER_CAPTURE_BACKEND")
	if shouldTryLockedDarwinCapture(screenLocked, backendEnv, allowNativeCapture) {
		if proc, backend, lockedErr := startDarwinLockedCapture(ctx, logger, ffmpegPath, codec, encoder, speed, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444, stderr); lockedErr == nil {
			return proc, backend, nil
		} else if logger != nil {
			logger.Warn("locked-screen display capture unavailable; trying ScreenCaptureKit", "err", lockedErr)
		}
	}
	if allowNativeCapture && shouldUseScreenCaptureKitStream() {
		var (
			stream *capture.DisplayStream
			err    error
		)
		inputPixFmt := "nv12"
		if chroma444 {
			inputPixFmt = "bgra"
		}
		const maxSCKAttempts = 2
		for attempt := 0; attempt < maxSCKAttempts; attempt++ {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			attemptStart := time.Now()
			if chroma444 {
				stream, err = startDarwinDisplayStreamFormat(ctx, monitor.ID, width, height, fps, hideCursor, true)
			} else if encoder == "libvpx" {
				stream, err = startDarwinDisplayStreamOptions(ctx, monitor.ID, width, height, fps, hideCursor, false, true)
			} else {
				stream, err = startDarwinDisplayStream(ctx, monitor.ID, width, height, fps, hideCursor)
			}
			if err == nil {
				break
			}
			if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, "", err
			}
			if attempt+1 >= maxSCKAttempts || !shouldRetryDarwinSCKError(err) || time.Since(attemptStart) >= darwinSCKRetryElapsedLimit {
				break
			}
			if darwinSCKRetryDelay > 0 {
				timer := time.NewTimer(darwinSCKRetryDelay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return nil, "", ctx.Err()
				case <-timer.C:
				}
			}
		}
		if err == nil {
			args := applyEncoderSpeed(videoRawStdinArgsWithRelayCap(inputPixFmt, stream.Width, stream.Height, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444), encoder, speed)
			keepaliveInterval := sckKeepaliveInterval(encoder, fps)
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, "", func(stdin io.WriteCloser) error {
				return pumpDarwinFramesWithRefresh(pumpCtx, stream, keepaliveInterval, monitor.RefreshRate, fps, stdin, screenLocked)
			}, func() {
				pumpCancel()
				_ = stream.Close()
			})
			if encErr == nil {
				return proc, "sck", nil
			}
			pumpCancel()
			_ = stream.Close()
			return nil, "", encErr
		}
		if logger != nil {
			logger.Warn("ScreenCaptureKit stream unavailable; falling back to avfoundation", "err", err)
		}
	}

	args := applyEncoderSpeed(videoCaptureArgsWithRelayCap(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444, hideCursor), encoder, speed)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "avfoundation", nil
}
