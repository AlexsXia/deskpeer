package main

import (
	"context"
	"errors"
	"time"

	"syngnat.top/deskpeer/internal/protocol"
)

func (s *liveSession) videoLoop(ctx context.Context) {
	var transientSince time.Time
	transientWarned := false
	for {
		codec := s.currentVideoCodec()
		if !s.videoRTP.Load() || codec == "" {
			s.reportVideoFailure(errors.New("RTP video is not configured"))
			return
		}
		framesBefore := s.videoFramesSent.Load()
		err := s.rtpVideoLoop(ctx, codec)
		if ctx.Err() != nil {
			return
		}
		if s.videoFramesSent.Load() > framesBefore {
			transientSince = time.Time{}
			transientWarned = false
		}
		if errors.Is(err, errVideoReconfigure) {
			transientSince = time.Time{}
			transientWarned = false
			continue
		}
		if errors.Is(err, errVideoCaptureTransient) {
			if s.agent != nil {
				s.agent.log.Warn("transient RTP capture interruption; retrying", "codec", codec, "err", err)
			}
			if transientSince.IsZero() {
				transientSince = time.Now()
			}
			if !transientWarned && time.Since(transientSince) >= 3*time.Second {
				transientWarned = true
				s.sendControlError(protocol.ErrorCodeVideo, "Remote desktop is temporarily unavailable (UAC or lock screen). Waiting to resume...")
			}
			timer := time.NewTimer(750 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-s.videoChanged:
				timer.Stop()
				transientSince = time.Time{}
				transientWarned = false
			case <-timer.C:
			}
			continue
		}
		transientSince = time.Time{}
		transientWarned = false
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
