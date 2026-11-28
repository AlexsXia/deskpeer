package input

import "errors"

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
}

type Injector interface {
	Inject(event Event) error
}

var ErrUnsupported = errors.New("input injection is unsupported on this platform")

func New() Injector {
	return newPlatformInjector()
}

func Validate(event Event) error {
	switch event.Type {
	case "mouse":
		if event.Action == "wheel" {
			if event.Delta == 0 {
				return errors.New("mouse wheel delta is required")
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
	default:
		return errors.New("unknown input event type")
	}
	return nil
}
