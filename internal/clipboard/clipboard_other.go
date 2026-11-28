//go:build !windows && !linux && !darwin

package clipboard

type unsupportedBackend struct{}

func newPlatformBackend() Backend { return unsupportedBackend{} }

func (unsupportedBackend) Read() (Kind, []byte, error) { return 0, nil, ErrUnsupported }
func (unsupportedBackend) Write(Kind, []byte) error    { return ErrUnsupported }
