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
		if hasPLI {
			s.requestKeyframe()
		}
		if hasLoss {
			s.adjustVideoBitrate(fractionLost)
		}
	}
}

const (
	rtcpHighLossReportsRequired    = 3
	rtcpSevereLossReportsRequired  = 2
	rtcpLowLossReportsRequired     = 8
	rtcpBitrateDownCooldown        = 8 * time.Second
	rtcpSevereBitrateDownCooldown  = 5 * time.Second
	rtcpBitrateUpCooldown          = 15 * time.Second
	rtcpHighBitrateThresholdBps    = 32_000_000
	rtcpPLIHighBitrateThresholdBps = 24_000_000
	// rtcpEncoderSettleWindow ignores loss reports and PLIs right after each
	// encoder (re)start. Receiver reports lag by ~1 s and describe the previous
	// process; the controller also PLIs while it waits for the first keyframe.
	// Field logs showed every session declaring a "PLI storm" 2.3–2.9 s after
	// the encoder started, restarting it and halving the bitrate.
	rtcpEncoderSettleWindow = 3 * time.Second
)

// encoderSettled reports whether the current encoder run produced its first
// frame at least rtcpEncoderSettleWindow ago.
func (s *liveSession) encoderSettled() bool {
	if !s.videoFrameSent.Load() {
		return false
	}
	firstFrameAt := s.videoFrameAt.Load()
	return firstFrameAt != 0 && time.Since(time.Unix(0, firstFrameAt)) >= rtcpEncoderSettleWindow
}

func (s *liveSession) currentEffectiveBitrateBps() int {
	if s == nil {
		return 0
	}
	settings := s.videoSettings.Load()
	if settings == nil {
		return 0
	}
	scale := int(s.videoBitrateScale.Load())
	if scale <= 0 {
		scale = 100
	}
	relay := s.relayTransport.Load()
	relayCapKbps := int(s.relayMaxBitrateKbps.Load())
	fps := effectiveVideoFPSWithRelayCap(s.currentVideoCodec(), settings.FPS, settings.Width, settings.Height, relay, s.currentRefreshRate(), relayCapKbps)
	return effectiveVideoBitrateForFPSWithRelayCap(
		settings.Width,
		settings.Height,
		fps,
		relay,
		s.fileTransferActive(),
		scale,
		settings.MaxBitrateKbps,
		relayCapKbps,
	)
}

func (s *liveSession) adjustVideoBitrate(fractionLost uint8) {
	if !s.encoderSettled() {
		return
	}
	loss := int(fractionLost) * 100 / 256
	highBitrate := s.currentEffectiveBitrateBps() > rtcpHighBitrateThresholdBps

	s.bitrateMu.Lock()
	defer s.bitrateMu.Unlock()

	current := int(s.videoBitrateScale.Load())
	if current <= 0 {
		current = 100
	}
	next := nextVideoBitrateScale(current, fractionLost)
	if next < current && highBitrate {
		next = min(next, max(minVideoBitrateScale, current/2))
	}
	if next == current {
		s.highLossStreak = 0
		s.lowLossStreak = 0
		return
	}

	var cooldown time.Duration
	if next < current {
		s.highLossStreak++
		s.lowLossStreak = 0
		required := rtcpHighLossReportsRequired
		cooldown = rtcpBitrateDownCooldown
		if loss >= 25 || highBitrate {
			required = rtcpSevereLossReportsRequired
			cooldown = rtcpSevereBitrateDownCooldown
		}
		if s.highLossStreak < required {
			return
		}
	} else {
		s.lowLossStreak++
		s.highLossStreak = 0
		if s.lowLossStreak < rtcpLowLossReportsRequired {
			return
		}
		cooldown = rtcpBitrateUpCooldown
	}

	now := time.Now().UnixNano()
	last := s.lastBitrateChange.Load()
	if last != 0 && now-last < int64(cooldown) {
		return
	}
	if !s.lastBitrateChange.CompareAndSwap(last, now) {
		return
	}
	s.highLossStreak = 0
	s.lowLossStreak = 0
	if s.videoBitrateScale.CompareAndSwap(uint32(current), uint32(next)) {
		if s.agent != nil {
			s.agent.log.Info("adaptive video bitrate", "fraction_lost", fractionLost, "loss_percent", loss, "scale", next)
		}
		s.requestVideoReconfigure()
	}
}

// nextVideoBitrateScale is a multiplicative-decrease / multiplicative-increase
// step (like libwebrtc's loss-based controller): loss >= 10% cuts the scale
// proportionally to the loss but never more than half per step; clean links
// (<= 2% loss) grow by 25%. The old fixed -35/-20 point steps were relative to
// the user cap and drove sessions to the 2% floor within ~12 s, then took
// minutes (+20 per 60 s) to recover — the persistent blur users saw.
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
	case loss <= 2:
		return min(100, current*5/4+5)
	default:
		return current
	}
}

const (
	rtcpPLIStormWindow          = 6 * time.Second
	rtcpPLIStormThreshold       = 3
	rtcpPLIStormRecoveryBackoff = 8 * time.Second
)

func (s *liveSession) requestKeyframe() {
	nowTime := time.Now()
	now := nowTime.UnixNano()
	last := s.lastKeyframeRequest.Load()
	if now-last < int64(time.Second) || !s.lastKeyframeRequest.CompareAndSwap(last, now) {
		return
	}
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
		// restart now would only emit another keyframe burst.
		return
	}
	s.pliMu.Lock()
	if s.pliWindowStart.IsZero() || nowTime.Sub(s.pliWindowStart) > rtcpPLIStormWindow {
		s.pliWindowStart = nowTime
		s.pliBurstCount = 1
	} else {
		s.pliBurstCount++
	}
	burstCount := s.pliBurstCount
	shouldRecover := burstCount >= rtcpPLIStormThreshold &&
		(s.lastPLIRecovery.IsZero() || nowTime.Sub(s.lastPLIRecovery) >= rtcpPLIStormRecoveryBackoff)
	if shouldRecover {
		s.pliBurstCount = 0
		s.pliWindowStart = time.Time{}
		s.lastPLIRecovery = nowTime
	}
	s.pliMu.Unlock()

	if shouldRecover {
		if s.currentEffectiveBitrateBps() > rtcpPLIHighBitrateThresholdBps {
			s.bitrateMu.Lock()
			current := int(s.videoBitrateScale.Load())
			if current <= 0 {
				current = 100
			}
			next := max(minVideoBitrateScale, current/2)
			if next < current && s.videoBitrateScale.CompareAndSwap(uint32(current), uint32(next)) {
				s.lastBitrateChange.Store(now)
				s.highLossStreak = 0
				s.lowLossStreak = 0
				if s.agent != nil {
					s.agent.log.Warn(
						"halving high video bitrate scale during sustained PLI storm",
						"codec", s.currentVideoCodec(),
						"prev_scale", current,
						"next_scale", next,
					)
				}
			}
			s.bitrateMu.Unlock()
		}
		if s.agent != nil {
			s.agent.log.Warn(
				"sustained PLI storm received; restarting video encoder for immediate keyframe",
				"codec", s.currentVideoCodec(),
				"burst_count", burstCount,
			)
		}
		s.requestVideoReconfigure()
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
