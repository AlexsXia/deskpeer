//go:build windows

package main

import (
	"context"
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
				return pumpDXGIFrames(pumpCtx, stream, fps, keepaliveInterval, stdin)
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

	args := applyEncoderSpeed(videoCaptureArgsWithRelayCap(codec, encoder, monitor, width, height, fps, relay, fileActive, scale, maxBitrateKbps, relayNodeMaxKbps, chroma444, hideCursor), encoder, speed)
	proc, err := startCaptureProcess(ctx, ffmpegPath, args, stderr)
	if err != nil {
		return nil, "", err
	}
	return proc, "gdigrab", nil
}

func pumpDXGIFrames(ctx context.Context, stream *capture.DXGIDisplayStream, fps int, keepaliveInterval time.Duration, stdin io.WriteCloser) error {
	buf := make([]byte, stream.FrameSize())
	timeoutMs := uint32(max(8, min(33, 1000/max(fps, 1))))
	hasFrame := false
	lastWrite := time.Time{}
	frameInterval := time.Second / time.Duration(max(fps, 1))
	if keepaliveInterval <= 0 {
		keepaliveInterval = 500 * time.Millisecond
	}

	for ctx.Err() == nil {
		loopStart := time.Now()
		got, err := stream.ReadFrame(buf, timeoutMs)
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
		} else if hasFrame && keepaliveDue(lastWrite, keepaliveInterval, time.Now()) {
			if _, werr := stdin.Write(buf); werr != nil {
				if ctx.Err() != nil {
					return nil
				}
				return werr
			}
			lastWrite = time.Now()
		}
		if elapsed := time.Since(loopStart); elapsed < frameInterval {
			timer := time.NewTimer(frameInterval - elapsed)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
		}
	}
	return nil
}
