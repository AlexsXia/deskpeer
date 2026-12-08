//go:build windows || darwin || linux

package main

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/media"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/videostream"
	"syngnat.top/deskpeer/internal/winlock"
)

var (
	errNativePipelineFallback      = errors.New("native media pipeline fallback required")
	probeNativeVideoEncoderFn      = media.ProbeNativeEncoder
	openNativeVideoCaptureSourceFn = openNativeVideoCaptureSource
)

type nativeVideoCaptureSource interface {
	ReadSurface(ctx context.Context, timeoutMs uint32) (media.FrameSurface, error)
	DeviceHandle() uintptr
	Backend() string
	Desktop() string
	Close() error
}

type nativeCurtainFrameObserver interface {
	ProtectedContentMaskedOut() bool
	SampleFrameMostlyBlack(ctx context.Context) (isBlack bool, ok bool)
}

const nativeCurtainSampleInterval = 150 * time.Millisecond

func isNativeOnlyPatentCodec(codec protocol.VideoCodec) bool {
	switch protocol.NormalizeVideoCodec(codec) {
	case protocol.VideoCodecH264, protocol.VideoCodecHEVC:
		return true
	default:
		return false
	}
}

func mediaCodecFromProtocol(codec protocol.VideoCodec) (media.Codec, bool) {
	switch protocol.NormalizeVideoCodec(codec) {
	case protocol.VideoCodecH264:
		return media.CodecH264, true
	case protocol.VideoCodecHEVC:
		return media.CodecHEVC, true
	case protocol.VideoCodecAV1:
		return media.CodecAV1, true
	default:
		return "", false
	}
}

func shouldTryNativeMediaEncode(codec protocol.VideoCodec, allowNative bool) bool {
	if isNativeOnlyPatentCodec(codec) {
		// Route B: H.264/HEVC must NEVER execute via bundled FFmpeg.
		return true
	}
	if !allowNative || media.IsNativeDisabled() {
		return false
	}
	_, ok := mediaCodecFromProtocol(codec)
	return ok
}

