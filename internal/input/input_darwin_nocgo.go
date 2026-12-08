//go:build darwin && !cgo

package input

type darwinNoCGOInjector struct{}

func newPlatformInjector() Injector { return darwinNoCGOInjector{} }

func (darwinNoCGOInjector) Inject(Event) error { return ErrUnsupported }

func (darwinNoCGOInjector) InjectRelativeMouse(float64, float64) error { return ErrUnsupported }
