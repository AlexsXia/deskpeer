package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWinKeyHookStateCapturesWinChordsOnlyWhenActiveAndReleasesCleanly(t *testing.T) {
	var st winKeyHookState

	// Inactive session: Win and Win+V must pass through to Windows untouched.
	if intercept, _ := st.process(winVKLWin, 0x5B, true, true, false); intercept {
		t.Fatal("Win down must not be intercepted when session is inactive")
	}
	if intercept, _ := st.process('V', 0x2F, false, true, false); intercept {
		t.Fatal("V down must not be intercepted when session is inactive")
	}

	// Active session: plain Ctrl+C must NOT be intercepted by Win hook (handled normally by MyGo).
	if intercept, _ := st.process(winVKLControl, 0x1D, false, true, true); intercept {
		t.Fatal("Ctrl down must pass through to normal key path")
	}
	if intercept, _ := st.process('C', 0x2E, false, true, true); intercept {
		t.Fatal("C down without Win held must pass through to normal key path")
	}

	// Active session: Win+V (Windows Clipboard History) is intercepted as SuperLeft + KeyV.
	intercept, ev := st.process(winVKLWin, 0x5B, true, true, true)
	if !intercept || ev.Kind != ui.InputKeyDown || ev.Code != ui.CodeSuperLeft {
		t.Fatalf("LWin down = intercept:%v ev:%+v", intercept, ev)
	}
	intercept, ev = st.process('V', 0x2F, false, true, true)
	if !intercept || ev.Kind != ui.InputKeyDown || ev.Code != ui.CodeKeyV || ev.Key != ui.KeyV || ev.Mods != ui.Super {
		t.Fatalf("Win+V down = intercept:%v ev:%+v", intercept, ev)
	}

	// Releasing Win BEFORE V still intercepts V key-up so V never leaks or sticks.
	intercept, ev = st.process(winVKLWin, 0x5B, true, false, true)
	if !intercept || ev.Kind != ui.InputKeyUp || ev.Code != ui.CodeSuperLeft {
		t.Fatalf("LWin up = intercept:%v ev:%+v", intercept, ev)
	}
	intercept, ev = st.process('V', 0x2F, false, false, true)
	if !intercept || ev.Kind != ui.InputKeyUp || ev.Code != ui.CodeKeyV {
		t.Fatalf("V up after LWin up = intercept:%v ev:%+v", intercept, ev)
	}

	// Win+Shift+Z: Shift passes through normally while Win and Z are captured.
	if intercept, _ := st.process(winVKLWin, 0x5B, true, true, true); !intercept {
		t.Fatal("expected LWin down intercepted")
	}
	if intercept, _ := st.process(winVKLShift, 0x2A, false, true, true); intercept {
		t.Fatal("Shift must pass through normally inside Win+Shift+Z")
	}
	intercept, ev = st.process('Z', 0x2C, false, true, true)
	if !intercept || ev.Code != ui.CodeKeyZ || ev.Key != ui.KeyZ {
		t.Fatalf("Win+Shift+Z down = intercept:%v ev:%+v", intercept, ev)
	}
	// Blur mid-chord: LWin up and Z up are still cleanly consumed even when active=false!
	if intercept, ev := st.process('Z', 0x2C, false, false, false); !intercept || ev.Kind != ui.InputKeyUp {
		t.Fatalf("Z up after blur = intercept:%v ev:%+v", intercept, ev)
	}
	if intercept, ev := st.process(winVKLWin, 0x5B, true, false, false); !intercept || ev.Kind != ui.InputKeyUp {
		t.Fatalf("LWin up after blur = intercept:%v ev:%+v", intercept, ev)
	}
}
