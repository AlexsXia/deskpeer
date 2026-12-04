//go:build linux

package input

func (i *linuxInjector) PerformSystemAction(action string) error {
	return injectSystemActionSequence(i.Inject, "linux", action)
}

func (i *waylandInjector) PerformSystemAction(action string) error {
	return injectSystemActionSequence(i.Inject, "linux", action)
}
