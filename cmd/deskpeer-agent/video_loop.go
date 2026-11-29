package main

import (
	"context"

	"syngnat.top/deskpeer/internal/h264stream"
)

func (s *liveSession) videoLoop(ctx context.Context) {
	s.videoPacketizer = h264stream.NewPacketizer(60)
	if err := s.rtpVideoLoop(ctx); err != nil && ctx.Err() == nil {
		s.agent.log.Warn("H264 RTP stopped; falling back to JPEG DataChannel", "err", err)
		s.videoRTP.Store(false)
		s.sendVideoPolicy()
		s.captureLoop(ctx)
	}
}
