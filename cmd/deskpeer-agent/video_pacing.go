package main

import (
	"context"
	"time"

	"github.com/pion/rtp"
)

// RTP pacing.
//
// The previous plan squeezed every frame into at most min(frameInterval/2,
// 10ms). A 1080p keyframe (150–300 KB) therefore left the host at 120–240 Mbps
// instantaneous rate, overflowing home-router / ISP shaper / TURN relay
// queues. The lost keyframe packets produced RTP gaps, the controller waited
// for the next keyframe (up to 2 s of frozen video) and sent PLIs, the agent
// counted a "PLI storm", restarted the encoder (another keyframe burst) and
// halved the bitrate — the FPS collapse and blur users reported.
//
// Frames are now sent at a multiple of the encoder target bitrate: 2x on P2P
// (ordinary frames finish inside one frame interval while keyframes spread
// over <= 4 intervals) and 1.2x on TURN relay (so a 2.8 Mbps stream paces at
// 3.36 Mbps video / ~3.7 Mbps wire, never overflowing a 4 Mbps TURN server
// even on keyframes).
const (
	// rtpPacingFactor: P2P frames drain at 2x the encoder target. An offline
	// sweep against drop-tail bottlenecks (20M/50ms, 30M/20ms, 14M/80ms) for a
	// 1080p60 12 Mbps stream lost 0 keyframe packets at 2x versus 42–57% with
	// the old 10 ms burst; 2.5x still overflowed the 20 Mbps/50 ms uplink.
	rtpPacingFactorNum = 2
	rtpPacingFactorDen = 1
	// rtpRelayPacingFactor: TURN relay drains at 1.1x target so even the
	// 3.2 Mbps relay ceiling stays under 4.0 Mbps on the wire (including
	// ~8–10% RTP/SRTP/TURN/UDP/IP overhead) during keyframe bursts.
	rtpRelayPacingFactorNum = 11
	rtpRelayPacingFactorDen = 10
	// rtpMinPacingBps keeps very low P2P targets from stretching small frames.
	rtpMinPacingBps = 6_000_000
	// rtpRelayMinPacingBps avoids bursting above a 4 Mbps TURN server when
	// targetBps is low (e.g. 2.8 Mbps default or file-transfer 1.8 Mbps).
	rtpRelayMinPacingBps = 2_000_000
	// rtpMinFrameSendWindowCap / rtpMaxFrameSendWindowCap bound how long a
	// single P2P (key)frame may be spread: about four frame intervals.
	rtpMinFrameSendWindowCap = 90 * time.Millisecond
	rtpMaxFrameSendWindowCap = 150 * time.Millisecond
	// rtpRelayFrameSendWindowCap gives TURN keyframes enough room to drain
	// cleanly at 1.1x target (e.g. 133 KB @ 3.52 Mbps = 302 ms).
	rtpRelayFrameSendWindowCap = 350 * time.Millisecond
	// rtpPacingBurstPackets are sent back to back before pacing starts.
	rtpPacingBurstPackets = 4
	// rtpPacingMinSleep avoids sub-millisecond sleeps that the OS rounds up.
	rtpPacingMinSleep = time.Millisecond
)

func isTightRelayPacing(targetBps int, relay bool) bool {
	return relay && targetBps <= 6_000_000
}

func rtpPacingRateBps(targetBps int, relay bool) int {
	if isTightRelayPacing(targetBps, relay) {
		return max(rtpRelayMinPacingBps, targetBps*rtpRelayPacingFactorNum/rtpRelayPacingFactorDen)
	}
	return max(rtpMinPacingBps, targetBps*rtpPacingFactorNum/rtpPacingFactorDen)
}

func rtpFrameSendWindowCap(fps int, relay bool) time.Duration {
	if relay {
		return rtpRelayFrameSendWindowCap
	}
	if fps <= 0 {
		fps = 60
	}
	return min(rtpMaxFrameSendWindowCap, max(rtpMinFrameSendWindowCap, 4*time.Second/time.Duration(fps)))
}

// rtpFrameSendWindow is the time budget for sending one encoded frame.
func rtpFrameSendWindow(frameBytes, targetBps, fps int, relay bool) time.Duration {
	if frameBytes <= 0 {
		return 0
	}
	tightRelay := isTightRelayPacing(targetBps, relay)
	rate := rtpPacingRateBps(targetBps, relay)
	window := time.Duration(int64(frameBytes) * 8 * int64(time.Second) / int64(rate))
	return min(window, rtpFrameSendWindowCap(fps, tightRelay))
}

// rtpFrameSendOffsets returns, for every packet of a frame, the offset from
// the start of the frame at which it may be written. Offsets are proportional
// to the bytes sent before the packet so the frame drains at a steady rate.
func rtpFrameSendOffsets(sizes []int, targetBps, fps int, relay bool) []time.Duration {
	offsets := make([]time.Duration, len(sizes))
	if len(sizes) <= rtpPacingBurstPackets {
		return offsets
	}
	total := 0
	for _, size := range sizes {
		total += size
	}
	window := rtpFrameSendWindow(total, targetBps, fps, relay)
	if window <= 0 || total <= 0 {
		return offsets
	}
	sent := 0
	for i, size := range sizes {
		if i >= rtpPacingBurstPackets {
			offsets[i] = time.Duration(int64(window) * int64(sent) / int64(total))
		}
		sent += size
	}
	return offsets
}

func rtpPacketSizes(packets []*rtp.Packet) []int {
	sizes := make([]int, len(packets))
	for i, packet := range packets {
		if packet == nil {
			continue
		}
		sizes[i] = packet.MarshalSize()
	}
	return sizes
}

// writePacedRTP writes one frame's packets following rtpFrameSendOffsets.
func writePacedRTP(ctx context.Context, packets []*rtp.Packet, targetBps, fps int, relay bool, write func(*rtp.Packet) error) error {
	offsets := rtpFrameSendOffsets(rtpPacketSizes(packets), targetBps, fps, relay)
	start := time.Now()
	for i, packet := range packets {
		if wait := time.Until(start.Add(offsets[i])); wait >= rtpPacingMinSleep {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err := write(packet); err != nil {
			return err
		}
	}
	return nil
}
