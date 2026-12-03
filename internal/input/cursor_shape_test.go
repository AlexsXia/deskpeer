package input

import "testing"

func TestMapCursorHandle(t *testing.T) {
	known := map[uintptr]string{
		100: CursorDefault,
		101: CursorText,
		102: CursorPointer,
		103: CursorMove,
		104: CursorResizeEW,
		105: CursorResizeNS,
		106: CursorResizeNWSE,
		107: CursorResizeNESW,
		108: CursorNotAllowed,
		109: CursorCrosshair,
		110: CursorProgress,
		111: CursorWait,
		112: CursorHelp,
	}

	if got := mapCursorHandle(false, 100, known); got != CursorNone {
		t.Fatalf("mapCursorHandle(hidden) = %q, want %q", got, CursorNone)
	}
	if got := mapCursorHandle(false, 0, known); got != CursorNone {
		t.Fatalf("mapCursorHandle(hidden, 0) = %q, want %q", got, CursorNone)
	}
	for handle, want := range known {
		if got := mapCursorHandle(true, handle, known); got != want {
			t.Fatalf("mapCursorHandle(%d) = %q, want %q", handle, got, want)
		}
	}
	if got := mapCursorHandle(true, 9999, known); got != CursorDefault {
		t.Fatalf("mapCursorHandle(unknown) = %q, want %q", got, CursorDefault)
	}
}
