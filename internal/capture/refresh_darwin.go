//go:build darwin && cgo

package capture

/*
#cgo LDFLAGS: -framework CoreGraphics
#include <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>

static CGDirectDisplayID deskpeer_refresh_display_id(int displayIndex) {
	CGDirectDisplayID mainID = CGMainDisplayID();
	if (displayIndex == 0) {
		return mainID;
	}
	uint32_t count = 0;
	if (CGGetActiveDisplayList(0, NULL, &count) != kCGErrorSuccess || count == 0) {
		return 0;
	}
	CGDirectDisplayID *ids = (CGDirectDisplayID *)calloc((size_t)count, sizeof(CGDirectDisplayID));
	if (ids == NULL) {
		return 0;
	}
	CGDirectDisplayID found = 0;
	if (CGGetActiveDisplayList(count, ids, &count) == kCGErrorSuccess) {
		int index = 0;
		for (uint32_t i = 0; i < count; i++) {
			if (ids[i] == mainID) {
				continue;
			}
			index++;
			if (index == displayIndex) {
				found = ids[i];
				break;
			}
		}
	}
	free(ids);
	return found;
}

static double deskpeer_display_refresh_rate_hz(int displayIndex) {
	CGDirectDisplayID targetID = deskpeer_refresh_display_id(displayIndex);
	if (targetID == 0) {
		return 0;
	}
	CGDisplayModeRef mode = CGDisplayCopyDisplayMode(targetID);
	if (mode == NULL) {
		return 0;
	}
	double hz = CGDisplayModeGetRefreshRate(mode);
	CGDisplayModeRelease(mode);
	return hz;
}
*/
import "C"

import "math"

func normalizeDarwinRefreshRate(hz float64) int {
	if math.IsNaN(hz) || math.IsInf(hz, 0) || hz <= 0 {
		return 60
	}
	rounded := int(math.Round(hz))
	if rounded <= 0 {
		return 60
	}
	return rounded
}

func displayRefreshRates(count int) []int {
	rates := make([]int, count)
	for i := 0; i < count; i++ {
		rates[i] = normalizeDarwinRefreshRate(float64(C.deskpeer_display_refresh_rate_hz(C.int(i))))
	}
	return rates
}

func displayRefreshRatesForMonitors(monitors []Monitor) []int {
	rates := make([]int, len(monitors))
	for i, mon := range monitors {
		rates[i] = normalizeDarwinRefreshRate(float64(C.deskpeer_display_refresh_rate_hz(C.int(mon.ID))))
	}
	return rates
}