func (s *liveSession) runNativeMediaVideoRun(
	ctx context.Context,
	codec protocol.VideoCodec,
	monitor capture.Monitor,
	width, height, fps, pacingBps int,
	chroma444, hideCursor, relay bool,
	relayCapKbps int,
	activeFP videoEncoderFingerprint,
	track *webrtc.TrackLocalStaticRTP,
	packetizer *videostream.Packetizer,
) error {
	mediaCodec, ok := mediaCodecFromProtocol(codec)
	if !ok {
		return errNativePipelineFallback
	}
	if s.disableNativeEncoder.Load() || media.IsNativeDisabled() {
		return errNativePipelineFallback
	}
	if _, ok := probeNativeVideoEncoderFn(mediaCodec, chroma444); !ok {
		return fmt.Errorf("%w: native %s encoder unavailable (chroma444=%v)", errNativePipelineFallback, codec, chroma444)
	}
	procCtx, cancel := context.WithCancel(ctx)
	src, err := openNativeVideoCaptureSourceFn(procCtx, monitor, width, height, fps, chroma444, hideCursor)
	if err != nil {
		cancel()
		if errors.Is(err, errVideoCaptureTransient) {
			return err
		}
		return fmt.Errorf("%w: %v", errNativePipelineFallback, err)
	}
	intraRefresh := s.desiredNativeIntraRefreshFrames(fps)
	enc, err := media.NewVideoEncoder(media.EncoderConfig{
		Codec:              mediaCodec,
		Width:              width,
		Height:             height,
		FPS:                fps,
		BitrateBps:         int64(pacingBps),
		MaxBitrateBps:      int64(pacingBps) * 3 / 2,
		Chroma444:          chroma444,
		LowLatency:         true,
		IntraRefreshFrames: intraRefresh,
		DeviceHandle:       src.DeviceHandle(),
	})
	if err != nil {
		cancel()
		_ = src.Close()
		return fmt.Errorf("%w: %v", errNativePipelineFallback, err)
	}
	defer enc.Close()

	captureBackend := src.Backend()
	s.setActiveCaptureBackend(captureBackend)
	s.videoFrameAt.Store(0)
	s.resetPLIBurstState()

	var pendingPacerBps atomic.Int64
	s.nativeCtrl.setActive(enc, activeFP, intraRefresh, func(bps int64) {
		pendingPacerBps.Store(bps)
	})
	defer s.nativeCtrl.clearActive(enc)

	if s.agent != nil && s.agent.log != nil {
		s.agent.log.Info("native video encoder started", "codec", codec, "backend", enc.Backend(), "capture", captureBackend, "width", width, "height", height, "fps", fps, "bitrate", pacingBps, "chroma444", chroma444)
	}
	if hideCursor {
		go s.runCursorShapeSync(procCtx)
	}
	if desktop := src.Desktop(); desktop != "" {
		go watchDesktopSwitch(procCtx, desktop, func() {
			s.nativeCtrl.desktopSwitch.Store(true)
			s.requestUrgentVideoReconfigure()
		})
	}

	var firstFrameSeen atomic.Bool
	var firstFrameTimedOut atomic.Bool
	var lastFrameAt atomic.Int64
	firstFrameTimeout := videoFirstFrameTimeoutForBackend(codec, captureBackend)
	firstFrameTimer := time.AfterFunc(firstFrameTimeout, func() {
		if !firstFrameSeen.Load() {
			firstFrameTimedOut.Store(true)
			cancel()
		}
	})

	pool := s.ensureVideoPacketPool()
	qCap := rtpSendQueueCapacity(relay, relayCapKbps)
	rtpSendQueue := make(chan pooledFrameBatch, qCap)
	recycleCh := make(chan []*videostream.PooledPacket, qCap+2)
	done := make(chan error, 2)
	s.syncPeerVideoWireRateCap()
	streamPacer := newRTPStreamPacer(pacingBps, relayCapKbps, fps, relay)

	pacerDone := make(chan struct{})
	go func() {
		defer close(pacerDone)
		s.runPooledPacerLoop(procCtx, streamPacer, pool, rtpSendQueue, recycleCh, &pendingPacerBps, relay, relayCapKbps, fps, track, done)
	}()

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		defer close(rtpSendQueue)
		done <- s.runNativeEncodeLoop(procCtx, src, enc, codec, monitor.RefreshRate, fps, packetizer, pool, rtpSendQueue, recycleCh, &firstFrameSeen, &lastFrameAt, firstFrameTimer)
	}()

	teardown := func() {
		firstFrameTimer.Stop()
		cancel()
		_ = src.Close()
		if s.peer != nil {
			s.peer.ResetVideoWirePacer()
		}
		<-workerDone
		<-pacerDone
	}

	classifyExit := func(runErr error) error {
		teardown()
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(runErr, errVideoCaptureTransient) || errors.Is(runErr, media.ErrScreenLocked) || errors.Is(runErr, capture.ErrDXGIAccessLost) {
			return fmt.Errorf("%w: %v", errVideoCaptureTransient, runErr)
		}
		if errors.Is(runErr, media.ErrNativeUnavailable) {
			if !firstFrameSeen.Load() {
				s.disableNativeEncoder.Store(true)
			}
			return fmt.Errorf("%w: %v", errNativePipelineFallback, runErr)
		}
		if !firstFrameSeen.Load() {
			if firstFrameTimedOut.Load() {
				if winlock.IsSessionLocked() || media.IsScreenLocked() {
					return fmt.Errorf("%w: native %s capture locked before first frame", errVideoCaptureTransient, codec)
				}
				return fmt.Errorf("%w: native %s encoder timed out before first frame", errNativePipelineFallback, codec)
			}
			s.disableNativeEncoder.Store(true)
			return fmt.Errorf("%w: native %s encode failed: %v", errNativePipelineFallback, codec, runErr)
		}
		if runErr != nil {
			return fmt.Errorf("%w: native %s stream interrupted: %v", errVideoCaptureTransient, codec, runErr)
		}
		return errVideoReconfigure
	}

	for {
		select {
		case <-ctx.Done():
			teardown()
			return nil
		case <-s.videoChanged:
			urgent, exitErr, exited := s.settleVideoReconfigure(ctx, done)
			if exited {
				return classifyExit(exitErr)
			}
			if !s.nativeCtrl.desktopSwitch.Swap(false) {
				if curFP, hasCur := s.nativeCtrl.activeFingerprint(); hasCur {
					if nextFP, ok := s.currentVideoEncoderFingerprint(); ok && nextFP.sameNativeStructuralConfig(curFP) {
						bitrateOK := true
						if nextFP.bitrateBps != curFP.bitrateBps {
							if berr := s.nativeCtrl.setBitrate(int64(nextFP.bitrateBps), &nextFP); berr != nil {
								bitrateOK = false
							} else {
								s.sendVideoPolicy()
							}
						}
						if bitrateOK {
							if urgent {
								_ = s.nativeCtrl.forceIDR()
							}
							s.syncNativeIntraRefresh(nextFP.fps)
							continue
						}
					}
				}
			}
			teardown()
			if ctx.Err() != nil {
				return nil
			}
			return errVideoReconfigure
		case runErr := <-done:
			return classifyExit(runErr)
		}
	}
}

