//go:build !windows && !darwin && !linux

package main

import (
	"context"
	"errors"

	"syngnat.top/deskpeer/internal/protocol"
)

func (s *liveSession) rtpVideoLoop(context.Context, protocol.VideoCodec) error {
	return errors.New("RTP video capture is not implemented on this platform")
}
