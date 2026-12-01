package capture

import (
	"errors"
	"image"
)

// VirtualBounds returns the union of all monitor rectangles. It is the
// coordinate space used by absolute pointer APIs such as Windows SendInput.
func VirtualBounds(monitors []Monitor) image.Rectangle {
	if len(monitors) == 0 {
		return image.Rectangle{}
	}
	bounds := monitors[0].Bounds
	for _, monitor := range monitors[1:] {
		bounds = bounds.Union(monitor.Bounds)
	}
	return bounds
}

// MapMonitorPoint converts a point normalized inside one selected monitor into
// the normalized coordinate space of the whole virtual desktop.
func MapMonitorPoint(monitors []Monitor, monitorID int, x, y float64) (float64, float64, error) {
	monitor, err := SelectMonitor(monitors, monitorID)
	if err != nil {
		return 0, 0, err
	}
	virtual := VirtualBounds(monitors)
	if virtual.Dx() <= 0 || virtual.Dy() <= 0 {
		return 0, 0, errors.New("virtual desktop bounds are invalid")
	}
	if x < 0 {
		x = 0
	} else if x > 1 {
		x = 1
	}
	if y < 0 {
		y = 0
	} else if y > 1 {
		y = 1
	}
	absoluteX := float64(monitor.Bounds.Min.X) + x*float64(monitor.Bounds.Dx())
	absoluteY := float64(monitor.Bounds.Min.Y) + y*float64(monitor.Bounds.Dy())
	if maxX := float64(monitor.Bounds.Max.X - 1); monitor.Bounds.Dx() > 0 && absoluteX > maxX {
		absoluteX = maxX
	}
	if maxY := float64(monitor.Bounds.Max.Y - 1); monitor.Bounds.Dy() > 0 && absoluteY > maxY {
		absoluteY = maxY
	}
	return (absoluteX - float64(virtual.Min.X)) / float64(virtual.Dx()),
		(absoluteY - float64(virtual.Min.Y)) / float64(virtual.Dy()), nil
}
