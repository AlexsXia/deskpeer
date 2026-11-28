//go:build linux

package input

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type x11Binding struct {
	keycode xproto.Keycode
	shift   bool
}

type linuxInjector struct {
	mu       sync.Mutex
	conn     *xgb.Conn
	root     xproto.Window
	width    uint16
	height   uint16
	bindings map[xproto.Keysym]x11Binding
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
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ensureLocked(); err != nil {
		return err
	}
	switch event.Type {
	case "mouse":
		return i.injectMouseLocked(event)
	case "key":
		return i.injectKeyLocked(event)
	case "text":
		return i.injectTextLocked(event.Text)
	default:
		return ErrUnsupported
	}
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
	for row := 0; row < int(count); row++ {
		for column := 0; column < int(mapping.KeysymsPerKeycode); column++ {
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
	i.bindings = bindings
	return nil
}

func (i *linuxInjector) injectMouseLocked(event Event) error {
	x, y := i.pointer(event.X, event.Y)
	if err := i.fakeLocked(xproto.MotionNotify, 0, x, y); err != nil {
		return err
	}
	if event.Action == "wheel" {
		button, count := wheelButton(event.Delta)
		for n := 0; n < count; n++ {
			if err := i.fakeLocked(xproto.ButtonPress, button, x, y); err != nil {
				return err
			}
			if err := i.fakeLocked(xproto.ButtonRelease, button, x, y); err != nil {
				return err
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
	eventType := byte(xproto.ButtonPress)
	if event.Action == "up" {
		eventType = xproto.ButtonRelease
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
	return i.pressKeysymLocked(keysym, event.Action == "up")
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
		if err := i.pressKeysymLocked(keysym, false); err != nil {
			return err
		}
		if err := i.pressKeysymLocked(keysym, true); err != nil {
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
	cmd := exec.Command(path, "type", "--clearmodifiers", "--delay", "0", "--", text)
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("xdotool type: %w", err)
	}
	return nil
}

func (i *linuxInjector) pressKeysymLocked(keysym uint32, up bool) error {
	binding, ok := i.bindings[xproto.Keysym(keysym)]
	if !ok {
		return fmt.Errorf("X11 keysym 0x%x is not mapped", keysym)
	}
	eventType := byte(xproto.KeyPress)
	if up {
		eventType = xproto.KeyRelease
	}
	if binding.shift {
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
	xtest.FakeInput(i.conn, eventType, detail, 0, i.root, x, y, 0)
	i.conn.Sync()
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
