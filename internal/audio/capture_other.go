//go:build !windows && !linux && !darwin

package audio

type unsupportedCapture struct{}
type unsupportedPlayer struct{}

func newPlatformCapture() Capture { return unsupportedCapture{} }
func newPlatformPlayer() Player   { return unsupportedPlayer{} }

func (unsupportedCapture) Run(<-chan struct{}, Source, func(PCM) error) error { return ErrUnsupported }
func (unsupportedPlayer) Write(PCM) error                                     { return ErrUnsupported }
func (unsupportedPlayer) SetMuted(bool)                                       {}
func (unsupportedPlayer) Close() error                                        { return nil }
func (unsupportedPlayer) Err() error                                          { return ErrUnsupported }
