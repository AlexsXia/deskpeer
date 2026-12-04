//go:build windows || darwin || linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
)

func (s *liveSession) selectVideoEncoder(codec protocol.VideoCodec) (string, bool) {
	candidates := s.agent.videoEncoders(codec)
	if len(candidates) == 0 {
		return s.agent.videoEncoder(codec), false
	}
	s.disabledEncoderMu.Lock()
	defer s.disabledEncoderMu.Unlock()
	for i, name := range candidates {
		if s.disabledEncoders[name] {
			continue
		}
		hasNext := false
		for j := i + 1; j < len(candidates); j++ {
			if !s.disabledEncoders[candidates[j]] {
				hasNext = true
				break
			}
		}
		return name, hasNext
	}
	return "", false
}

func (s *liveSession) disableVideoEncoder(name string) {
	if s == nil || name == "" {
		return
	}
	s.disabledEncoderMu.Lock()
	if s.disabledEncoders == nil {
		s.disabledEncoders = make(map[string]bool)
	}
	s.disabledEncoders[name] = true
	s.disabledEncoderMu.Unlock()
}

func isNativeCaptureBackend(backend string) bool {
	switch backend {
	case "dxgi", "sck", "wayland-pipewire":
		return true
	default:
		return false
	}
}

const videoMidStreamHealthyReset = 30 * time.Second

var videoMidStreamStallTimeout = 6 * time.Second

func videoFirstFrameTimeout(codec protocol.VideoCodec) time.Duration {
	return videoFirstFrameTimeoutForBackend(codec, "")
}

func videoFirstFrameTimeoutForBackend(codec protocol.VideoCodec, captureBackend string) time.Duration {
	if isNativeCaptureBackend(captureBackend) {
		if codec == protocol.VideoCodecAV1 {
			return 6 * time.Second
		}
		return 5 * time.Second
	}
	if codec == protocol.VideoCodecAV1 {
		return 15 * time.Second
	}
	return 10 * time.Second
}

