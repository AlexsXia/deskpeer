//go:build darwin && cgo

package input

import "testing"

func TestDarwinScrollLinesPreservesSignAndClamps(t *testing.T) {
	cases := []struct {
		delta int32
		want  int32
	}{
		{delta: 0, want: 0},
		{delta: 60, want: 1},
		{delta: -60, want: -1},
		{delta: 120, want: 1},
		{delta: -240, want: -2},
		{delta: 10_000, want: 20},
		{delta: -10_000, want: -20},
	}
	for _, tc := range cases {
		if got := darwinScrollLines(tc.delta); got != tc.want {
			t.Errorf("darwinScrollLines(%d) = %d, want %d", tc.delta, got, tc.want)
		}
	}
	if got := darwinScrollPixels(120); got != 36 {
		t.Errorf("darwinScrollPixels(120) = %d, want 36", got)
	}
	if got := darwinScrollPixels(-2); got != -1 {
		t.Errorf("darwinScrollPixels(-2) = %d, want -1", got)
	}
}

func TestDarwinModifierFlagsAndCGEventCreation(t *testing.T) {
	const (
		cgEventKeyDown      uint32 = 10
		cgEventKeyUp        uint32 = 11
		cgEventFlagsChanged uint32 = 12
		cmdMask             uint64 = 0x00100000
		deviceLCmdMask      uint64 = 0x00000008
		deviceRCmdMask      uint64 = 0x00000010
	)

	// Left Command down + Right Command down, then release Left Command -> Right Command stays set!
	held := map[uint16]bool{55: true, 54: true}
	both := darwinModifierFlagsForHeldKeys(held)
	if both != (cmdMask | deviceLCmdMask | deviceRCmdMask) {
		t.Fatalf("both Cmd flags = 0x%x, want 0x%x", both, cmdMask|deviceLCmdMask|deviceRCmdMask)
	}
	delete(held, 55)
	rightOnly := darwinModifierFlagsForHeldKeys(held)
	if rightOnly != (cmdMask | deviceRCmdMask) {
		t.Fatalf("right Cmd flags = 0x%x, want 0x%x", rightOnly, cmdMask|deviceRCmdMask)
	}
	delete(held, 54)
	if none := darwinModifierFlagsForHeldKeys(held); none != 0 {
		t.Fatalf("released Cmd flags = 0x%x, want 0", none)
	}

	// Modifier press/release must emit kCGEventFlagsChanged with exact flags (including 0 on release).
	lcmdFlags := darwinModifierFlagForKeycode(55)
	evType, evFlags := darwinInspectCreatedKeyEvent(55, true, true, lcmdFlags)
	if evType != cgEventFlagsChanged {
		t.Fatalf("Command down event type = %d, want kCGEventFlagsChanged (%d)", evType, cgEventFlagsChanged)
	}
	if evFlags&lcmdFlags != lcmdFlags {
		t.Fatalf("Command down flags = 0x%x, missing 0x%x", evFlags, lcmdFlags)
	}

	evType, evFlags = darwinInspectCreatedKeyEvent(8, true, false, lcmdFlags)
	if evType != cgEventKeyDown {
		t.Fatalf("Cmd+C down event type = %d, want kCGEventKeyDown (%d)", evType, cgEventKeyDown)
	}
	if evFlags&lcmdFlags != lcmdFlags {
		t.Fatalf("Cmd+C down flags = 0x%x, missing 0x%x", evFlags, lcmdFlags)
	}

	evType, evFlags = darwinInspectCreatedKeyEvent(8, false, false, lcmdFlags)
	if evType != cgEventKeyUp {
		t.Fatalf("Cmd+C up event type = %d, want kCGEventKeyUp (%d)", evType, cgEventKeyUp)
	}

	evType, evFlags = darwinInspectCreatedKeyEvent(55, false, true, 0)
	if evType != cgEventFlagsChanged {
		t.Fatalf("Command up event type = %d, want kCGEventFlagsChanged (%d)", evType, cgEventFlagsChanged)
	}
	if evFlags&cmdMask != 0 {
		t.Fatalf("Command up retained command mask: 0x%x", evFlags)
	}
}
