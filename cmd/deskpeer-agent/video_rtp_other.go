//go:build !windows && !darwin

package main

import (
	"context"
	"errors"
)

func (s *liveSession) rtpVideoLoop(context.Context) error {
	return errors.New("H264 RTP capture is not implemented on this platform")
}
