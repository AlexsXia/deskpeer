package capture

// DisplayPanelInfo describes the logical, backing-framebuffer, and native
// physical panel dimensions of the local display hosting a window.
// On macOS scaled HiDPI modes (for example, "UI Looks like 2048x1152" on a
// native 2560x1440 panel), BackingW/BackingH (4096x2304) exceeds NativeW/NativeH
// (2560x1440), so WindowServer continuously downscales the backing buffer onto
// the physical panel.
type DisplayPanelInfo struct {
	LogicalW int
	LogicalH int
	BackingW int
	BackingH int
	NativeW  int
	NativeH  int
}

// VirtualDownscaleRatio returns NativeW/BackingW (in (0, 1)) when the OS renders
// into a virtual HiDPI backing framebuffer larger than the physical LCD panel,
// and 1.0 otherwise.
func (d DisplayPanelInfo) VirtualDownscaleRatio() float64 {
	if d.NativeW <= 0 || d.NativeH <= 0 || d.BackingW <= 0 || d.BackingH <= 0 {
		return 1.0
	}
	if d.BackingW <= d.NativeW && d.BackingH <= d.NativeH {
		return 1.0
	}
	rx := float64(d.NativeW) / float64(d.BackingW)
	ry := float64(d.NativeH) / float64(d.BackingH)
	if ry < rx {
		rx = ry
	}
	if rx <= 0 || rx >= 0.99 {
		return 1.0
	}
	return rx
}

// IsVirtuallyDownscaled reports whether the display's backing framebuffer is
// noticeably larger than the physical LCD panel and therefore downscaled by the
// OS compositor before scanout.
func (d DisplayPanelInfo) IsVirtuallyDownscaled() bool {
	return d.VirtualDownscaleRatio() < 0.99
}

// DisplayPanelInfoAtPoint returns the physical panel and backing resolution of
// the display containing the logical point (x, y). Non-darwin platforms return
// the zero value (no virtual HiDPI downscaling).
func DisplayPanelInfoAtPoint(x, y float64) DisplayPanelInfo {
	return displayPanelInfoAtPoint(x, y)
}
