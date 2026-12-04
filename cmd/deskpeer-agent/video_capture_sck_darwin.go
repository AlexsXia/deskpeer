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
	startDarwinDisplayStream       = capture.StartDisplayStream
	startDarwinDisplayStreamFormat = capture.StartDisplayStreamWithFormat
	darwinSCKRetryDelay            = 300 * time.Millisecond
	darwinSCKRetryElapsedLimit     = 2500 * time.Millisecond
)

func shouldUseScreenCaptureKitStream() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_CAPTURE_BACKEND")), "avfoundation")
}

func sckKeepaliveInterval(encoder string) time.Duration {
	if encoder == "libsvtav1" {
		return 100 * time.Millisecond
	}
	return 500 * time.Millisecond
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
	encoder string,
	monitor capture.Monitor,
	width, height, fps int,
	relay, fileActive bool,
	scale, maxBitrateKbps int,
	chroma444, hideCursor, allowNativeCapture bool,
	stderr io.Writer,
) (captureProcess, string, error) {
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
			args := videoRawStdinArgsWithChroma(inputPixFmt, stream.Width, stream.Height, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps, chroma444)
			keepaliveInterval := sckKeepaliveInterval(encoder)
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, "", func(stdin io.WriteCloser) error {
				return pumpDarwinSCKFrames(pumpCtx, stream, keepaliveInterval, stdin)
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

	args := videoCaptureArgsWithChroma(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, chroma444, hideCursor)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "avfoundation", nil
}

func pumpDarwinSCKFrames(ctx context.Context, stream *capture.DisplayStream, keepaliveInterval time.Duration, stdin io.WriteCloser) error {
	buf := make([]byte, stream.FrameSize())
	hasFrame := false
	lastWrite := time.Time{}
	if keepaliveInterval <= 0 {
		keepaliveInterval = 500 * time.Millisecond
	}
	readTimeoutMs := min(100, max(int(keepaliveInterval/time.Millisecond)/2, 20))

	for ctx.Err() == nil {
		got, err := stream.ReadFrame(buf, readTimeoutMs)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if got {
			hasFrame = true
			if _, werr := stdin.Write(buf); werr != nil {
				if ctx.Err() != nil {
					return nil
				}
				return werr
			}
			lastWrite = time.Now()
			continue
		}
		if hasFrame && time.Since(lastWrite) >= keepaliveInterval {
			if _, werr := stdin.Write(buf); werr != nil {
				if ctx.Err() != nil {
					return nil
				}
				return werr
			}
			lastWrite = time.Now()
		}
	}
	return nil
}
