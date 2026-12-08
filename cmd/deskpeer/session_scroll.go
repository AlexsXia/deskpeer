package main

import (
	"math"
	"time"
)

const (
	scrollCoalesceInterval        = 8 * time.Millisecond
	scrollCoalesceIntervalHighFPS = 4 * time.Millisecond
	maxScrollDelta                = 1200 // 10 Win32 wheel detents max per event
	preciseScrollScale            = 1.2  // 120 WHEEL_DELTA per ~100 DIPs (~3 lines)
	windowsWheelScale             = 120.0 / 99.0
	linuxWheelScale               = 120.0 / 50.0
	darwinWheelScale              = 1.2
	darwinMinWheelDelta           = 40 // 1-line minimum floor for slow macOS ticks
)

func scrollCoalesceCadence(targetFPS int) time.Duration {
	if targetFPS >= 90 {
		return scrollCoalesceIntervalHighFPS
	}
	return scrollCoalesceInterval
}

func clampScrollDelta(delta int32) int32 {
	if delta > maxScrollDelta {
		return maxScrollDelta
	}
	if delta < -maxScrollDelta {
		return -maxScrollDelta
	}
	return delta
}

func scaleRatchetedAxis(goos string, raw float64) int32 {
	if raw == 0 {
		return 0
	}
	var scaled float64
	switch goos {
	case "windows":
		scaled = raw * windowsWheelScale
	case "linux":
		scaled = raw * linuxWheelScale
	default:
		scaled = raw * darwinWheelScale
	}
	delta := int32(math.Round(scaled))
	if goos == "darwin" || (goos != "windows" && goos != "linux") {
		if delta > 0 && delta < darwinMinWheelDelta {
			delta = darwinMinWheelDelta
		} else if delta < 0 && delta > -darwinMinWheelDelta {
			delta = -darwinMinWheelDelta
		}
	}
	if delta == 0 {
		if raw > 0 {
			return 120
		}
		return -120
	}
	return clampScrollDelta(delta)
}

// scaleInputScrollDelta converts MyGo InputScroll DIP deltas (positive DY = down,
// positive DX = right) into canonical Win32 WHEEL_DELTA wire units (positive Delta = up,
// positive DeltaX = right; 120 = 1 detent / ~3 lines).
func scaleInputScrollDelta(goos string, precise bool, dx, dy, remX, remY float64) (deltaX, deltaY int32, nextRemX, nextRemY float64) {
	if precise {
		nextRemY = remY + (-dy)*preciseScrollScale
		nextRemX = remX + dx*preciseScrollScale
		deltaY = int32(math.Trunc(nextRemY))
		deltaX = int32(math.Trunc(nextRemX))
		nextRemY -= float64(deltaY)
		nextRemX -= float64(deltaX)
		return clampScrollDelta(deltaX), clampScrollDelta(deltaY), nextRemX, nextRemY
	}
	deltaY = scaleRatchetedAxis(goos, -dy)
	deltaX = scaleRatchetedAxis(goos, dx)
	return deltaX, deltaY, 0, 0
}
