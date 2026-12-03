//go:build windows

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
	"syngnat.top/deskpeer/internal/winlock"
)

func shouldUseDXGICapture() bool {
	if winlock.IsRunningAsSystem() {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_CAPTURE_BACKEND")), "gdigrab")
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
	hideCursor bool,
	stderr io.Writer,
) (captureProcess, string, error) {
	if shouldUseDXGICapture() {
		stream, err := capture.StartDXGIDisplayStream(monitor, hideCursor)
		if err == nil {
			args := videoRawStdinArgs("bgra", stream.Width, stream.Height, codec, encoder, width, height, fps, relay, fileActive, scale, maxBitrateKbps)
			pumpCtx, pumpCancel := context.WithCancel(ctx)
			proc, encErr := startRawPipeEncoder(pumpCtx, ffmpegPath, args, stderr, "", func(stdin io.WriteCloser) {
				pumpDXGIFrames(pumpCtx, stream, fps, stdin)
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
		if logger != nil {
			logger.Warn("DXGI desktop duplication unavailable; falling back to gdigrab", "err", err)
		}
	}

	args := videoCaptureArgsWithOptions(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, hideCursor)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "gdigrab", nil
}

func pumpDXGIFrames(ctx context.Context, stream *capture.DXGIDisplayStream, fps int, stdin io.WriteCloser) {
	buf := make([]byte, stream.FrameSize())
	timeoutMs := uint32(max(8, min(33, 1000/max(fps, 1))))
	hasFrame := false
	lastWrite := time.Time{}
	frameInterval := time.Second / time.Duration(max(fps, 1))
	const keepaliveInterval = 500 * time.Millisecond

	for ctx.Err() == nil {
		loopStart := time.Now()
		got, err := stream.ReadFrame(buf, timeoutMs)
		if err != nil {
			return
		}
		if got {
			// DXGI ReadFrame returns true both on new desktop updates and timeout keepalives.
			if !hasFrame || time.Since(lastWrite) >= frameInterval {
				hasFrame = true
				if _, werr := stdin.Write(buf); werr != nil {
					return
				}
				lastWrite = time.Now()
			} else if time.Since(lastWrite) >= keepaliveInterval {
				if _, werr := stdin.Write(buf); werr != nil {
					return
				}
				lastWrite = time.Now()
			}
		}
		if elapsed := time.Since(loopStart); elapsed < frameInterval {
			timer := time.NewTimer(frameInterval - elapsed)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
}
