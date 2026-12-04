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
	rtcpLowLossReportsRequired     = 12
	rtcpBitrateDownCooldown        = 12 * time.Second
	rtcpSevereBitrateDownCooldown  = 5 * time.Second
	rtcpBitrateUpCooldown          = 60 * time.Second
	rtcpHighBitrateThresholdBps    = 32_000_000
	rtcpPLIHighBitrateThresholdBps = 24_000_000
)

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
	fps := effectiveVideoFPS(s.currentVideoCodec(), settings.FPS, settings.Width, settings.Height, relay)
	return effectiveVideoBitrateForFPS(
		settings.Width,
		settings.Height,
		fps,
		relay,
		s.fileTransferActive(),
		scale,
		settings.MaxBitrateKbps,
	)
}

func (s *liveSession) adjustVideoBitrate(fractionLost uint8) {
	if !s.videoFrameSent.Load() {
		return
	}
	firstFrameAt := s.videoFrameAt.Load()
	if firstFrameAt == 0 || time.Since(time.Unix(0, firstFrameAt)) < 5*time.Second {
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

func nextVideoBitrateScale(current int, fractionLost uint8) int {
	if current <= 0 {
		current = 100
	}
	loss := int(fractionLost) * 100 / 256
	switch {
	case loss >= 25:
		return max(minVideoBitrateScale, current-35)
	case loss >= 15:
		return max(minVideoBitrateScale, current-20)
	case loss <= 1:
		return min(100, current+20)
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
