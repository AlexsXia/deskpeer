package main

import (
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/protocol"
)

func senderActiveSSRC(sender *webrtc.RTPSender) uint32 {
	if sender == nil {
		return 0
	}
	for _, enc := range sender.GetParameters().Encodings {
		if enc.SSRC != 0 {
			return uint32(enc.SSRC)
		}
	}
	return 0
}

func receiverReportFractionLost(packets []rtcp.Packet, expectedSSRC uint32) (uint8, bool, bool) {
	var lossTotal, lossCount int
	var pli bool
	for _, packet := range packets {
		switch report := packet.(type) {
		case *rtcp.ReceiverReport:
			for _, reception := range report.Reports {
				if expectedSSRC != 0 && reception.SSRC != expectedSSRC {
					continue
				}
				lossTotal += int(reception.FractionLost)
				lossCount++
			}
		case *rtcp.PictureLossIndication:
			if expectedSSRC == 0 || report.MediaSSRC == 0 || report.MediaSSRC == expectedSSRC {
				pli = true
			}
		case *rtcp.FullIntraRequest:
			if expectedSSRC == 0 {
				pli = true
			} else {
				matched := report.MediaSSRC == expectedSSRC
				for _, entry := range report.FIR {
					if entry.SSRC == expectedSSRC {
						matched = true
						break
					}
				}
				if matched || (report.MediaSSRC == 0 && len(report.FIR) == 0) {
					pli = true
				}
			}
		}
	}
	if lossCount == 0 {
		return 0, false, pli
	}
	return uint8(lossTotal / lossCount), true, pli
}

func (s *liveSession) readVideoRTCP(codec protocol.VideoCodec, sender *webrtc.RTPSender) {
	if sender == nil {
		return
	}
	buffer := make([]byte, 8192)
	for {
		n, _, err := sender.Read(buffer)
		if err != nil {
			return
		}
		if s.currentVideoCodec() != codec {
			continue
		}
		packets, err := rtcp.Unmarshal(buffer[:n])
		if err != nil {
			continue
		}
		fractionLost, hasLoss, hasPLI := receiverReportFractionLost(packets, senderActiveSSRC(sender))
		if hasLoss {
			s.adjustVideoBitrate(fractionLost)
		}
		if hasPLI {
			s.requestKeyframe()
		}
	}
}

const (
	rtcpMildLossReportsRequired    = 4
	rtcpHighLossReportsRequired    = 3
	rtcpSevereLossReportsRequired  = 2
	rtcpLowLossReportsRequired     = 8
	rtcpBitrateDownCooldown        = 8 * time.Second
	rtcpSevereBitrateDownCooldown  = 5 * time.Second
	rtcpBitrateUpCooldown          = 15 * time.Second
	rtcpBitrateCeilingRelaxWindow  = 90 * time.Second
	rtcpBitrateCeilingRelaxMax     = 360 * time.Second
	rtcpBitrateCeilingDropPct      = 85
	rtcpBitrateCeilingProbeStep    = 10
	rtcpMinUpscaleDelta            = 8
	rtcpHighBitrateThresholdBps    = 32_000_000
	rtcpPLIHighBitrateThresholdBps = 24_000_000
	rtcpPLILossConfirmMinPct       = 5
	rtcpPLILossConfirmWindow       = 10 * time.Second
	// rtcpEncoderSettleWindow ignores loss reports and PLIs right after each
	// encoder (re)start. Receiver reports lag by ~1 s and describe the previous
	// process; the controller also PLIs while it waits for the first keyframe.
	// Field logs showed every session declaring a "PLI storm" 2.3–2.9 s after
	// the encoder started, restarting it and halving the bitrate.
	rtcpEncoderSettleWindow = 3 * time.Second
)

