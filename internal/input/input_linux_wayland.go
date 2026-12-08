//go:build linux

package input

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"syngnat.top/deskpeer/internal/capture"
)

const waylandScreenCacheTTL = 5 * time.Second

var waylandRunYdotool = runYdotool

type waylandInjector struct {
	mu          sync.Mutex
	width       int
	height      int
	cachedAt    time.Time
	heldButtons map[string]bool
	heldCodes   map[uint32]bool
	heldKeys    map[string]bool
	lastX       float64
	lastY       float64
	relAcc      relativeMouseAccumulator
	wheelAccY   int32
	wheelAccX   int32
}

func (i *waylandInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	switch event.effectiveKind() {
	case "mouse":
		if event.Relative && event.Action == "move" {
			return i.InjectRelativeMouse(event.DX, event.DY)
		}
		if event.Relative {
			return i.injectMouse(event, 0, 0)
		}
		width, height, err := i.screen()
		if err != nil {
			return err
		}
		return i.injectMouse(event, width, height)
	case KindMouseMove:
		if event.Relative {
			return i.InjectRelativeMouse(event.DX, event.DY)
		}
		width, height, err := i.screen()
		if err != nil {
			return err
		}
		absEv := event
		absEv.Type = "mouse"
		absEv.Action = "move"
		return i.injectMouse(absEv, width, height)
	case "key":
		return i.injectKey(event)
	case "text":
		return waylandRunYdotool("type", "--", event.Text)
	default:
		return ErrUnsupported
	}
}

func (i *waylandInjector) InjectRelativeMouse(dx, dy float64) error {
	if err := validateRelativeDelta(dx, dy); err != nil {
		return err
	}
	i.mu.Lock()
	ix, iy := i.relAcc.Accumulate(dx, dy)
	i.mu.Unlock()
	if ix == 0 && iy == 0 {
		return nil
	}
	return waylandRunYdotool("mousemove", "-x", strconv.Itoa(int(ix)), "-y", strconv.Itoa(int(iy)))
}

func (i *waylandInjector) injectMouse(event Event, width, height int) error {
	if event.Action == "wheel" {
		i.mu.Lock()
		if !event.Relative {
			i.lastX, i.lastY = clamp01(event.X), clamp01(event.Y)
		}
		i.wheelAccY += event.Delta
		ticksY := int(i.wheelAccY / 120)
		i.wheelAccY -= int32(ticksY) * 120
		i.wheelAccX += event.DeltaX
		ticksX := int(i.wheelAccX / 120)
		i.wheelAccX -= int32(ticksX) * 120
		i.mu.Unlock()
		if !event.Relative {
			x, y := waylandAbsoluteCoords(event.X, event.Y, width, height)
			if err := waylandRunYdotool("mousemove", "--absolute", "-x", strconv.Itoa(x), "-y", strconv.Itoa(y)); err != nil {
				return err
			}
		}
		if ticksY == 0 && ticksX == 0 {
			return nil
		}
		ticksY = min(max(ticksY, -20), 20)
		ticksX = min(max(ticksX, -20), 20)
		return waylandRunYdotool("mousemove", "--wheel", "-x", strconv.Itoa(ticksX), "-y", strconv.Itoa(ticksY))
	}
	i.mu.Lock()
	if !event.Relative {
		i.lastX, i.lastY = clamp01(event.X), clamp01(event.Y)
	}
	btn := strings.ToLower(strings.TrimSpace(event.Button))
	if btn == "" {
		btn = "left"
	}
	if event.Action != "move" {
		if i.heldButtons == nil {
			i.heldButtons = make(map[string]bool)
		}
		if event.Action == "down" {
			i.heldButtons[btn] = true
		} else if event.Action == "up" {
			delete(i.heldButtons, btn)
		}
	}
	i.mu.Unlock()
	return injectWaylandMouse(event, width, height)
}

func (i *waylandInjector) injectKey(event Event) error {
	down := event.Action == "down"
	i.mu.Lock()
	if i.heldCodes == nil {
		i.heldCodes = make(map[uint32]bool)
	}
	if i.heldKeys == nil {
		i.heldKeys = make(map[string]bool)
	}
	if event.Code != 0 {
		if down {
			i.heldCodes[event.Code] = true
		} else {
			delete(i.heldCodes, event.Code)
		}
	} else if event.Key != "" {
		k := strings.ToLower(strings.TrimSpace(event.Key))
		if down {
			i.heldKeys[k] = true
		} else {
			delete(i.heldKeys, k)
		}
	}
	i.mu.Unlock()
	return injectWaylandKey(event)
}

