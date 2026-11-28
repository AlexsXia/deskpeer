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

type waylandInjector struct {
	once   sync.Once
	width  int
	height int
	err    error
}

func (i *waylandInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	switch event.Type {
	case "mouse":
		width, height, err := i.screen()
		if err != nil {
			return err
		}
		return injectWaylandMouse(event, width, height)
	case "key":
		return injectWaylandKey(event)
	case "text":
		return runYdotool("type", "--", event.Text)
	default:
		return ErrUnsupported
	}
}
func (i *waylandInjector) screen() (int, int, error) {
	i.once.Do(func() {
		i.width, _ = strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_WIDTH")))
		i.height, _ = strconv.Atoi(strings.TrimSpace(os.Getenv("DESKPEER_WAYLAND_SCREEN_HEIGHT")))
		if i.width > 0 && i.height > 0 {
			return
		}
		bounds := capture.VirtualBounds(capture.New().Monitors())
		if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
			i.err = errors.New("Wayland screen size is unavailable; set DESKPEER_WAYLAND_SCREEN_WIDTH and DESKPEER_WAYLAND_SCREEN_HEIGHT")
			return
		}
		i.width, i.height = bounds.Dx(), bounds.Dy()
	})
	return i.width, i.height, i.err
}

func injectWaylandMouse(event Event, width, height int) error {
	x := int(event.X * float64(width))
	y := int(event.Y * float64(height))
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
	if event.Action == "wheel" {
		lines := int(event.Delta / 120)
		if lines == 0 {
			lines = 1
		}
		if lines > 20 {
			lines = 20
		} else if lines < -20 {
			lines = -20
		}
		return runYdotool("mousemove", "--wheel", "-x", "0", "-y", strconv.Itoa(lines))
	}
	if err := runYdotool("mousemove", "--absolute", "-x", strconv.Itoa(x), "-y", strconv.Itoa(y)); err != nil {
		return err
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
	return runYdotool("click", fmt.Sprintf("0x%02x", mask|button))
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
	return runYdotool("key", "-d", "1", fmt.Sprintf("%d:%d", code, state))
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