func (s *liveSession) resetAdaptiveBitrateCeiling() {
	if s == nil {
		return
	}
	s.bitrateMu.Lock()
	s.highLossStreak = 0
	s.lowLossStreak = 0
	s.bitrateCeilingScale = 0
	s.lastCongestionAt = time.Time{}
	s.ceilingProbePending = false
	s.ceilingProbeFailures = 0
	s.lastLossPct = 0
	s.lastLossAt = time.Time{}
	s.bitrateMu.Unlock()
	s.pliMu.Lock()
	s.pliStormCount = 0
	s.lastPLIStormAt = time.Time{}
	s.pliMu.Unlock()
}

func (s *liveSession) resetPLIBurstState() {
	if s == nil {
		return
	}
	s.pliMu.Lock()
	s.pliBurstCount = 0
	s.pliWindowStart = time.Time{}
	s.pliMu.Unlock()
}

func (s *liveSession) recentPLIStormCount(now time.Time) int {
	if s == nil {
		return 0
	}
	s.pliMu.Lock()
	defer s.pliMu.Unlock()
	if s.pliStormCount <= 0 || s.lastPLIStormAt.IsZero() || now.Sub(s.lastPLIStormAt) > rtcpPLIStormStepDownWindow {
		return 0
	}
	return s.pliStormCount
}

func (s *liveSession) ceilingRelaxWindowLocked() time.Duration {
	shift := min(max(s.ceilingProbeFailures, 0), 4)
	window := rtcpBitrateCeilingRelaxWindow << shift
	if window > rtcpBitrateCeilingRelaxMax {
		return rtcpBitrateCeilingRelaxMax
	}
	return window
}

// recordCongestionCeilingLocked lowers the adaptive recovery ceiling below the
// scale that just suffered packet loss or a high-bitrate PLI storm so ABR does
// not sawtooth back into the same uplink wall every 15 seconds (killing and
// restarting FFmpeg + capture on every bounce). Repeated failed ceiling probes
// back off exponentially (90s -> 180s -> 360s).
func (s *liveSession) recordCongestionCeilingLocked(congestedScale, minScale int, now time.Time) {
	if congestedScale <= 0 {
		congestedScale = 100
	}
	if minScale < minVideoBitrateScale {
		minScale = minVideoBitrateScale
	}
	ceiling := max(minScale, min(congestedScale-1, congestedScale*rtcpBitrateCeilingDropPct/100))
	if s.bitrateCeilingScale == 0 || ceiling < s.bitrateCeilingScale {
		s.bitrateCeilingScale = ceiling
	}
	if s.ceilingProbePending {
		if s.ceilingProbeFailures < 4 {
			s.ceilingProbeFailures++
		}
		s.ceilingProbePending = false
	}
	s.lastCongestionAt = now
}

// encoderSettled reports whether the current encoder run produced its first
// frame at least rtcpEncoderSettleWindow ago.
func (s *liveSession) encoderSettled() bool {
	if !s.videoFrameSent.Load() {
		return false
	}
	firstFrameAt := s.videoFrameAt.Load()
	return firstFrameAt != 0 && time.Since(time.Unix(0, firstFrameAt)) >= rtcpEncoderSettleWindow
}

func (s *liveSession) currentBaseBitrateBps() int {
	if s == nil {
		return 0
	}
	settings := s.videoSettings.Load()
	if settings == nil {
		return 0
	}
	relay := s.relayTransport.Load()
	relayCapKbps := int(s.relayMaxBitrateKbps.Load())
	codec := s.currentVideoCodec()
	encoder, _ := s.selectVideoEncoder(codec)
	chroma444 := effectiveChroma444WithRelayCap(*settings, codec, encoder, relay, relayCapKbps)
	width, height := videoFrameSizeForCodecWithRelayCap(*settings, relay, codec, relayCapKbps)
	fps := effectiveVideoFPSWithRelayCap(codec, settings.FPS, width, height, relay, s.currentRefreshRate(), relayCapKbps)
	return effectiveVideoBitrateForEncoderWithRelayCap(
		width,
		height,
		fps,
		encoder,
		chroma444,
		relay,
		s.fileTransferActive(),
		100,
		settings.MaxBitrateKbps,
		relayCapKbps,
	)
}

