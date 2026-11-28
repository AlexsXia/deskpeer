//go:build darwin && !cgo

package input

type darwinNoCGOInjector struct{}

func newPlatformInjector() Injector { return darwinNoCGOInjector{} }

func (darwinNoCGOInjector) Inject(Event) error { return ErrUnsupported }
