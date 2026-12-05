//go:build darwin && cgo

package capture

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreVideo
#include <CoreGraphics/CoreGraphics.h>
#include <CoreVideo/CoreVideo.h>
#include <stdlib.h>

// Built-in (ProMotion) panels report 0 from CGDisplayModeGetRefreshRate; the
// display link's nominal period still reflects the panel's maximum rate.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
static double deskpeer_displaylink_refresh_hz(CGDirectDisplayID displayID) {
	CVDisplayLinkRef link = NULL;
	if (CVDisplayLinkCreateWithCGDisplay(displayID, &link) != kCVReturnSuccess || link == NULL) {
		return 0;
	}
	CVTime period = CVDisplayLinkGetNominalOutputVideoRefreshPeriod(link);
	CVDisplayLinkRelease(link);
	if ((period.flags & kCVTimeIsIndefinite) != 0 || period.timeValue <= 0 || period.timeScale <= 0) {
		return 0;
	}
	return (double)period.timeScale / (double)period.timeValue;
}
#pragma clang diagnostic pop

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
	if (hz <= 0) {
		hz = deskpeer_displaylink_refresh_hz(targetID);
	}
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
