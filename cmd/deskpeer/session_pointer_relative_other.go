//go:build !windows && !darwin

package main

type stubRelativeMouseLock struct{}

func newPlatformRelativeMouseLock() relativeMouseLock { return &stubRelativeMouseLock{} }

func (s *stubRelativeMouseLock) Start(uintptr, func(float64, float64), func()) error {
	return ErrRelativeMouseUnavailable
}

func (s *stubRelativeMouseLock) Stop() {}
