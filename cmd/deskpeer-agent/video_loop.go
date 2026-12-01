package main

import (
	"context"
	"errors"
)

func (s *liveSession) videoLoop(ctx context.Context) {
	for {
		codec := s.currentVideoCodec()
		if !s.videoRTP.Load() || codec == "" {
			s.reportVideoFailure(errors.New("RTP video is not configured"))
			return
		}
		err := s.rtpVideoLoop(ctx, codec)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errVideoReconfigure) {
			continue
		}
		if err != nil {
			s.agent.log.Warn("RTP video stopped", "codec", codec, "err", err)
		}
		if !s.fallbackVideoFrom(codec, errorText(err), "") {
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
