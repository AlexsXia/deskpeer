//go:build linux

package privacycurtain

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xproto"
)

const (
	x11KeysymLowerP xproto.Keysym = 0x0070
	x11KeysymUpperP xproto.Keysym = 0x0050
)

func Supported() bool {
	return supportedLinuxEnv(os.Getenv("DISPLAY"), os.Getenv("XDG_SESSION_TYPE"))
}

func supportedLinuxEnv(display, sessionType string) bool {
	return strings.TrimSpace(display) != "" && !strings.EqualFold(strings.TrimSpace(sessionType), "wayland")
}

func New() Controller {
	return newGammaController(newLinuxXRandRBackend(), 1500*time.Millisecond)
}

type linuxSavedGamma struct {
	size  uint16
	red   []uint16
	green []uint16
	blue  []uint16
}

type linuxXRandRBackend struct {
	conn  *xgb.Conn
	root  xproto.Window
	saved map[randr.Crtc]linuxSavedGamma
}

func newLinuxXRandRBackend() *linuxXRandRBackend {
	return &linuxXRandRBackend{
		saved: make(map[randr.Crtc]linuxSavedGamma),
	}
}

func (b *linuxXRandRBackend) ensureConn() error {
	if !Supported() {
		return ErrUnsupported
	}
	if b.conn != nil {
		return nil
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("connect to X11 display: %w", err)
	}
	if err := randr.Init(conn); err != nil {
		conn.Close()
		return fmt.Errorf("initialize XRandR extension: %w", err)
	}
	setup := xproto.Setup(conn)
	if len(setup.Roots) == 0 {
		conn.Close()
		return errors.New("X11 server returned no default screen")
	}
	b.conn = conn
	b.root = setup.DefaultScreen(conn).Root
	return nil
}

func isAllZeroXRandRGamma(r, g, b []uint16) bool {
	for _, ramp := range [][]uint16{r, g, b} {
		for _, v := range ramp {
			if v != 0 {
				return false
			}
		}
	}
	return true
}

func linearXRandRGamma(size uint16) []uint16 {
	if size == 0 {
		return nil
	}
	out := make([]uint16, int(size))
	if size == 1 {
		out[0] = 0xFFFF
		return out
	}
	denom := uint32(size - 1)
	for i := uint32(0); i < uint32(size); i++ {
		out[i] = uint16((i * 0xFFFF) / denom)
	}
	return out
}

func (b *linuxXRandRBackend) ApplyBlackout() error {
	if err := b.ensureConn(); err != nil {
		return err
	}

	var crtcs []randr.Crtc
	var cfgTS xproto.Timestamp

	res, err := randr.GetScreenResourcesCurrent(b.conn, b.root).Reply()
	if err == nil && res != nil {
		crtcs = res.Crtcs
		cfgTS = res.ConfigTimestamp
	} else {
		fallback, ferr := randr.GetScreenResources(b.conn, b.root).Reply()
		if ferr != nil || fallback == nil {
			if err != nil {
				return fmt.Errorf("XRandR GetScreenResourcesCurrent failed: %w", err)
			}
			return fmt.Errorf("XRandR GetScreenResources failed: %w", ferr)
		}
		crtcs = fallback.Crtcs
		cfgTS = fallback.ConfigTimestamp
	}

	applied := 0
	for _, crtc := range crtcs {
		info, cerr := randr.GetCrtcInfo(b.conn, crtc, cfgTS).Reply()
		if cerr != nil || info == nil || info.Mode == 0 || len(info.Outputs) == 0 {
			continue
		}
		orig, exists := b.saved[crtc]
		if !exists {
			gamma, gerr := randr.GetCrtcGamma(b.conn, crtc).Reply()
			if gerr != nil || gamma == nil || gamma.Size == 0 {
				continue
			}
			if isAllZeroXRandRGamma(gamma.Red, gamma.Green, gamma.Blue) {
				ramp := linearXRandRGamma(gamma.Size)
				orig = linuxSavedGamma{
					size:  gamma.Size,
					red:   append([]uint16(nil), ramp...),
					green: append([]uint16(nil), ramp...),
					blue:  append([]uint16(nil), ramp...),
				}
			} else {
				orig = linuxSavedGamma{
					size:  gamma.Size,
					red:   append([]uint16(nil), gamma.Red...),
					green: append([]uint16(nil), gamma.Green...),
					blue:  append([]uint16(nil), gamma.Blue...),
				}
			}
			b.saved[crtc] = orig
		}
		zeros := make([]uint16, orig.size)
		if err := randr.SetCrtcGammaChecked(b.conn, crtc, orig.size, zeros, zeros, zeros).Check(); err == nil {
			applied++
		}
	}

	if applied == 0 {
		return errors.New("no active XRandR CRTC with gamma support found")
	}
	return nil
}