func (i *waylandInjector) Reset() {
	i.mu.Lock()
	buttons := make([]string, 0, len(i.heldButtons))
	for b := range i.heldButtons {
		buttons = append(buttons, b)
	}
	clear(i.heldButtons)
	codes := make([]uint32, 0, len(i.heldCodes))
	for c := range i.heldCodes {
		codes = append(codes, c)
	}
	clear(i.heldCodes)
	keys := make([]string, 0, len(i.heldKeys))
	for k := range i.heldKeys {
		keys = append(keys, k)
	}
	clear(i.heldKeys)
	i.relAcc.Reset()
	x, y := i.lastX, i.lastY
	i.mu.Unlock()

	width, height, err := i.screen()
	if err == nil {
		for _, b := range buttons {
			_ = injectWaylandMouse(Event{Type: "mouse", Action: "up", Button: b, X: x, Y: y}, width, height)
		}
	}
	for _, c := range codes {
		_ = injectWaylandKey(Event{Type: "key", Action: "up", Code: c})
	}
	for _, k := range keys {
		_ = injectWaylandKey(Event{Type: "key", Action: "up", Key: k})
	}
}
func (i *waylandInjector) screen() (int, int, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.width > 0 && i.height > 0 && time.Since(i.cachedAt) < waylandScreenCacheTTL {
		return i.width, i.height, nil
	}
	w, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_WIDTH")))
	h, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_HEIGHT")))
	if w <= 0 || h <= 0 {
		bounds := capture.VirtualBounds(capture.New().Monitors())
		if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
			return 0, 0, errors.New("Wayland screen size is unavailable; set DESKPEER_WAYLAND_SCREEN_WIDTH and DESKPEER_WAYLAND_SCREEN_HEIGHT")
		}
		w, h = bounds.Dx(), bounds.Dy()
	}
	i.width, i.height = w, h
	i.cachedAt = time.Now()
	return i.width, i.height, nil
}

func waylandAbsoluteCoords(nx, ny float64, width, height int) (int, int) {
	x := int(clamp01(nx) * float64(width))
	y := int(clamp01(ny) * float64(height))
	if x < 0 {
		x = 0
	} else if x >= width {
		x = width - 1
	}
	if y < 0 {
		y = 0
	} else if y >= height {
		y = height - 1
	}
	return x, y
}

func injectWaylandMouse(event Event, width, height int) error {
	if !event.Relative {
		x, y := waylandAbsoluteCoords(event.X, event.Y, width, height)
		if err := waylandRunYdotool("mousemove", "--absolute", "-x", strconv.Itoa(x), "-y", strconv.Itoa(y)); err != nil {
			return err
		}
	}
	if event.Action == "move" {
		return nil
	}
	button, err := waylandButton(event.Button)
	if err != nil {
		return err
	}
	mask := 0x40
	if event.Action == "up" {
		mask = 0x80
	}
	return waylandRunYdotool("click", fmt.Sprintf("0x%02x", mask|button))
}

func injectWaylandKey(event Event) error {
	var code uint16
	var ok bool
	if event.Code != 0 {
		code, ok = hidToLinuxKeycode(event.Code)
	} else {
		code, ok = keyNameToLinuxKeycode(event.Key)
	}
	if !ok {
		return fmt.Errorf("unsupported Linux key %q or HID code 0x%x", event.Key, event.Code)
	}
	state := 1
	if event.Action == "up" {
		state = 0
	}
	return waylandRunYdotool("key", "-d", "1", fmt.Sprintf("%d:%d", code, state))
}

func waylandButton(button string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "", "left":
		return 0, nil
	case "right":
		return 1, nil
	case "middle":
		return 2, nil
	default:
		return 0, errors.New("unsupported mouse button")
	}
}

func runYdotool(args ...string) error {
	path, err := exec.LookPath("ydotool")
	if err != nil {
		return errors.New("Wayland input requires ydotool and a running ydotoold")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ydotool %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
