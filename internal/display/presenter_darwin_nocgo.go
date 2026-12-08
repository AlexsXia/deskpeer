//go:build darwin && !cgo

package display

func newPlatformPresenter() VideoPresenter {
	return NewFallbackPresenter()
}
