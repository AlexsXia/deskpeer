//go:build !windows && !(darwin && cgo)

package capture

func displayRefreshRates(count int) []int {
	rates := make([]int, count)
	for index := range rates {
		rates[index] = 60
	}
	return rates
}

func displayRefreshRatesForMonitors(monitors []Monitor) []int {
	return displayRefreshRates(len(monitors))
}