func (s *liveSession) runNativeEncodeLoop(
	ctx context.Context,
	src nativeVideoCaptureSource,
	enc media.VideoEncoder,
	codec protocol.VideoCodec,
	refreshHz, fps int,
	packetizer *videostream.Packetizer,
	pool *videostream.PacketPool,
	rtpSendQueue chan<- pooledFrameBatch,
	recycleCh <-chan []*videostream.PooledPacket,
	firstFrameSeen *atomic.Bool,
	lastFrameAt *atomic.Int64,
	firstFrameTimer *time.Timer,
) error {
	pacer := newRawFramePacerForRefresh(rawPipeKeepaliveInterval("", fps), refreshHz, fps)
	maxTimeoutMs := pacer.maxReadTimeoutMs(40)
	var pendingSurf, lastSurf media.FrameSurface
	var lastCurtainSampleAt time.Time
	defer func() {
		if pendingSurf != nil {
			pendingSurf.Release()
		}
		if lastSurf != nil {
			lastSurf.Release()
		}
	}()

	for ctx.Err() == nil {
		if pendingSurf != nil {
			if wait := pacer.waitUntilReady(time.Now()); wait > 0 && !sleepContext(ctx, wait) {
				return nil
			}
		} else {
			if wait := pacer.waitUntilReady(time.Now()); wait > 0 && !sleepContext(ctx, wait) {
				return nil
			}
			timeoutMs := uint32(pacer.readTimeoutMs(time.Now(), maxTimeoutMs))
			surf, rerr := src.ReadSurface(ctx, timeoutMs)
			if rerr != nil {
				if errors.Is(rerr, media.ErrNativeUnavailable) {
					s.disableNativeCapture.Store(true)
				}
				return rerr
			}
			if surf != nil {
				pendingSurf = surf
			}
		}

		emitNow := time.Now()
		if !pacer.shouldEmit(emitNow, pendingSurf != nil) {
			continue
		}

		isRepeat := pendingSurf == nil
		var encodeSurf media.FrameSurface
		if pendingSurf != nil {
			if lastSurf != nil {
				lastSurf.Release()
			}
			lastSurf = pendingSurf
			pendingSurf = nil
			encodeSurf = lastSurf
		} else if lastSurf != nil {
			encodeSurf = lastSurf
		} else {
			continue
		}

		s.observeNativeCurtainFrame(ctx, src, encodeSurf, emitNow, &lastCurtainSampleAt)

		pkt, eerr := enc.Encode(ctx, encodeSurf)
		if eerr != nil {
			if pkt.Release != nil {
				pkt.Release()
			}
			if !firstFrameSeen.Load() && encodeSurf.NativeHandle() != 0 {
				if switcher, ok := src.(interface{ SwitchToCPU() bool }); ok && switcher.SwitchToCPU() {
					lastSurf.Release()
					lastSurf = nil
					continue
				}
			}
			return eerr
		}
		if isRepeat {
			pacer.markEmittedRepeat(emitNow)
		} else {
			pacer.markEmitted(emitNow)
		}
		if len(pkt.Data) == 0 {
			if pkt.Release != nil {
				pkt.Release()
			}
			continue
		}

		now := time.Now()
		lastFrameAt.Store(now.UnixNano())
		if firstFrameSeen.CompareAndSwap(false, true) {
			firstFrameTimer.Stop()
		}

		var dst []*videostream.PooledPacket
		select {
		case dst = <-recycleCh:
		default:
		}
		pkts, perr := packetizer.PacketizeAtInto(codec, pkt.Data, now, videostream.RTPMTU, pool, dst)
		if pkt.Release != nil {
			pkt.Release()
		}
		if perr != nil || len(pkts) == 0 {
			videostream.ReleaseAll(pkts)
			continue
		}
		frameID := s.nextFECFrameID()
		select {
		case rtpSendQueue <- pooledFrameBatch{packets: pkts, frameID: frameID, isKeyframe: pkt.IsKeyframe}:
		case <-ctx.Done():
			videostream.ReleaseAll(pkts)
			return nil
		}
	}
	return nil
}

func (s *liveSession) observeNativeCurtainFrame(
	ctx context.Context,
	src nativeVideoCaptureSource,
	surf media.FrameSurface,
	now time.Time,
	lastSampleAt *time.Time,
) {
	if s == nil {
		return
	}
	curtainActive := s.privacyCurtain.Load()
	if !s.curtainGuard.shouldSample(curtainActive) {
		return
	}
	if lastSampleAt != nil && !lastSampleAt.IsZero() && now.Sub(*lastSampleAt) < nativeCurtainSampleInterval {
		return
	}
	var maskedOut, isBlack, ok bool
	if obs, hasObs := src.(nativeCurtainFrameObserver); hasObs {
		maskedOut = obs.ProtectedContentMaskedOut()
		isBlack, ok = obs.SampleFrameMostlyBlack(ctx)
	}
	if !ok {
		isBlack, ok = media.IsSurfaceMostlyBlack(surf)
	}
	if !ok && maskedOut {
		isBlack = true
		ok = true
	}
	if !ok {
		return
	}
	if lastSampleAt != nil {
		*lastSampleAt = now
	}
	s.observeCapturedBlackStateAt(now, isBlack, maskedOut)
}
