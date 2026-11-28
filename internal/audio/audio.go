package audio

import "errors"

type Source int

const (
	SourceSystem Source = iota
	SourceMicrophone
)

var ErrUnsupported = errors.New("audio capture is unsupported on this platform")

type Capture interface {
	Run(ctxDone <-chan struct{}, source Source, onPCM func(PCM) error) error
}

type Player interface {
	Write(PCM) error
	SetMuted(bool)
	Close() error
	Err() error
}

func NewCapture() Capture { return newPlatformCapture() }
func NewPlayer() Player   { return newPlatformPlayer() }