func (s *liveSession) currentEffectiveBitrateBps() int {
	baseBps := s.currentBaseBitrateBps()
	if baseBps <= 0 {
		return 0
	}
	scale := int(s.videoBitrateScale.Load())
	if scale <= 0 {
		scale = 100
	}
	return scaledVideoBitrate(baseBps, scale)
}

func (s *liveSession) adjustVideoBitrate(fractionLost uint8) {
	if !s.encoderSettled() {
		return
	}
	loss := int(fractionLost) * 100 / 256
	baseBps := s.currentBaseBitrateBps()
	minScale := minVideoBitrateScaleForBase(baseBps)
	highBitrate := baseBps > 0 && scaledVideoBitrate(baseBps, int(s.videoBitrateScale.Load())) > rtcpHighBitrateThresholdBps

	// s.bitrateMu must never be held across requestVideoReconfigure(): that call
	// can reach tryApplyNativeDynamicBitrate -> syncNativeIntraRefresh ->
	// desiredNativeIntraRefreshFrames, which locks s.bitrateMu again. sync.Mutex
	// is not reentrant, so holding it here parked the RTCP reader forever, the
	// RTP pacer stalled behind it and the session froze at a permanent 0 fps
	// with a perfectly healthy encoder in the logs. Everything below mutates
	// state under the lock and reports the decision outside of it.
	_, next, changed := func() (uint32, int, bool) {
		s.bitrateMu.Lock()
		defer s.bitrateMu.Unlock()

		nowTime := time.Now()
		s.lastLossPct = loss
		s.lastLossAt = nowTime

		rawCurrent := s.videoBitrateScale.Load()
		current := int(rawCurrent)
		if current <= 0 {
			current = 100
		}
		next := nextVideoBitrateScale(current, fractionLost)
		if next < current && highBitrate && loss >= 10 {
			next = min(next, max(minScale, current/2))
		}
		if next < minScale {
			next = minScale
		}
		if next == current {
			// Hold highLossStreak across 3-4% deadband reports so alternating
			// 5%/4%/5% loss still converges, while clean (<= 2%) reports reset it.
			if loss <= 2 {
				s.highLossStreak = 0
			}
			s.lowLossStreak = 0
			return rawCurrent, current, false
		}
		if baseBps > 0 {
			oldBps := scaledVideoBitrate(baseBps, current)
			newBps := scaledVideoBitrate(baseBps, next)
			if newBps == oldBps {
				s.highLossStreak = 0
				s.lowLossStreak = 0
				return rawCurrent, current, false
			}
		}

		now := nowTime.UnixNano()
		var cooldown time.Duration
		if next < current {
			s.highLossStreak++
			s.lowLossStreak = 0
			required := rtcpHighLossReportsRequired
			cooldown = rtcpBitrateDownCooldown
			if loss < 10 {
				required = rtcpMildLossReportsRequired
			} else if loss >= 25 || highBitrate {
				required = rtcpSevereLossReportsRequired
				cooldown = rtcpSevereBitrateDownCooldown
			}
			if s.highLossStreak < required {
				return rawCurrent, current, false
			}
		} else {
			ceiling := s.bitrateCeilingScale
			if ceiling > 0 && ceiling < minScale {
				ceiling = minScale
			}
			relaxWindow := s.ceilingRelaxWindowLocked()
			if ceiling > 0 && ceiling < 100 && !s.lastCongestionAt.IsZero() && nowTime.Sub(s.lastCongestionAt) >= relaxWindow {
				ceiling = min(100, ceiling+rtcpBitrateCeilingProbeStep)
			}
			if ceiling > 0 && next > ceiling {
				next = ceiling
			}
			if baseBps > 0 && scaledVideoBitrate(baseBps, next) == scaledVideoBitrate(baseBps, current) {
				s.highLossStreak = 0
				return rawCurrent, current, false
			}
			// Avoid killing and restarting FFmpeg + capture for tiny upward tweaks
			// (e.g. +2% near the ceiling); hold steady until a meaningful gain is
			// available or full recovery (100%) is reached.
			if next <= current || (next-current < rtcpMinUpscaleDelta && next < 100) {
				s.highLossStreak = 0
				return rawCurrent, current, false
			}
			s.lowLossStreak++
			s.highLossStreak = 0
			if s.lowLossStreak < rtcpLowLossReportsRequired {
				return rawCurrent, current, false
			}
			cooldown = rtcpBitrateUpCooldown
		}

		last := s.lastBitrateChange.Load()
		if last != 0 && now-last < int64(cooldown) {
			return rawCurrent, current, false
		}
		if !s.lastBitrateChange.CompareAndSwap(last, now) {
			return rawCurrent, current, false
		}
		s.highLossStreak = 0
		s.lowLossStreak = 0
		if next < current {
			s.recordCongestionCeilingLocked(current, minScale, nowTime)
		} else if s.bitrateCeilingScale > 0 && next > s.bitrateCeilingScale {
			if s.ceilingProbePending && !s.lastCongestionAt.IsZero() && nowTime.Sub(s.lastCongestionAt) >= s.ceilingRelaxWindowLocked() {
				s.ceilingProbeFailures = 0
			}
			s.bitrateCeilingScale = next
			s.lastCongestionAt = nowTime
			s.ceilingProbePending = true
		}
		if !s.videoBitrateScale.CompareAndSwap(rawCurrent, uint32(next)) {
			return rawCurrent, current, false
		}
		return rawCurrent, next, true
	}()
	if !changed {
		return
	}
	if s.agent != nil {
		s.agent.log.Info("adaptive video bitrate", "fraction_lost", fractionLost, "loss_percent", loss, "scale", next, "ceiling", s.ceilingSnapshotScale())
	}
	// Reported outside bitrateMu: requestVideoReconfigure can re-enter it through
	// the native encoder's dynamic-bitrate path.
	s.requestVideoReconfigure()
}

