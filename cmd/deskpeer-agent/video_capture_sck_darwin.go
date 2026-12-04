//go:build darwin

package main

import (
	"context"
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
)

func shouldUseScreenCaptureKitStream() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_CAPTURE_BACKEND")), "avfoundation")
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
			if chroma444 {
				stream, err = startDarwinDisplayStreamFormat(ctx, monitor.ID, width, height, fps, hideCursor, true)
			} else {
				stream, err = startDarwinDisplayStream(ctx, monitor.ID, width, height, fps, hideCursor)
			}
			if err == nil {
				break
			}
			if attempt+1 < maxSCKAttempts && darwinSCKRetryDelay > 0 {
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
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, "", func(stdin io.WriteCloser) error {
				return pumpDarwinSCKFrames(pumpCtx, stream, stdin)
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

func pumpDarwinSCKFrames(ctx context.Context, stream *capture.DisplayStream, stdin io.WriteCloser) error {
	buf := make([]byte, stream.FrameSize())
	hasFrame := false
	lastWrite := time.Time{}
	const keepaliveInterval = 500 * time.Millisecond

	for ctx.Err() == nil {
		got, err := stream.ReadFrame(buf, 100)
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
