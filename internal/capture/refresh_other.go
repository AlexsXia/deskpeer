//go:build !windows && !(darwin && cgo)

package capture

func displayRefreshRates(count int) []int {
	if count <= 0 {
		return nil
	}
	// Return 0 (unknown) rather than fabricating 60 Hz so Linux high-refresh
	// monitors can use 90/120 fps without false 60 Hz clamping.
	return make([]int, count)
}

func displayRefreshRatesForMonitors(monitors []Monitor) []int {
	return displayRefreshRates(len(monitors))
}
