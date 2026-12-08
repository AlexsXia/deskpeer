package input

import (
	"math"
	"testing"
)

func TestEventValidateEdgeCasesNaNInfAndDeltaBounds(t *testing.T) {
	// Inclusive relative delta bounds [-32768.0, 32768.0] must succeed.
	for _, ev := range []Event{
		{Kind: KindMouseMove, Relative: true, DX: 32768.0, DY: -32768.0},
		{Kind: KindMouseMove, Relative: true, DX: -32768.0, DY: 32768.0},
		{Type: "mouse", Action: "move", Relative: true, DX: 32768.0, DY: -32768.0},
		{Type: "mouse", Action: "move", X: 0, Y: 1},
		{Kind: KindMouseMove, X: 0, Y: 1},
	} {
		if err := ev.Validate(); err != nil {
			t.Fatalf("expected valid boundary event %+v to pass, got %v", ev, err)
		}
	}

	// Non-finite (NaN, +Inf, -Inf) and out-of-range values must all be rejected.
	invalid := []Event{
		{Kind: KindMouseMove, Relative: true, DX: math.NaN(), DY: 0},
		{Kind: KindMouseMove, Relative: true, DX: 0, DY: math.NaN()},
		{Kind: KindMouseMove, Relative: true, DX: math.Inf(1), DY: 0},
		{Kind: KindMouseMove, Relative: true, DX: 0, DY: math.Inf(-1)},
		{Kind: KindMouseMove, Relative: true, DX: 32768.001, DY: 0},
		{Kind: KindMouseMove, Relative: true, DX: -32768.001, DY: 0},
		{Type: "mouse", Action: "move", Relative: true, DX: math.NaN(), DY: 0},
		{Type: "mouse", Action: "move", Relative: true, DX: math.Inf(-1), DY: 0},
		{Type: "mouse", Action: "move", Relative: true, DX: 32769.0, DY: 0},
		{Kind: KindMouseMove, X: math.NaN(), Y: 0.5},
		{Kind: KindMouseMove, X: 0.5, Y: math.Inf(1)},
		{Type: "mouse", Action: "move", X: math.NaN(), Y: 0.5},
		{Type: "mouse", Action: "move", X: 0.5, Y: math.NaN()},
		{Type: "mouse", Action: "down", Button: "left", X: math.NaN(), Y: 0.5},
		{Type: "mouse", Action: "move", X: math.Inf(1), Y: 0.5},
		{Type: "mouse", Action: "move", X: 0.5, Y: math.Inf(-1)},
	}
	for i, ev := range invalid {
		if err := ev.Validate(); err == nil {
			t.Fatalf("invalid edge-case event[%d] %+v unexpectedly passed Validate()", i, ev)
		}
	}
}

func TestGamepadReportBinaryFuzzTruncationAndMockCloseIdempotency(t *testing.T) {
	// Any length != 16 must fail cleanly without panic.
	for n := 0; n <= 32; n++ {
		if n == gamepadReportBinarySize {
			continue
		}
		buf := make([]byte, n)
		var r GamepadReport
		if err := r.UnmarshalBinary(buf); err == nil {
			t.Fatalf("UnmarshalBinary(len=%d) unexpectedly succeeded", n)
		}
	}

	// Fuzz all 16-byte patterns: index >= MaxGamepads must fail, index < MaxGamepads must succeed cleanly.
	for idx := 0; idx < 256; idx++ {
		buf := make([]byte, gamepadReportBinarySize)
		buf[0] = byte(idx)
		for j := 1; j < gamepadReportBinarySize; j++ {
			buf[j] = byte((idx*37 + j*19) & 0xFF)
		}
		var r GamepadReport
		err := r.UnmarshalBinary(buf)
		if idx >= MaxGamepads {
			if err == nil {
				t.Fatalf("UnmarshalBinary(index=%d) unexpectedly succeeded", idx)
			}
		} else {
			if err != nil {
				t.Fatalf("UnmarshalBinary(index=%d) failed: %v", idx, err)
			}
			if err := r.Validate(); err != nil {
				t.Fatalf("Validate after UnmarshalBinary(index=%d) failed: %v", idx, err)
			}
		}
	}

	// MockGamepadBackend close idempotency.
	b := NewMockGamepadBackend()
	if err := b.Close(); err != nil {
		t.Fatalf("Close before Open: %v", err)
	}
	if err := b.Open(2); err != nil {
		t.Fatalf("Open(2): %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if b.IsOpen() {
		t.Fatal("expected IsOpen() == false after Close")
	}
	if err := b.Submit(GamepadReport{Index: 2, Connected: true}); err == nil {
		t.Fatal("expected Submit after Close to fail")
	}
}
