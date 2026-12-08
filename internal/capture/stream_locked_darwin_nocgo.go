//go:build darwin && !cgo

package capture

import (
	"context"
	"errors"
)

// LockedDisplayStream is unavailable without CGO.
type LockedDisplayStream struct {
	Width  int
	Height int
}

// StartLockedDisplayStream reports that lock-screen capture requires CGO.
func StartLockedDisplayStream(ctx context.Context, displayIndex, width, height, fps int) (*LockedDisplayStream, error) {
	return nil, errors.New("locked-screen capture requires CGO")
}

// StartLockedDisplayStreamBGRA reports that lock-screen capture requires CGO.
func StartLockedDisplayStreamBGRA(ctx context.Context, displayIndex, width, height, fps int) (*LockedDisplayStream, error) {
	return nil, errors.New("locked-screen capture requires CGO")
}

// ReadFrame always returns an error when CGO is disabled.
func (s *LockedDisplayStream) ReadFrame(buf []byte, timeoutMs int) (bool, error) {
	return false, errors.New("locked-screen capture requires CGO")
}

// FrameSize returns zero when CGO is disabled.
func (s *LockedDisplayStream) FrameSize() int {
	return 0
}

// Close is a no-op when CGO is disabled.
func (s *LockedDisplayStream) Close() error {
	return nil
}
