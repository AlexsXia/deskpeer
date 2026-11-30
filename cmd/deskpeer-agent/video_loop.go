package main

import (
	"context"
	"errors"
)

func (s *liveSession) videoLoop(ctx context.Context) {
	for {
		codec := s.currentVideoCodec()
		if !s.videoRTP.Load() || codec == "" {
			s.captureLoop(ctx)
			return
		}
		err := s.rtpVideoLoop(ctx, codec)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errVideoReconfigure) {
			continue
		}
		if errors.Is(err, errVideoFallbackRequested) {
			if s.videoRTP.Load() {
				continue
			}
			s.captureLoop(ctx)
			return
		}
		if err != nil {
			s.agent.log.Warn("RTP video stopped", "codec", codec, "err", err)
		}
		if !s.fallbackVideo(errorText(err), "") {
			s.captureLoop(ctx)
			return
		}
	}
}

func errorText(err error) string {
	if err == nil {
		return "RTP encoder stopped"
	}
	return err.Error()
}
