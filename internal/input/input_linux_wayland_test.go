//go:build linux

package input

import (
	"reflect"
	"testing"
)

func TestWaylandWheelMovesPointerBeforeScrolling(t *testing.T) {
	prev := waylandRunYdotool
	var calls [][]string
	waylandRunYdotool = func(args ...string) error {
		calls = append(calls, append([]string(nil), args...))
		return nil
	}
	t.Cleanup(func() { waylandRunYdotool = prev })

	inj := &waylandInjector{}
	if err := inj.injectMouse(Event{
		Type:   "mouse",
		Action: "wheel",
		X:      0.5,
		Y:      0.25,
		Delta:  -120,
		DeltaX: 120,
	}, 1920, 1080); err != nil {
		t.Fatalf("injectMouse wheel: %v", err)
	}
	want := [][]string{
		{"mousemove", "--absolute", "-x", "960", "-y", "270"},
		{"mousemove", "--wheel", "-x", "1", "-y", "-1"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("ydotool calls = %v, want %v", calls, want)
	}
	if inj.lastX != 0.5 || inj.lastY != 0.25 {
		t.Fatalf("last pointer = (%v, %v), want (0.5, 0.25)", inj.lastX, inj.lastY)
	}
}

func TestWaylandRelativeClickAndWheelSkipAbsoluteWarp(t *testing.T) {
	prev := waylandRunYdotool
	var calls [][]string
	waylandRunYdotool = func(args ...string) error {
		calls = append(calls, append([]string(nil), args...))
		return nil
	}
	t.Cleanup(func() { waylandRunYdotool = prev })

	inj := &waylandInjector{lastX: 0.4, lastY: 0.6}
	if err := inj.Inject(Event{Type: "mouse", Action: "down", Button: "left", Relative: true}); err != nil {
		t.Fatalf("relative down: %v", err)
	}
	if err := inj.Inject(Event{Type: "mouse", Action: "up", Button: "left", Relative: true}); err != nil {
		t.Fatalf("relative up: %v", err)
	}
	if err := inj.Inject(Event{Type: "mouse", Action: "wheel", Relative: true, Delta: 120}); err != nil {
		t.Fatalf("relative wheel: %v", err)
	}
	want := [][]string{
		{"click", "0x40"},
		{"click", "0x80"},
		{"mousemove", "--wheel", "-x", "0", "-y", "1"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("relative ydotool calls = %v, want %v", calls, want)
	}
	if inj.lastX != 0.4 || inj.lastY != 0.6 {
		t.Fatalf("relative events overwrote last pointer to (%v, %v), want (0.4, 0.6)", inj.lastX, inj.lastY)
	}
}
