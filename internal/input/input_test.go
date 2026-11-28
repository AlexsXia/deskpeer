package input

import "testing"

func TestValidate(t *testing.T) {
	valid := []Event{
		{Type: "mouse", Action: "move", X: 0.5, Y: 0.5},
		{Type: "mouse", Action: "down", Button: "left", X: 0.2, Y: 0.8},
		{Type: "key", Action: "down", Key: "enter"},
		{Type: "text", Text: "hello"},
	}
	for _, event := range valid {
		if err := Validate(event); err != nil {
			t.Fatalf("valid event rejected: %#v: %v", event, err)
		}
	}
	invalid := []Event{
		{Type: "mouse", Action: "move", X: -0.1, Y: 0.5},
		{Type: "mouse", Action: "drag", X: 0.5, Y: 0.5},
		{Type: "key", Action: "tap", Key: "a"},
		{Type: "text"},
		{Type: "wat"},
	}
	for _, event := range invalid {
		if err := Validate(event); err == nil {
			t.Fatalf("invalid event accepted: %#v", event)
		}
	}
}
