package input

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

const (
	MaxTextBytes = 4096
	MaxTextRunes = 1024
)

type Resetter interface {
	Reset()
}

func chunkUTF16(units []uint16, maxUnits int) [][]uint16 {
	if len(units) == 0 || maxUnits <= 0 {
		return nil
	}
	var chunks [][]uint16
	for start := 0; start < len(units); {
		end := start + maxUnits
		if end >= len(units) {
			chunks = append(chunks, units[start:])
			break
		}
		// Never split a UTF-16 surrogate pair across two CGEvent calls.
		if end > start+1 && units[end-1] >= 0xD800 && units[end-1] <= 0xDBFF && units[end] >= 0xDC00 && units[end] <= 0xDFFF {
			end--
		}
		chunks = append(chunks, units[start:end])
		start = end
	}
	return chunks
}

type Event struct {
	Type   string  `json:"type"`
	Action string  `json:"action,omitempty"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Button string  `json:"button,omitempty"`
	Key    string  `json:"key,omitempty"`
	Code   uint32  `json:"code,omitempty"`
	Text   string  `json:"text,omitempty"`
	Delta  int32   `json:"delta,omitempty"`
	DeltaX int32   `json:"delta_x,omitempty"`
	Seq    uint64  `json:"seq,omitempty"`
}

type Injector interface {
	Inject(event Event) error
}

var (
	ErrUnsupported          = errors.New("input injection is unsupported on this platform")
	ErrPrivilegeBlocked     = errors.New("SendInput blocked by Windows UIPI (elevated window in foreground; run DeskPeer as administrator to control it)")
	ErrSecureDesktopBlocked = fmt.Errorf("Windows lock screen or UAC secure desktop requires DeskPeer System Service: %w", ErrPrivilegeBlocked)
)

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func pointInRect(x, y, left, top, right, bottom int32) bool {
	return right > left && bottom > top && x >= left && x < right && y >= top && y < bottom
}

func virtualPoint(nx, ny float64, vx, vy, vw, vh int32) (int32, int32) {
	if vw <= 1 {
		vw = 1
	}
	if vh <= 1 {
		vh = 1
	}
	x := vx + int32(math.Round(clamp01(nx)*float64(vw-1)))
	y := vy + int32(math.Round(clamp01(ny)*float64(vh-1)))
	return x, y
}

func New() Injector {
	return newPlatformInjector()
}

func Validate(event Event) error {
	switch event.Type {
	case "mouse":
		if event.Action == "wheel" {
			if event.Delta == 0 && event.DeltaX == 0 {
				return errors.New("mouse wheel delta is required")
			}
			if event.Delta < -12000 || event.Delta > 12000 || event.DeltaX < -12000 || event.DeltaX > 12000 {
				return errors.New("mouse wheel delta is outside allowed range")
			}
			return nil
		}
		if event.X < 0 || event.X > 1 || event.Y < 0 || event.Y > 1 {
			return errors.New("mouse coordinates must be normalized to 0..1")
		}
		if event.Action != "move" && event.Action != "down" && event.Action != "up" {
			return errors.New("mouse action must be move, down, up, or wheel")
		}
	case "key":
		if event.Key == "" && event.Code == 0 {
			return errors.New("key or code is required")
		}
		if event.Action != "down" && event.Action != "up" {
			return errors.New("key action must be down or up")
		}
	case "text":
		if event.Text == "" {
			return errors.New("text is required")
		}
		if len(event.Text) > MaxTextBytes || utf8.RuneCountInString(event.Text) > MaxTextRunes {
			return errors.New("text exceeds maximum length")
		}
	default:
		return errors.New("unknown input event type")
	}
	return nil
}