func (b *linuxXRandRBackend) Restore() {
	if b.conn == nil {
		clear(b.saved)
		return
	}
	for crtc, orig := range b.saved {
		if orig.size == 0 || len(orig.red) < int(orig.size) || len(orig.green) < int(orig.size) || len(orig.blue) < int(orig.size) {
			continue
		}
		_ = randr.SetCrtcGammaChecked(b.conn, crtc, orig.size, orig.red, orig.green, orig.blue).Check()
	}
	clear(b.saved)
	b.conn.Close()
	b.conn = nil
}

func (b *linuxXRandRBackend) StartEscapeWatch(onEscape func()) func() {
	if onEscape == nil || !Supported() {
		return func() {}
	}
	hkConn, err := xgb.NewConn()
	if err != nil {
		return func() {}
	}
	setup := xproto.Setup(hkConn)
	if len(setup.Roots) == 0 {
		hkConn.Close()
		return func() {}
	}
	root := setup.DefaultScreen(hkConn).Root
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	mapping, err := xproto.GetKeyboardMapping(hkConn, setup.MinKeycode, count).Reply()
	if err != nil || mapping == nil || mapping.KeysymsPerKeycode == 0 {
		hkConn.Close()
		return func() {}
	}

	keycode, ok := findKeycodeForP(setup.MinKeycode, int(count), int(mapping.KeysymsPerKeycode), mapping.Keysyms)
	if !ok {
		hkConn.Close()
		return func() {}
	}

	baseMasks := []uint16{
		xproto.ModMaskControl | xproto.ModMask1,
		xproto.ModMaskControl | xproto.ModMaskShift | xproto.ModMask1,
	}
	lockMasks := []uint16{
		0,
		xproto.ModMaskLock,
		xproto.ModMask2,
		xproto.ModMaskLock | xproto.ModMask2,
	}
	for _, base := range baseMasks {
		for _, lock := range lockMasks {
			_ = xproto.GrabKey(hkConn, false, root, base|lock, keycode, xproto.GrabModeAsync, xproto.GrabModeAsync)
		}
	}
	hkConn.Sync()

	done := make(chan struct{})
	var stopOnce sync.Once
	var escOnce sync.Once

	go func() {
		defer close(done)
		for {
			ev, xerr := hkConn.WaitForEvent()
			if ev == nil && xerr == nil {
				return
			}
			if kp, isKey := ev.(xproto.KeyPressEvent); isKey && kp.Detail == keycode {
				escOnce.Do(func() { go onEscape() })
				return
			}
		}
	}()

	return func() {
		stopOnce.Do(func() {
			for _, base := range baseMasks {
				for _, lock := range lockMasks {
					_ = xproto.UngrabKey(hkConn, keycode, root, base|lock)
				}
			}
			hkConn.Sync()
			hkConn.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		})
	}
}

func findKeycodeForP(minKeycode xproto.Keycode, count, per int, keysyms []xproto.Keysym) (xproto.Keycode, bool) {
	if per <= 0 || count <= 0 {
		return 0, false
	}
	for k := 0; k < count; k++ {
		base := k * per
		for col := 0; col < per && base+col < len(keysyms); col++ {
			ks := keysyms[base+col]
			if ks == x11KeysymLowerP || ks == x11KeysymUpperP {
				return xproto.Keycode(int(minKeycode) + k), true
			}
		}
	}
	return 0, false
}