func (s *liveSession) rtpVideoLoop(ctx context.Context, codec protocol.VideoCodec) error {
	track := s.videoTracks[codec]
	encoder, hasAltEncoder := s.selectVideoEncoder(codec)
	if track == nil {
		return fmt.Errorf("%s RTP track is not configured", codec)
	}
	if s.ffmpegPath == "" {
		return errors.New("ffmpeg is not configured")
	}
	if encoder == "" {
		return fmt.Errorf("%s encoder is unavailable", codec)
	}
	for {
		encoder, hasAltEncoder = s.selectVideoEncoder(codec)
		if encoder == "" {
			return fmt.Errorf("%s encoder is unavailable", codec)
		}
		if err := ctx.Err(); err != nil {
			return nil
		}
		select {
		case <-s.videoChanged:
			return errVideoReconfigure
		default:
		}
		monitor, ok := s.currentMonitor()
		if !ok {
			return errors.New("no monitor is available for RTP capture")
		}
		settings := s.currentVideoSettings()
		relay := s.relayTransport.Load()
		fileActive := s.fileTransferActive()
		width, height := videoFrameSizeForCodec(settings, relay, codec)
		fps := effectiveVideoFPS(codec, settings.FPS, width, height, relay)
		if fileActive {
			fps = min(fps, 15)
		}
		scale := int(s.videoBitrateScale.Load())
		if scale <= 0 {
			scale = 100
		}
		packetizer := s.videoPacketizers[codec]
		if packetizer == nil {
			var err error
			packetizer, err = videostream.NewPacketizer(codec, fps)
			if err != nil {
				return err
			}
			if s.videoPacketizers != nil {
				s.videoPacketizers[codec] = packetizer
			}
		} else {
			packetizer.SetFPS(fps)
		}
		s.sendVideoPolicy()

		chroma444 := effectiveChroma444(settings, codec, encoder, relay)
		hideCursor := s.effectiveHideRemoteCursor(settings)
		procCtx, cancel := context.WithCancel(ctx)
		stderr := &limitedLogBuffer{limit: 16 << 10}
		allowNative := !s.disableNativeCapture.Load()
		proc, captureBackend, err := startVideoCapture(procCtx, s.agent.loggerOrNil(), s.ffmpegPath, codec, encoder, monitor, width, height, fps, relay, fileActive, scale, settings.MaxBitrateKbps, chroma444, hideCursor, allowNative, stderr)
		if err != nil {
			cancel()
			return fmt.Errorf("start %s encoder: %w", codec, err)
		}
		stdout := proc.Stdout()
		go watchDesktopSwitch(procCtx, proc.Desktop(), s.requestVideoReconfigure)
		if hideCursor {
			go s.runCursorShapeSync(procCtx)
		}
		s.agent.log.Info("video encoder started", "codec", codec, "encoder", encoder, "capture", captureBackend, "path", s.ffmpegPath, "width", width, "height", height, "fps", fps, "relay", relay, "file_active", fileActive, "chroma444", chroma444, "desktop", proc.Desktop())

		var firstFrameSeen atomic.Bool
		var firstFrameTimedOut atomic.Bool
		var lastFrameAt atomic.Int64
		var midStreamStalled atomic.Bool
		runStartedAt := time.Now()
		firstFrameTimeout := videoFirstFrameTimeoutForBackend(codec, captureBackend)
		firstFrameTimer := time.AfterFunc(firstFrameTimeout, func() {
			if !firstFrameSeen.Load() {
				firstFrameTimedOut.Store(true)
				cancel()
			}
		})

		done := make(chan error, 1)
		readerDone := make(chan struct{})
		go func() {
			defer close(readerDone)
			reader, err := videostream.NewIVFFrameReader(stdout, codec)
			if err != nil {
				done <- err
				return
			}
			for {
				frame, err := reader.ReadFrame()
				if err != nil {
					if errors.Is(err, io.EOF) {
						done <- nil
					} else {
						done <- err
					}
					return
				}
				lastFrameAt.Store(time.Now().UnixNano())
				if firstFrameSeen.CompareAndSwap(false, true) {
					firstFrameTimer.Stop()
				}
				packets := packetizer.PacketizeAt(frame, time.Now())
				chunkSize, maxPacing := rtpPacingPlan(len(packets), fps)
				chunkSleep := time.Duration(0)
				if chunkSize > 0 {
					chunkCount := (len(packets) + chunkSize - 1) / chunkSize
					if chunkCount > 1 {
						chunkSleep = max(500*time.Microsecond, min(2*time.Millisecond, maxPacing/time.Duration(chunkCount-1)))
					}
				}
				frameStart := time.Now()
				for index, packet := range packets {
					if err := track.WriteRTP(packet); err != nil {
						done <- err
						return
					}
					if chunkSize > 0 && chunkSleep > 0 && (index+1)%chunkSize == 0 && index+1 < len(packets) && time.Since(frameStart) < maxPacing {
						if procCtx.Err() != nil {
							done <- procCtx.Err()
							return
						}
						time.Sleep(chunkSleep)
					}
				}
				if s.videoFrameAt.Load() == 0 {
					s.videoFrameAt.CompareAndSwap(0, time.Now().UnixNano())
				}
				s.videoFrameSent.Store(true)
				s.videoFramesSent.Add(1)
			}
		}()

		watchdogDone := make(chan struct{})
		go func() {
			defer close(watchdogDone)
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-procCtx.Done():
					return
				case now := <-ticker.C:
					if !firstFrameSeen.Load() {
						continue
					}
					last := lastFrameAt.Load()
					if last <= 0 {
						continue
					}
					stall := now.Sub(time.Unix(0, last))
					if stall >= videoMidStreamStallTimeout {
						if midStreamStalled.CompareAndSwap(false, true) {
							if logger := s.agent.loggerOrNil(); logger != nil {
								logger.Warn("video encoder stalled mid-stream; restarting", "codec", codec, "encoder", encoder, "capture", captureBackend, "stall", stall)
							}
							cancel()
						}
						return
					}
				}
			}
		}()

		select {
		case <-ctx.Done():
			firstFrameTimer.Stop()
			cancel()
			<-watchdogDone
			<-readerDone
			_ = proc.Wait()
			return nil
		case <-s.videoChanged:
			firstFrameTimer.Stop()
			cancel()
			<-watchdogDone
			<-readerDone
			_ = proc.Wait()
			return errVideoReconfigure
		case err := <-done:
			firstFrameTimer.Stop()
			wasCancelled := procCtx.Err() != nil
			cancel()
			<-watchdogDone
			<-readerDone
			waitErr := proc.Wait()
			if ctx.Err() != nil {
				return nil
			}
			if !midStreamStalled.Load() && firstFrameSeen.Load() && time.Since(runStartedAt) >= videoMidStreamHealthyReset {
				s.videoMidStreamStalls.Store(0)
			}
			if midStreamStalled.Load() {
				return s.handleMidStreamStall(codec, encoder, captureBackend, hasAltEncoder)
			}
			stderrText := stderr.String()
			if err == nil {
				err = waitErr
			}
			isTransient := errors.Is(err, capture.ErrDXGIAccessLost) || isTransientCaptureStderr(stderrText)
			if firstFrameTimedOut.Load() {
				if isTransient {
					return fmt.Errorf("%w: %s encoder produced no frames within %s; %s", errVideoCaptureTransient, codec, firstFrameTimeout, stderrText)
				}
				if isNativeCaptureBackend(captureBackend) && !s.disableNativeCapture.Swap(true) {
					if logger := s.agent.loggerOrNil(); logger != nil {
						logger.Warn("native capture timed out before first frame; falling back to legacy capture", "codec", codec, "backend", captureBackend)
					}
					return errVideoReconfigure
				}
				if hasAltEncoder {
					s.disableVideoEncoder(encoder)
					if logger := s.agent.loggerOrNil(); logger != nil {
						logger.Warn("encoder timed out before first frame; trying alternate encoder", "codec", codec, "encoder", encoder)
					}
					return errVideoReconfigure
				}
				return fmt.Errorf("%s encoder produced no frames within %s; %s", codec, firstFrameTimeout, stderrText)
			}
			if firstFrameSeen.Load() && (!wasCancelled || isTransient) {
				return fmt.Errorf("%w: %s capture interrupted: %w; %s", errVideoCaptureTransient, codec, err, stderrText)
			}
			if isTransient {
				return fmt.Errorf("%w: %s capture blocked: %v; %s", errVideoCaptureTransient, codec, err, stderrText)
			}
			if !firstFrameSeen.Load() {
				if isNativeCaptureBackend(captureBackend) && !s.disableNativeCapture.Swap(true) {
					if logger := s.agent.loggerOrNil(); logger != nil {
						logger.Warn("native capture failed before first frame; falling back to legacy capture", "codec", codec, "backend", captureBackend, "err", err)
					}
					return errVideoReconfigure
				}
				if hasAltEncoder {
					s.disableVideoEncoder(encoder)
					if logger := s.agent.loggerOrNil(); logger != nil {
						logger.Warn("encoder failed before first frame; trying alternate encoder", "codec", codec, "encoder", encoder, "err", err)
					}
					return errVideoReconfigure
				}
			}
			if err != nil {
				return fmt.Errorf("%s encoder stopped: %w; %s", codec, err, stderrText)
			}
			return fmt.Errorf("%s encoder exited without an error; %s", codec, stderrText)
		}
	}
}