// ceilingSnapshotScale reads bitrateCeilingScale under bitrateMu for logging
// outside the ABR critical section.
func (s *liveSession) ceilingSnapshotScale() int {
	if s == nil {
		return 0
	}
	s.bitrateMu.Lock()
	defer s.bitrateMu.Unlock()
	return s.bitrateCeilingScale
}

// nextVideoBitrateScale is a multiplicative-decrease / multiplicative-increase
// step (like libwebrtc's loss-based controller): loss >= 10% cuts the scale
// proportionally to the loss (at most half per step), sustained 5–9% loss
// trims gently by 10%, and clean links (<= 2% loss) grow by 25%.
func nextVideoBitrateScale(current int, fractionLost uint8) int {
	if current <= 0 {
		current = 100
	}
	loss := int(fractionLost) * 100 / 256
	switch {
	case loss >= 10:
		factor := max(50, 100-loss)
		next := min(current*factor/100, current-1)
		return max(minVideoBitrateScale, next)
	case loss >= 5:
		next := min(current*90/100, current-1)
		return max(minVideoBitrateScale, next)
	case loss <= 2:
		return min(100, current*5/4+5)
	default:
		return current
	}
}

const (
	// Coordinated with the 20-second periodic GOP: when unrecoverable packet
	// loss puts a receiver into waitingForKeyframe, 3 sustained PLIs (~4s on
	// desktop's 2s periodic PLI ticker, ~2-3s on mobile libwebrtc) trigger a
	// clean keyframe recovery without waiting 20s, while recentLoss gating
	// prevents spurious bitrate halving on isolated single packet drops.
	rtcpPLIStormWindow    = 8 * time.Second
	rtcpPLIStormThreshold = 3
	// When a native hardware encoder is active and handles PLIs in-place via
	// ForceIDR(), require more sustained PLIs before tearing down & restarting
	// the encoder pipeline so transient drops never thrash hardware sessions.
	rtcpNativePLIStormThreshold = 5
	rtcpPLIStormRecoveryBackoff = 8 * time.Second
	// Consecutive PLI-storm restarts within a rolling 40s window prove the
	// stream is in a self-reinforcing freeze loop even when NACK masks late
	// packet losses from Pion's ReceiverReport FractionLost (lastLossPct == 0).
	rtcpPLIStormStepDownWindow    = 40 * time.Second
	rtcpPLIStormStepDownThreshold = 2
	rtcpPLIStormHighStepNum       = 70
	rtcpPLIStormStepNum           = 75
	rtcpPLIStormStepDen           = 100
	// Cooldown >= 2s prevents PLI-driven ForceIDR bursts from flooding P2P
	// uplinks with back-to-back 200-500 KB keyframes (which caused continuous
	// UDP drops and 120fps collapse when set to 500ms).
	rtcpNativeForceIDRCooldown = 2 * time.Second
	// Software encoders restart to emit a keyframe; if a restart cannot stop the
	// PLI storm, more restarts only deepen the freeze. Only one restart per
	// window is allowed before the stream waits for its periodic GOP instead.
	rtcpSoftwareKeyframeRestartCooldown = 20 * time.Second
)

