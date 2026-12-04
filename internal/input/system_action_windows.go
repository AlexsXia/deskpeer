//go:build windows

package input

func (w *windowsInjector) PerformSystemAction(action string) error {
	return injectSystemActionSequence(w.Inject, "windows", action)
}
