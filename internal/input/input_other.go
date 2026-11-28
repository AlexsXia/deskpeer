//go:build !windows && !linux && !darwin

package input

type unsupportedInjector struct{}

func newPlatformInjector() Injector { return unsupportedInjector{} }

func (unsupportedInjector) Inject(Event) error { return ErrUnsupported }
