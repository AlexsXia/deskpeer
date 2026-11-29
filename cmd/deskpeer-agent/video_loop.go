package main

import (
	"context"
	"errors"

	"syngnat.top/deskpeer/internal/h264stream"
)

func (s *liveSession) videoLoop(ctx context.Context) {
	s.videoPacketizer = h264stream.NewPacketizer(60)
	err := s.rtpVideoLoop(ctx)
	if err != nil && ctx.Err() == nil {
		if !errors.Is(err, errVideoFallbackRequested) {
			s.agent.log.Warn("H264 RTP stopped; falling back to JPEG DataChannel", "err", err)
		}
		s.videoRTP.Store(false)
		s.sendVideoPolicy()
		s.captureLoop(ctx)
	}
}