func (s *liveSession) requestKeyframe() {
	if !s.videoFrameSent.Load() {
		if s.agent != nil {
			s.agent.log.Debug(
				"remote requested video keyframe before first frame",
				"codec", s.currentVideoCodec(),
			)
		}
		return
	}
	if !s.encoderSettled() {
		// The fresh encoder run is still delivering its first keyframe; a
		// ForceIDR or restart now would only emit another keyframe burst. Check
		// settle BEFORE consuming rate-limit tokens so a real PLI right after
		// settle completes is not suppressed.
		return
	}
	nowTime := time.Now()
	nativeActive, nativeTriggered, nativeErr := s.nativeCtrl.tryForceIDRRateLimited(nowTime, rtcpNativeForceIDRCooldown)
	if nativeActive {
		if nativeTriggered && s.agent != nil {
			s.agent.log.Debug(
				"native video encoder ForceIDR triggered by PLI",
				"codec", s.currentVideoCodec(),
			)
		} else if nativeErr != nil && s.agent != nil {
			s.agent.log.Debug(
				"native video encoder ForceIDR failed",
				"codec", s.currentVideoCodec(),
				"err", nativeErr,
			)
		}
	}
	now := nowTime.UnixNano()
	last := s.lastKeyframeRequest.Load()
	if now-last < int64(time.Second) || !s.lastKeyframeRequest.CompareAndSwap(last, now) {
		return
	}
	stormThreshold := rtcpPLIStormThreshold
	if nativeActive && nativeErr == nil {
		stormThreshold = rtcpNativePLIStormThreshold
	}
	s.pliMu.Lock()
	if s.pliWindowStart.IsZero() || nowTime.Sub(s.pliWindowStart) > rtcpPLIStormWindow {
		s.pliWindowStart = nowTime
		s.pliBurstCount = 1
	} else {
		s.pliBurstCount++
	}
	burstCount := s.pliBurstCount
	shouldRecover := burstCount >= stormThreshold &&
		(s.lastPLIRecovery.IsZero() || nowTime.Sub(s.lastPLIRecovery) >= rtcpPLIStormRecoveryBackoff)
	stormCount := 0
	skipSoftwareRestart := false
	sinceSoftwareRestart := time.Duration(0)
	if shouldRecover {
		s.pliBurstCount = 0
		s.pliWindowStart = time.Time{}
		s.lastPLIRecovery = nowTime
		if s.lastPLIStormAt.IsZero() || nowTime.Sub(s.lastPLIStormAt) > rtcpPLIStormStepDownWindow {
			s.pliStormCount = 1
		} else {
			s.pliStormCount++
		}
		s.lastPLIStormAt = nowTime
		stormCount = s.pliStormCount
		if !nativeActive {
			// A software encoder can only emit a keyframe by restarting, and each
			// restart discards the reference frames the controller needs. When that
			// restart keeps provoking the next storm (field logs: loss 0% yet a
			// restart every ~20s on AV1), stop restarting: the controller's next
			// PLI is then served by the periodic GOP instead of tearing the stream
			// down forever, which is what produced a permanent 0 fps. The bitrate
			// step-down below still applies: lowering the keyframe burst is the
			// remedy that actually ends the loop.
			if !s.lastSoftwareKeyframeAt.IsZero() && nowTime.Sub(s.lastSoftwareKeyframeAt) < rtcpSoftwareKeyframeRestartCooldown {
				skipSoftwareRestart = true
				sinceSoftwareRestart = nowTime.Sub(s.lastSoftwareKeyframeAt)
			} else {
				s.lastSoftwareKeyframeAt = nowTime
			}
		}
	}
	s.pliMu.Unlock()

	if shouldRecover {
		baseBps := s.currentBaseBitrateBps()
		rawCurrent := s.videoBitrateScale.Load()
		current := int(rawCurrent)
		if current <= 0 {
			current = 100
		}
		effectiveBps := 0
		if baseBps > 0 {
			effectiveBps = scaledVideoBitrate(baseBps, current)
		}
		highBitrate := baseBps > 0 && effectiveBps >= rtcpPLIHighBitrateThresholdBps
		minScale := minVideoBitrateScaleForBase(baseBps)

		s.bitrateMu.Lock()
		recentLoss := !s.lastLossAt.IsZero() &&
			nowTime.Sub(s.lastLossAt) <= rtcpPLILossConfirmWindow &&
			s.lastLossPct >= rtcpPLILossConfirmMinPct
		next := current
		reason := ""
		switch {
		case highBitrate && recentLoss:
			next = max(minScale, current/2)
			reason = "halving high video bitrate scale during sustained PLI storm"
		case stormCount >= rtcpPLIStormStepDownThreshold:
			stepNum := rtcpPLIStormStepNum
			if highBitrate {
				stepNum = rtcpPLIStormHighStepNum
			}
			next = max(minScale, min(current-1, current*stepNum/rtcpPLIStormStepDen))
			reason = "stepping down video bitrate scale after repeated PLI storms"
		}
		if next < current && (baseBps <= 0 || scaledVideoBitrate(baseBps, next) != scaledVideoBitrate(baseBps, current)) &&
			s.videoBitrateScale.CompareAndSwap(rawCurrent, uint32(next)) {
			s.lastBitrateChange.Store(now)
			s.highLossStreak = 0
			s.lowLossStreak = 0
			s.recordCongestionCeilingLocked(current, minScale, nowTime)
			if s.agent != nil {
				s.agent.log.Warn(
					reason,
					"codec", s.currentVideoCodec(),
					"prev_scale", current,
					"next_scale", next,
					"storm_count", stormCount,
					"loss_percent", s.lastLossPct,
					"ceiling", s.bitrateCeilingScale,
				)
			}
		}
		s.bitrateMu.Unlock()

		if skipSoftwareRestart {
			if s.agent != nil {
				s.agent.log.Warn(
					"skipping PLI storm encoder restart: software keyframe restarts keep re-triggering the storm",
					"codec", s.currentVideoCodec(),
					"burst_count", burstCount,
					"storm_count", stormCount,
					"since_last_restart", sinceSoftwareRestart.Round(time.Millisecond),
				)
			}
			return
		}

		if s.agent != nil {
			s.agent.log.Warn(
				"sustained PLI storm received; restarting video encoder for immediate keyframe",
				"codec", s.currentVideoCodec(),
				"burst_count", burstCount,
				"storm_count", stormCount,
			)
		}
		s.requestUrgentVideoReconfigure()
		return
	}
	if s.agent != nil {
		s.agent.log.Debug(
			"remote requested video keyframe",
			"codec", s.currentVideoCodec(),
			"burst_count", burstCount,
		)
	}
}
