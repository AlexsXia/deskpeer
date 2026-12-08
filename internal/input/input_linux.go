//go:build linux

package input

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type x11Binding struct {
	keycode xproto.Keycode
	shift   bool
}

type linuxInjector struct {
	mu          sync.Mutex
	conn        *xgb.Conn
	root        xproto.Window
	width       uint16
	height      uint16
	geomAt      time.Time
	bindings    map[xproto.Keysym]x11Binding
	shiftHeld   bool
	heldButtons map[string]bool
	heldCodes   map[uint32]bool
	heldKeys    map[string]bool
	lastX       float64
	lastY       float64
	relAcc      relativeMouseAccumulator
	wheelAccY   int32
	wheelAccX   int32
}

func newPlatformInjector() Injector {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("DESKPEER_LINUX_INPUT")))
	if mode == "ydotool" || (mode == "" && strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")) {
		return &waylandInjector{}
	}
	return &linuxInjector{}
}

func (i *linuxInjector) Inject(event Event) error {
	if err := Validate(event); err != nil {
		return err
	}
	switch event.effectiveKind() {
	case "mouse":
		if event.Relative && event.Action == "move" {
			return i.InjectRelativeMouse(event.DX, event.DY)
		}
		i.mu.Lock()
		defer i.mu.Unlock()
		if err := i.ensureLocked(); err != nil {
			return err
		}
		return i.injectMouseLocked(event)
	case KindMouseMove:
		if event.Relative {
			return i.InjectRelativeMouse(event.DX, event.DY)
		}
		absEv := event
		absEv.Type = "mouse"
		absEv.Action = "move"
		i.mu.Lock()
		defer i.mu.Unlock()
		if err := i.ensureLocked(); err != nil {
			return err
		}
		return i.injectMouseLocked(absEv)
	case "key":
		i.mu.Lock()
		defer i.mu.Unlock()
		if err := i.ensureLocked(); err != nil {
			return err
		}
		return i.injectKeyLocked(event)
	case "text":
		i.mu.Lock()
		defer i.mu.Unlock()
		if err := i.ensureLocked(); err != nil {
			return err
		}
		return i.injectTextLocked(event.Text)
	default:
		return ErrUnsupported
	}
}

func (i *linuxInjector) InjectRelativeMouse(dx, dy float64) error {
	if err := validateRelativeDelta(dx, dy); err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	ix, iy := i.relAcc.Accumulate(dx, dy)
	if ix == 0 && iy == 0 {
		return nil
	}
	if err := i.ensureLocked(); err != nil {
		return err
	}
	return i.fakeLocked(xproto.MotionNotify, 1, clampInt16Delta(ix), clampInt16Delta(iy))
}

func clampInt16Delta(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32767 {
		return -32767
	}
	return int16(v)
}

func (i *linuxInjector) ensureLocked() error {
	if i.conn != nil {
		return nil
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect to X11: %w", err)
	}
	if err := xtest.Init(conn); err != nil {
		conn.Close()
		return fmt.Errorf("initialize XTEST: %w", err)
	}
	setup := xproto.Setup(conn)
	screen := setup.DefaultScreen(conn)
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	mapping, err := xproto.GetKeyboardMapping(conn, setup.MinKeycode, count).Reply()
	if err != nil {
		conn.Close()
		return fmt.Errorf("read X11 keyboard mapping: %w", err)
	}
	bindings := make(map[xproto.Keysym]x11Binding, len(mapping.Keysyms))
	colLimit := int(mapping.KeysymsPerKeycode)
	if colLimit > 2 {
		// Restrict to Group 1 (columns 0..1) so AltGr/Group 2 columns do not overwrite Shift bindings.
		colLimit = 2
	}
	for row := 0; row < int(count); row++ {
		for column := 0; column < colLimit; column++ {
			index := row*int(mapping.KeysymsPerKeycode) + column
			if index >= len(mapping.Keysyms) {
				break
			}
			keysym := mapping.Keysyms[index]
			if keysym == 0 {
				continue
			}
			binding := x11Binding{keycode: setup.MinKeycode + xproto.Keycode(row), shift: column%2 == 1}
			if current, exists := bindings[keysym]; !exists || (current.shift && !binding.shift) {
				bindings[keysym] = binding
			}
		}
	}
	i.conn = conn
	i.root = screen.Root
	i.width = screen.WidthInPixels
	i.height = screen.HeightInPixels
	i.geomAt = time.Now()
	i.bindings = bindings
	return nil
}

