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

	"github.com/pion/rtp"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/videostream"
	"syngnat.top/deskpeer/internal/winlock"
)

func (s *liveSession) selectVideoEncoder(codec protocol.VideoCodec) (string, bool) {
	if s == nil || s.agent == nil {
		return "", false
	}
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
	case "dxgi", "sck", "cgdisplay", "wayland-pipewire":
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

func rtpSendQueueCapacity(relay bool, relayNodeMaxKbps int) int {
	if relay {
		relayCapBps := effectiveRelayCapBps(relayNodeMaxKbps)
		if relayCapBps > 0 && relayCapBps <= 6_000_000 {
			return 5
		}
	}
	return 3
}

func (s *liveSession) rtpVideoLoop(ctx context.Context, codec protocol.VideoCodec) error {
	endTimer := beginVideoHighResTimer()
	defer endTimer()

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
		relayCapKbps := int(s.relayMaxBitrateKbps.Load())
		fileActive := s.fileTransferActive()
		width, height := videoFrameSizeForCodecWithRelayCap(settings, relay, codec, relayCapKbps)
		fps := effectiveVideoFPSWithRelayCap(codec, settings.FPS, width, height, relay, monitor.RefreshRate, relayCapKbps)
		if fileActive {
			fps = min(fps, 15)
		}
		scale := int(s.videoBitrateScale.Load())
		if scale <= 0 {
			scale = 100
		}
		chroma444 := effectiveChroma444WithRelayCap(settings, codec, encoder, relay, relayCapKbps)
		pacingBps := effectiveVideoBitrateForEncoderWithRelayCap(width, height, fps, encoder, chroma444, relay, fileActive, scale, settings.MaxBitrateKbps, relayCapKbps)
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
		if sender := s.videoSenders[codec]; sender != nil {
			packetizer.SetPlayoutDelayExtID(session.PlayoutDelayExtensionID(sender))
		}
		s.sendVideoPolicy()

		hideCursor := s.effectiveHideRemoteCursor(settings)
		encoderSpeed := s.activeEncoderSpeedWithChroma(encoder, settings, width, height, fps, chroma444)
		activeFP := videoEncoderFingerprint{
			codec:        codec,
			encoder:      encoder,
			width:        width,
			height:       height,
			fps:          fps,
			bitrateBps:   pacingBps,
			chroma444:    chroma444,
			hideCursor:   hideCursor,
			encoderSpeed: encoderSpeed,
			monitorID:    monitor.ID,
			relay:        relay,
			relayCapKbps: relayCapKbps,
			allowNative:  !s.disableNativeCapture.Load(),
		}
		procCtx, cancel := context.WithCancel(ctx)
		stderr := &limitedLogBuffer{limit: 16 << 10}
		allowNative := activeFP.allowNative
		// Each encoder run starts a fresh RTCP settle window: loss reports and
		// PLIs that describe the previous process (or this run's first
		// keyframe) must not immediately trigger another restart.
		s.videoFrameAt.Store(0)
		captureCtx := withRawFrameObserver(procCtx, s.observeCapturedBGRAFrame)
		proc, captureBackend, err := startVideoCaptureWithRelayCap(captureCtx, s.agent.loggerOrNil(), s.ffmpegPath, codec, encoder, encoderSpeed, monitor, width, height, fps, relay, fileActive, scale, settings.MaxBitrateKbps, relayCapKbps, chroma444, hideCursor, allowNative, stderr)
		if err != nil {
			cancel()
			return fmt.Errorf("start %s encoder: %w", codec, err)
		}
		s.setActiveCaptureBackend(captureBackend)
		stdout := proc.Stdout()
		go watchDesktopSwitch(procCtx, proc.Desktop(), s.requestUrgentVideoReconfigure)
		if hideCursor {
			go s.runCursorShapeSync(procCtx)
		}
		s.agent.log.Info("video encoder started", "codec", codec, "encoder", encoder, "encoder_speed", encoderSpeed, "capture", captureBackend, "path", s.ffmpegPath, "width", width, "height", height, "fps", fps, "refresh_hz", monitor.RefreshRate, "monitor", monitor.ID, "bitrate", pacingBps, "relay", relay, "file_active", fileActive, "chroma444", chroma444, "desktop", proc.Desktop())

		var firstFrameSeen atomic.Bool
		var firstFrameTimedOut atomic.Bool
		var lastFrameAt atomic.Int64
		var runFrames atomic.Uint64
		var pacerBlockedNs atomic.Int64
		var pacerBlockStartNs atomic.Int64
		var midStreamStalled atomic.Bool
		runStartedAt := time.Now()
		firstFrameTimeout := videoFirstFrameTimeoutForBackend(codec, captureBackend)
		firstFrameTimer := time.AfterFunc(firstFrameTimeout, func() {
			if !firstFrameSeen.Load() {
				firstFrameTimedOut.Store(true)
				cancel()
			}
		})

		done := make(chan error, 2)
		rtpSendQueue := make(chan []*rtp.Packet, rtpSendQueueCapacity(relay, relayCapKbps))
		s.syncPeerVideoWireRateCap()
		streamPacer := newRTPStreamPacer(pacingBps, relayCapKbps, fps, relay)
		pacerDone := make(chan struct{})
		go func() {
			defer close(pacerDone)
			defer streamPacer.stop()
			for packets := range rtpSendQueue {
				if procCtx.Err() != nil {
					return
				}
				if err := streamPacer.writeFrame(procCtx, packets, track.WriteRTP); err != nil {
					if procCtx.Err() == nil {
						done <- err
					}
					return
				}
				if s.videoFrameAt.Load() == 0 {
					s.videoFrameAt.CompareAndSwap(0, time.Now().UnixNano())
				}
				s.videoFrameSent.Store(true)
				s.videoFramesSent.Add(1)
			}
		}()

		readerDone := make(chan struct{})
		go func() {
			defer close(readerDone)
			defer close(rtpSendQueue)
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
				now := time.Now()
				// Count encoder output pre-pacer so tight-relay RTP pacing
				// backpressure never masquerades as CPU starvation and triggers
				// permanent SVT-AV1 preset downgrades (p8 -> p9).
				runFrames.Add(1)
				lastFrameAt.Store(now.UnixNano())
				if firstFrameSeen.CompareAndSwap(false, true) {
					firstFrameTimer.Stop()
				}
				packets := packetizer.PacketizeAt(frame, now)
				if len(packets) == 0 {
					continue
				}
				select {
				case rtpSendQueue <- packets:
				default:
					blockStart := time.Now()
					pacerBlockStartNs.Store(blockStart.UnixNano())
					select {
					case rtpSendQueue <- packets:
						pacerBlockStartNs.Store(0)
						if blocked := time.Since(blockStart); blocked > 0 {
							pacerBlockedNs.Add(int64(blocked))
						}
					case <-procCtx.Done():
						pacerBlockStartNs.Store(0)
						return
					}
				}
			}
		}()

		monitorThroughput := canAutoStepDownEncoderSpeedForBackend(settings.EncoderSpeed, encoder, encoderSpeed, captureBackend)
		throughputTracker := newEncoderThroughputTracker(fps)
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
					totalBlocked := time.Duration(pacerBlockedNs.Load())
					if startNs := pacerBlockStartNs.Load(); startNs > 0 {
						if inflight := now.Sub(time.Unix(0, startNs)); inflight > 0 {
							totalBlocked += inflight
						}
					}
					if monitorThroughput && throughputTracker.observeWithBackpressure(now, runFrames.Load(), totalBlocked) {
						downgrades := s.encoderSpeedDowngrades.Add(1)
						if downgrades > maxEncoderSpeedDowngrades {
							s.encoderSpeedDowngrades.Store(maxEncoderSpeedDowngrades)
						}
						nextSpeed := s.activeEncoderSpeedWithChroma(encoder, settings, width, height, fps, chroma444)
						reqCodec, _ := s.requestedVideoCodec.Load().(protocol.VideoCodec)
						if shouldSwitchSVTAV1ToVP9OnStepDown(reqCodec, encoder, nextSpeed, s.snapshotVideoCodecs()) {
							if s.fallbackVideo("libsvtav1 throughput fell below preset 8 (SCM disabled)", protocol.VideoCodecAuto) {
								if logger := s.agent.loggerOrNil(); logger != nil {
									logger.Warn("switching from libsvtav1 to vp9 instead of preset 9 (SCM off)", "from_speed", encoderSpeed, "target_fps", fps)
								}
								return
							}
						}
						if logger := s.agent.loggerOrNil(); logger != nil {
							logger.Warn("auto encoder speed stepped down due to low throughput", "encoder", encoder, "from", encoderSpeed, "to", nextSpeed, "target_fps", fps)
						}
						s.requestVideoReconfigure()
						return
					}
				}
			}
		}()

		for {
			select {
			case <-ctx.Done():
				firstFrameTimer.Stop()
				cancel()
				<-watchdogDone
				<-readerDone
				<-pacerDone
				_ = proc.Wait()
				return nil
			case <-s.videoChanged:
				// Keep streaming while further changes (e.g. a bitrate slider being
				// dragged) arrive, then restart the encoder once. Urgent PLI
				// recoveries bypass the quiet delay immediately; non-urgent
				// reconfigures whose settled effective config matches activeFP
				// (e.g. a tiny file transfer starting and ending within 200ms)
				// skip killing and restarting capture/FFmpeg altogether.
				urgent, exited := s.settleVideoReconfigure(ctx, done)
				if !urgent && !exited && ctx.Err() == nil {
					if nextFP, ok := s.currentVideoEncoderFingerprint(); ok && nextFP == activeFP {
						continue
					}
				}
				firstFrameTimer.Stop()
				cancel()
				<-watchdogDone
				<-readerDone
				<-pacerDone
				_ = proc.Wait()
				if ctx.Err() != nil {
					return nil
				}
				return errVideoReconfigure
			case err := <-done:
				firstFrameTimer.Stop()
				wasCancelled := procCtx.Err() != nil
				cancel()
				<-watchdogDone
				<-readerDone
				<-pacerDone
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
				isTransient := errors.Is(err, capture.ErrDXGIAccessLost) || errors.Is(waitErr, capture.ErrDXGIAccessLost) || isTransientCaptureStderr(stderrText)
				if firstFrameTimedOut.Load() {
					sessionLocked := winlock.IsSessionLocked()
					if isTransient || sessionLocked {
						return fmt.Errorf("%w: %s encoder produced no frames within %s; %s", errVideoCaptureTransient, codec, firstFrameTimeout, stderrText)
					}
					if shouldDisableNativeCaptureOnFirstFrameTimeout(captureBackend, isTransient, sessionLocked) && !s.disableNativeCapture.Swap(true) {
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
