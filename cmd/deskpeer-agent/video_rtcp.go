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
	rtcpHighLossReportsRequired = 5
	rtcpLowLossReportsRequired  = 12
	rtcpBitrateDownCooldown     = 30 * time.Second
	rtcpBitrateUpCooldown       = 60 * time.Second
)

func (s *liveSession) adjustVideoBitrate(fractionLost uint8) {
	if !s.videoFrameSent.Load() {
		return
	}
	firstFrameAt := s.videoFrameAt.Load()
	if firstFrameAt == 0 || time.Since(time.Unix(0, firstFrameAt)) < 5*time.Second {
		return
	}
	loss := int(fractionLost) * 100 / 256

	s.bitrateMu.Lock()
	defer s.bitrateMu.Unlock()

	current := int(s.videoBitrateScale.Load())
	if current <= 0 {
		current = 100
	}
	next := nextVideoBitrateScale(current, fractionLost)
	if next == current {
		s.highLossStreak = 0
		s.lowLossStreak = 0
		return
	}

	var cooldown time.Duration
	if next < current {
		s.highLossStreak++
		s.lowLossStreak = 0
		if s.highLossStreak < rtcpHighLossReportsRequired {
			return
		}
		cooldown = rtcpBitrateDownCooldown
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
	case loss >= 15:
		return max(40, current-20)
	case loss <= 1:
		return min(100, current+20)
	default:
		return current
	}
}

func (s *liveSession) requestKeyframe() {
	now := time.Now().UnixNano()
	last := s.lastKeyframeRequest.Load()
	if now-last < int64(time.Second) || !s.lastKeyframeRequest.CompareAndSwap(last, now) {
		return
	}
	if s.agent != nil {
		s.agent.log.Debug(
			"remote requested video keyframe; waiting for the 1-second keyframe interval",
			"codec", s.currentVideoCodec(),
			"first_frame_sent", s.videoFrameSent.Load(),
		)
	}
}