func (s *liveSession) handleMidStreamStall(codec protocol.VideoCodec, encoder, captureBackend string, hasAltEncoder bool) error {
	stalls := s.videoMidStreamStalls.Add(1)
	if stalls >= 2 {
		if isNativeCaptureBackend(captureBackend) && !s.disableNativeCapture.Swap(true) {
			if logger := s.agent.loggerOrNil(); logger != nil {
				logger.Warn("native capture stalled repeatedly mid-stream; falling back to legacy capture", "codec", codec, "encoder", encoder, "backend", captureBackend)
			}
			s.videoMidStreamStalls.Store(0)
			return errVideoReconfigure
		}
		if hasAltEncoder {
			s.disableVideoEncoder(encoder)
			if logger := s.agent.loggerOrNil(); logger != nil {
				logger.Warn("encoder stalled repeatedly mid-stream; trying alternate encoder", "codec", codec, "encoder", encoder)
			}
			s.videoMidStreamStalls.Store(0)
			return errVideoReconfigure
		}
	}
	return errVideoReconfigure
}

func isTransientCaptureStderr(stderrText string) bool {
	lower := strings.ToLower(stderrText)
	for _, needle := range []string{
		"access is denied",
		"getdibits",
		"bitblt",
		"failed to capture image",
		"can't find window",
		"could not enumerate",
		"desktop is locked",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

type limitedLogBuffer struct {
	mu    sync.Mutex
	limit int
	buf   bytes.Buffer
}

func (b *limitedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if b.limit > 0 {
		if len(p) > b.limit {
			p = p[:b.limit]
		}
		if b.buf.Len()+len(p) > b.limit {
			trim := b.buf.Len() + len(p) - b.limit
			data := b.buf.Bytes()
			if trim >= len(data) {
				b.buf.Reset()
			} else {
				copy(data, data[trim:])
				b.buf.Truncate(len(data) - trim)
			}
		}
	}
	_, _ = b.buf.Write(p)
	return n, nil
}

func (b *limitedLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
