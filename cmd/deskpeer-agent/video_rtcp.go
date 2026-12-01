package main

import (
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

func (s *liveSession) readVideoRTCP(sender *webrtc.RTPSender) {
	if sender == nil {
		return
	}
	buffer := make([]byte, 8192)
	for {
		n, _, err := sender.Read(buffer)
		if err != nil {
			return
		}
		packets, err := rtcp.Unmarshal(buffer[:n])
		if err != nil {
			continue
		}
		var lossTotal, lossCount int
		for _, packet := range packets {
			switch report := packet.(type) {
			case *rtcp.ReceiverReport:
				for _, reception := range report.Reports {
					lossTotal += int(reception.FractionLost)
					lossCount++
				}
			case *rtcp.PictureLossIndication:
				s.requestKeyframe()
			}
		}
		if lossCount > 0 {
			s.adjustVideoBitrate(uint8(lossTotal / lossCount))
		}
	}
}

const (
	rtcpHighLossReportsRequired = 3
	rtcpLowLossReportsRequired  = 6
	rtcpBitrateDownCooldown     = 15 * time.Second
	rtcpBitrateUpCooldown       = 30 * time.Second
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
	case loss >= 10:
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
