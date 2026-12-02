//go:build !windows && !linux && !(darwin && cgo)

package privacycurtain

func Supported() bool {
	return false
}

func New() Controller {
	return unsupportedCurtain{}
}

type unsupportedCurtain struct{}

func (unsupportedCurtain) Enable(func()) error { return ErrUnsupported }
func (unsupportedCurtain) Disable()            {}
func (unsupportedCurtain) Active() bool        { return false }
func (unsupportedCurtain) Close()              {}
