//go:build !windows && !darwin

package display

func newPlatformPresenter() VideoPresenter {
	return NewFallbackPresenter()
}
