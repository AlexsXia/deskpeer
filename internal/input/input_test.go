package input

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf16"
)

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
		{Type: "text", Text: strings.Repeat("a", MaxTextRunes+1)},
		{Type: "text", Text: strings.Repeat("€", MaxTextBytes/3+2)},
		{Type: "wat"},
	}
	for _, event := range invalid {
		if err := Validate(event); err == nil {
			t.Fatalf("invalid event accepted: %#v", event)
		}
	}
}

func TestChunkUTF16PreservesSurrogatePairs(t *testing.T) {
	// 19 BMP runes + 1 emoji (2 UTF-16 code units) => split must happen at 19, not mid-surrogate!
	text := strings.Repeat("a", 19) + "😀b"
	units := utf16.Encode([]rune(text))
	chunks := chunkUTF16(units, 20)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d, want 2", len(chunks))
	}
	if len(chunks[0]) != 19 || len(chunks[1]) != 3 {
		t.Fatalf("chunk lengths = (%d, %d), want (19, 3)", len(chunks[0]), len(chunks[1]))
	}
	var rebuilt []uint16
	for _, ch := range chunks {
		rebuilt = append(rebuilt, ch...)
	}
	if got := string(utf16.Decode(rebuilt)); got != text {
		t.Fatalf("decoded = %q, want %q", got, text)
	}
}

func TestPointInRectAndVirtualPointHelpers(t *testing.T) {
	if ErrPrivilegeBlocked == nil {
		t.Fatal("ErrPrivilegeBlocked must be non-nil")
	}
	if !errors.Is(ErrSecureDesktopBlocked, ErrPrivilegeBlocked) {
		t.Fatal("ErrSecureDesktopBlocked must wrap ErrPrivilegeBlocked")
	}
	if x, y := virtualPoint(0.5, 0.5, -1920, 0, 3840, 1080); x != 0 || y != 540 {
		t.Fatalf("virtualPoint center = (%d, %d), want (0, 540)", x, y)
	}
	if !pointInRect(100, 100, 10, 20, 500, 400) {
		t.Fatal("pointInRect interior returned false")
	}
	if pointInRect(500, 400, 10, 20, 500, 400) {
		t.Fatal("pointInRect right/bottom exclusive edge returned true")
	}
	if pointInRect(5, 100, 10, 20, 500, 400) {
		t.Fatal("pointInRect outside point returned true")
	}
}

func TestInputTouchEventValidation(t *testing.T) {
	valid := []Event{
		{
			Type:   "touch",
			Action: "down",
			Pointers: []TouchPoint{
				{ID: 0, X: 0.25, Y: 0.75, Pressure: 0.8},
			},
		},
		{
			Type:   "touch",
			Action: "move",
			Pointers: []TouchPoint{
				{ID: 0, X: 0.2, Y: 0.3, Pressure: 0.5},
				{ID: 31, X: 0.8, Y: 0.7, Pressure: 0},
			},
		},
		{
			Type:   "touch",
			Action: "up",
			Pointers: []TouchPoint{
				{ID: 1, X: 0, Y: 1, Pressure: 1},
			},
		},
		{
			Type:   "touch",
			Action: "cancel",
			Pointers: []TouchPoint{
				{ID: 2, X: 0.5, Y: 0.5},
			},
		},
	}
	for _, ev := range valid {
		if err := Validate(ev); err != nil {
			t.Fatalf("valid touch event rejected: %#v: %v", ev, err)
		}
	}

	// JSON round-trip preserves Pointers.
	raw, err := json.Marshal(valid[1])
	if err != nil {
		t.Fatal(err)
	}
	var decoded Event
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Type != "touch" || decoded.Action != "move" || len(decoded.Pointers) != 2 || decoded.Pointers[1].ID != 31 {
		t.Fatalf("round-trip touch event = %#v", decoded)
	}

	tooMany := make([]TouchPoint, MaxTouchPointers+1)
	for i := range tooMany {
		tooMany[i] = TouchPoint{ID: i, X: 0.5, Y: 0.5}
	}
	invalid := []Event{
		{Type: "touch", Action: "tap", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: 0.5}}},
		{Type: "touch", Action: "down"},
		{Type: "touch", Action: "move", Pointers: tooMany},
		{Type: "touch", Action: "down", Pointers: []TouchPoint{{ID: -1, X: 0.5, Y: 0.5}}},
		{Type: "touch", Action: "down", Pointers: []TouchPoint{{ID: 32, X: 0.5, Y: 0.5}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 3, X: 0.1, Y: 0.1}, {ID: 3, X: 0.2, Y: 0.2}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: -0.01, Y: 0.5}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: 1.01}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: math.NaN(), Y: 0.5}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: math.Inf(1)}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: 0.5, Pressure: -0.1}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: 0.5, Pressure: 1.1}}},
		{Type: "touch", Action: "move", Pointers: []TouchPoint{{ID: 0, X: 0.5, Y: 0.5, Pressure: math.NaN()}}},
	}
	for _, ev := range invalid {
		if err := Validate(ev); err == nil {
			t.Fatalf("invalid touch event accepted: %#v", ev)
		}
	}
}
