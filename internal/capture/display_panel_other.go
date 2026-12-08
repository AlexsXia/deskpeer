//go:build !darwin

package capture

func displayPanelInfoAtPoint(_, _ float64) DisplayPanelInfo {
	return DisplayPanelInfo{}
}
