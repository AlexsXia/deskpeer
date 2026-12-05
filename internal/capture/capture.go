package capture

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/kbinani/screenshot"
)

type Monitor struct {
	ID          int
	Name        string
	Bounds      image.Rectangle
	PixelWidth  int
	PixelHeight int
	RefreshRate int
	Primary     bool
}

// CaptureWidth returns the physical backing pixel width when available,
// falling back to the logical display bounds width.
func (m Monitor) CaptureWidth() int {
	if m.PixelWidth > 0 {
		return m.PixelWidth
	}
	return m.Bounds.Dx()
}

// CaptureHeight returns the physical backing pixel height when available,
// falling back to the logical display bounds height.
func (m Monitor) CaptureHeight() int {
	if m.PixelHeight > 0 {
		return m.PixelHeight
	}
	return m.Bounds.Dy()
}

type Frame struct {
	MonitorID  int
	Bounds     image.Rectangle
	Image      image.Image
	CapturedAt time.Time
}

type Backend interface {
	Monitors() []Monitor
	Capture(ctx context.Context, monitorID int) (Frame, error)
}

type backend struct{}

// ErrDXGIAccessLost indicates that Windows DXGI Desktop Duplication lost
// desktop access or output geometry changed, requiring stream reinitialization.
var ErrDXGIAccessLost = errors.New("DXGI desktop duplication access lost")

func New() Backend {
	return &backend{}
}

func (b *backend) Monitors() []Monitor {
	if isWaylandSession() {
		if monitors := fallbackWaylandMonitors(); len(monitors) > 0 {
			return monitors
		}
	}
	count := screenshot.NumActiveDisplays()
	if count <= 0 {
		return fallbackWaylandMonitors()
	}
	monitors := make([]Monitor, 0, count)
	hasPrimary := false
	for i := 0; i < count; i++ {
		bounds := screenshot.GetDisplayBounds(i)
		primary := bounds.Min == (image.Point{})
		if primary {
			hasPrimary = true
		}
		monitors = append(monitors, Monitor{
			ID:      i,
			Name:    "Display " + itoa(i+1),
			Bounds:  bounds,
			Primary: primary,
		})
	}
	if !hasPrimary && len(monitors) > 0 {
		monitors[0].Primary = true
	}
	refreshRates := displayRefreshRatesForMonitors(monitors)
	for i := range monitors {
		monitors[i].RefreshRate = refreshRateAt(refreshRates, i)
		if pw, ph := displayPixelSize(i); pw > 0 && ph > 0 {
			monitors[i].PixelWidth = pw
			monitors[i].PixelHeight = ph
		}
	}
	return monitors
}

func (b *backend) Capture(ctx context.Context, monitorID int) (Frame, error) {
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	monitors := b.Monitors()
	monitor, err := SelectMonitor(monitors, monitorID)
	if err != nil {
		return Frame{}, err
	}
	var waylandErr error
	if isWaylandSession() {
		img, err := captureWayland(ctx, monitor, monitors)
		if err == nil {
			return Frame{
				MonitorID:  monitor.ID,
				Bounds:     monitor.Bounds,
				Image:      img,
				CapturedAt: time.Now(),
			}, nil
		}
		waylandErr = err
	}
	if img, handled, err := capturePlatformDisplay(ctx, monitor); handled {
		if err != nil {
			if waylandErr != nil {
				return Frame{}, fmt.Errorf("wayland capture failed: %v; display capture failed: %w", waylandErr, err)
			}
			return Frame{}, err
		}
		return Frame{
			MonitorID:  monitor.ID,
			Bounds:     monitor.Bounds,
			Image:      img,
			CapturedAt: time.Now(),
		}, nil
	}
	img, err := screenshot.CaptureRect(monitor.Bounds)
	if err != nil {
		if waylandErr != nil {
			return Frame{}, fmt.Errorf("wayland capture failed: %v; x11 capture failed: %w", waylandErr, err)
		}
		return Frame{}, err
	}
	return Frame{
		MonitorID:  monitor.ID,
		Bounds:     monitor.Bounds,
		Image:      img,
		CapturedAt: time.Now(),
	}, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func isWaylandSession() bool {
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
}

func fallbackWaylandMonitors() []Monitor {
	if !isWaylandSession() {
		return nil
	}
	if spec := strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_MONITORS")); spec != "" {
		if monitors := parseWaylandMonitorSpec(spec); len(monitors) > 0 {
			return monitors
		}
	}
	width, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_WIDTH")))
	height, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_HEIGHT")))
	if width <= 0 || height <= 0 {
		return nil
	}
	return []Monitor{{
		ID:          0,
		Name:        "Wayland display",
		Bounds:      image.Rect(0, 0, width, height),
		RefreshRate: 60,
		Primary:     true,
	}}
}

// parseWaylandMonitorSpec parses "x,y,w,h[;x,y,w,h...]". It is a fallback for
// compositors whose portal does not expose monitor geometry.
func parseWaylandMonitorSpec(spec string) []Monitor {
	var monitors []Monitor
	for _, item := range strings.Split(spec, ";") {
		parts := strings.Split(strings.TrimSpace(item), ",")
		if len(parts) != 4 {
			continue
		}
		values := make([]int, 4)
		valid := true
		for index, part := range parts {
			parsed, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				valid = false
				break
			}
			values[index] = parsed
		}
		if !valid || values[2] <= 0 || values[3] <= 0 {
			continue
		}
		monitors = append(monitors, Monitor{
			ID:          len(monitors),
			Name:        "Wayland display " + strconv.Itoa(len(monitors)+1),
			Bounds:      image.Rect(values[0], values[1], values[0]+values[2], values[1]+values[3]),
			RefreshRate: 60,
			Primary:     len(monitors) == 0,
		})
	}
	return monitors
}

func refreshRateAt(rates []int, index int) int {
	if index >= 0 && index < len(rates) && rates[index] > 0 {
		return rates[index]
	}
	return 60
}
// DefaultMonitor returns the primary monitor if one is marked, otherwise the
// first available monitor.
func DefaultMonitor(monitors []Monitor) (Monitor, bool) {
	if len(monitors) == 0 {
		return Monitor{}, false
	}
	for _, monitor := range monitors {
		if monitor.Primary {
			return monitor, true
		}
	}
	return monitors[0], true
}

func SelectMonitor(monitors []Monitor, monitorID int) (Monitor, error) {
	for _, monitor := range monitors {
		if monitor.ID == monitorID {
			return monitor, nil
		}
	}
	return Monitor{}, errors.New("monitor is not available")
}
