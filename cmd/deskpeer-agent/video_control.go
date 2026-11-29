package main

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/session"
)

var errVideoFallbackRequested = errors.New("video fallback requested")

func (s *liveSession) requestVideoReconfigure() {
	if s.videoChanged == nil {
		return
	}
	select {
	case s.videoChanged <- struct{}{}:
	default:
	}
}

func (s *liveSession) requestVideoFallback() {
	s.videoRTP.Store(false)
	s.sendVideoPolicy()
	s.videoFallbackOnce.Do(func() {
		if s.videoFallback != nil {
			close(s.videoFallback)
		}
	})
}

func (s *liveSession) fileTransferActive() bool {
	return s.incomingFileActive.Load() || s.outgoingFileActive.Load()
}

func (s *liveSession) setIncomingFileActive(active bool) {
	s.setFileActiveFlag(&s.incomingFileActive, active)
}

func (s *liveSession) setOutgoingFileActive(active bool) {
	s.setFileActiveFlag(&s.outgoingFileActive, active)
}

func (s *liveSession) setFileActiveFlag(flag *atomic.Bool, active bool) {
	if flag.Swap(active) == active {
		return
	}
	s.requestVideoReconfigure()
	s.sendVideoPolicy()
}

func (s *liveSession) detectRelayTransport(peer *session.Peer) {
	if peer == nil {
		return
	}
	for attempt := 0; attempt < 10; attempt++ {
		pair, err := peer.SelectedCandidatePair()
		if err == nil && pair != nil && pair.Local != nil && pair.Remote != nil {
			relay := pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay
			changed := s.relayTransport.Swap(relay) != relay
			s.agent.log.Info("selected transport", "relay", relay)
			if changed {
				s.requestVideoReconfigure()
				s.sendVideoPolicy()
			}
			return
		}
		delay := time.Duration(50*(attempt+1)) * time.Millisecond
		if delay > 300*time.Millisecond {
			delay = 300 * time.Millisecond
		}
		time.Sleep(delay)
	}
	s.agent.log.Warn("could not determine selected transport")
}