func (i *linuxInjector) resetConnLocked() {
	if i.conn != nil {
		i.conn.Close()
		i.conn = nil
	}
	i.bindings = nil
	i.geomAt = time.Time{}
}

func (i *linuxInjector) refreshGeometryLocked() error {
	if !i.geomAt.IsZero() && time.Since(i.geomAt) < 2*time.Second {
		return nil
	}
	geom, err := xproto.GetGeometry(i.conn, xproto.Drawable(i.root)).Reply()
	if err != nil {
		i.resetConnLocked()
		if reconnErr := i.ensureLocked(); reconnErr != nil {
			return reconnErr
		}
		return nil
	}
	if geom.Width > 0 && geom.Height > 0 {
		i.width = geom.Width
		i.height = geom.Height
	}
	i.geomAt = time.Now()
	return nil
}

func (i *linuxInjector) injectMouseLocked(event Event) error {
	var x, y int16
	if !event.Relative {
		if err := i.refreshGeometryLocked(); err != nil {
			return err
		}
		if event.Action != "wheel" {
			i.lastX, i.lastY = clamp01(event.X), clamp01(event.Y)
		}
		x, y = i.pointer(event.X, event.Y)
		if err := i.fakeLocked(xproto.MotionNotify, 0, x, y); err != nil {
			return err
		}
	}
	if event.Action == "wheel" {
		i.wheelAccY += event.Delta
		ticksY := i.wheelAccY / 120
		i.wheelAccY -= ticksY * 120
		if ticksY != 0 {
			button, count := wheelButton(ticksY * 120)
			for n := 0; n < count; n++ {
				if err := i.fakeLocked(xproto.ButtonPress, button, x, y); err != nil {
					return err
				}
				if err := i.fakeLocked(xproto.ButtonRelease, button, x, y); err != nil {
					return err
				}
			}
		}
		i.wheelAccX += event.DeltaX
		ticksX := i.wheelAccX / 120
		i.wheelAccX -= ticksX * 120
		if ticksX != 0 {
			button := byte(7)
			if ticksX < 0 {
				button = 6
				ticksX = -ticksX
			}
			count := min(int(ticksX), 20)
			for n := 0; n < count; n++ {
				if err := i.fakeLocked(xproto.ButtonPress, button, x, y); err != nil {
					return err
				}
				if err := i.fakeLocked(xproto.ButtonRelease, button, x, y); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if event.Action == "move" {
		return nil
	}
	button, err := x11Button(event.Button)
	if err != nil {
		return err
	}
	if i.heldButtons == nil {
		i.heldButtons = make(map[string]bool)
	}
	btnName := strings.ToLower(strings.TrimSpace(event.Button))
	if btnName == "" {
		btnName = "left"
	}
	eventType := byte(xproto.ButtonPress)
	if event.Action == "up" {
		eventType = xproto.ButtonRelease
		delete(i.heldButtons, btnName)
	} else {
		i.heldButtons[btnName] = true
	}
	return i.fakeLocked(eventType, button, x, y)
}

func (i *linuxInjector) injectKeyLocked(event Event) error {
	var keysym uint32
	var ok bool
	if event.Code != 0 {
		keysym, ok = hidToX11Keysym(event.Code)
	} else {
		keysym, ok = keyNameToX11Keysym(event.Key)
	}
	if !ok {
		return fmt.Errorf("unsupported X11 key %q or HID code 0x%x", event.Key, event.Code)
	}
	up := event.Action == "up"
	if i.heldCodes == nil {
		i.heldCodes = make(map[uint32]bool)
	}
	if i.heldKeys == nil {
		i.heldKeys = make(map[string]bool)
	}
	if event.Code != 0 {
		if up {
			delete(i.heldCodes, event.Code)
		} else {
			i.heldCodes[event.Code] = true
		}
	} else if event.Key != "" {
		k := strings.ToLower(strings.TrimSpace(event.Key))
		if up {
			delete(i.heldKeys, k)
		} else {
			i.heldKeys[k] = true
		}
	}
	if keysym == xkShiftL || keysym == xkShiftR {
		i.shiftHeld = !up
	}
	return i.pressKeysymLocked(keysym, up, !up && !i.shiftHeld)
}

func (i *linuxInjector) Reset() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.relAcc.Reset()
	if i.conn == nil {
		clear(i.heldButtons)
		clear(i.heldCodes)
		clear(i.heldKeys)
		i.shiftHeld = false
		return
	}
	px, py := i.pointer(i.lastX, i.lastY)
	for btn := range i.heldButtons {
		if b, err := x11Button(btn); err == nil {
			_ = i.fakeLocked(xproto.ButtonRelease, b, px, py)
		}
	}
	clear(i.heldButtons)
	for code := range i.heldCodes {
		if keysym, ok := hidToX11Keysym(code); ok {
			_ = i.pressKeysymLocked(keysym, true, false)
		}
	}
	clear(i.heldCodes)
	for k := range i.heldKeys {
		if keysym, ok := keyNameToX11Keysym(k); ok {
			_ = i.pressKeysymLocked(keysym, true, false)
		}
	}
	clear(i.heldKeys)
	i.shiftHeld = false
}

func (i *linuxInjector) injectTextLocked(text string) error {
	if text == "" {
		return errors.New("text is empty")
	}
	for _, r := range text {
		if _, ok := asciiToX11Keysym(r); !ok {
			return i.typeWithXdotool(text)
		}
	}
	for _, r := range text {
		keysym, _ := asciiToX11Keysym(r)
		if err := i.pressKeysymLocked(keysym, false, !i.shiftHeld); err != nil {
			return err
		}
		if err := i.pressKeysymLocked(keysym, true, false); err != nil {
			return err
		}
	}
	return nil
}

func (i *linuxInjector) typeWithXdotool(text string) error {
	path, err := exec.LookPath("xdotool")
	if err != nil {
		return errors.New("Unicode text on X11 requires xdotool")
	}
	if strings.ContainsRune(text, 0) {
		return errors.New("text contains NUL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "type", "--clearmodifiers", "--delay", "0", "--", text)
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("xdotool type: %w", err)
	}
	return nil
}

func (i *linuxInjector) pressKeysymLocked(keysym uint32, up, wrapShift bool) error {
	binding, ok := i.bindings[xproto.Keysym(keysym)]
	if !ok {
		return fmt.Errorf("X11 keysym 0x%x is not mapped", keysym)
	}
	eventType := byte(xproto.KeyPress)
	if up {
		eventType = xproto.KeyRelease
	}
	if binding.shift && wrapShift {
		shift, ok := i.bindings[xkShiftL]
		if !ok {
			shift, ok = i.bindings[xkShiftR]
		}
		if !ok {
			return errors.New("X11 Shift key is not mapped")
		}
		if err := i.fakeLocked(xproto.KeyPress, byte(shift.keycode), 0, 0); err != nil {
			return err
		}
		if err := i.fakeLocked(eventType, byte(binding.keycode), 0, 0); err != nil {
			return err
		}
		return i.fakeLocked(xproto.KeyRelease, byte(shift.keycode), 0, 0)
	}
	return i.fakeLocked(eventType, byte(binding.keycode), 0, 0)
}

func (i *linuxInjector) fakeLocked(eventType, detail byte, x, y int16) error {
	if err := xtest.FakeInputChecked(i.conn, eventType, detail, 0, i.root, x, y, 0).Check(); err != nil {
		i.resetConnLocked()
		return fmt.Errorf("X11 FakeInput: %w", err)
	}
	return nil
}

func (i *linuxInjector) pointer(x, y float64) (int16, int16) {
	w, h := float64(i.width), float64(i.height)
	px := int(x * w)
	py := int(y * h)
	if px < 0 {
		px = 0
	} else if px >= int(i.width) {
		px = int(i.width) - 1
	}
	if py < 0 {
		py = 0
	} else if py >= int(i.height) {
		py = int(i.height) - 1
	}
	return int16(px), int16(py)
}

func x11Button(button string) (byte, error) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "", "left":
		return 1, nil
	case "middle":
		return 2, nil
	case "right":
		return 3, nil
	default:
		return 0, errors.New("unsupported mouse button")
	}
}

func wheelButton(delta int32) (byte, int) {
	button := byte(4)
	if delta < 0 {
		button = 5
		delta = -delta
	}
	count := int(delta / 120)
	if count < 1 {
		count = 1
	}
	if count > 20 {
		count = 20
	}
	return button, count
}
