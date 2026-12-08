package input

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"runtime"
	"testing"
)

func TestRelativeMouseValidationAndAccumulator(t *testing.T) {
	validEvents := []Event{
		{Kind: KindMouseMove, Relative: true, DX: -12.5, DY: 4.25},
		{Type: "mouse", Action: "move", Relative: true, DX: 100, DY: -100},
		{Type: "mouse", Action: "down", Button: "left", Relative: true, X: -1, Y: -1},
		{Type: "mouse", Action: "up", Button: "right", Relative: true},
		{Type: "mouse", Action: "wheel", Relative: true, Delta: 120},
	}
	for i, ev := range validEvents {
		if err := ev.Validate(); err != nil {
			t.Fatalf("valid relative mouse event %d failed: %v", i, err)
		}
	}

	invalidEvents := []Event{
		{Kind: KindMouseMove, Relative: true, DX: math.NaN(), DY: 0},
		{Kind: KindMouseMove, Relative: true, DX: math.Inf(1), DY: 0},
		{Kind: KindMouseMove, Relative: true, DX: MaxRelativeDelta + 1, DY: 0},
		{Kind: KindMouseMove, Relative: false, X: -0.1, Y: 0.5},
	}
	for i, ev := range invalidEvents {
		if err := ev.Validate(); err == nil {
			t.Fatalf("expected invalid mouse event %d to fail Validate()", i)
		}
	}

	var acc relativeMouseAccumulator
	ix, iy := acc.Accumulate(0.4, -0.4)
	if ix != 0 || iy != 0 {
		t.Fatalf("first sub-pixel Accumulate = (%d, %d), want (0, 0)", ix, iy)
	}
	ix, iy = acc.Accumulate(0.7, -0.7)
	if ix != 1 || iy != -1 {
		t.Fatalf("second Accumulate = (%d, %d), want (1, -1)", ix, iy)
	}
	rx, ry := acc.Remainder()
	if math.Abs(rx-0.1) > 1e-6 || math.Abs(ry+0.1) > 1e-6 {
		t.Fatalf("Remainder = (%v, %v), want (~0.1, ~-0.1)", rx, ry)
	}
	acc.Reset()
	if rx, ry := acc.Remainder(); rx != 0 || ry != 0 {
		t.Fatalf("Remainder after Reset = (%v, %v), want (0, 0)", rx, ry)
	}
}

func TestGamepadReportRoundTripValidationAndMocks(t *testing.T) {
	report := GamepadReport{
		Index:        1,
		Connected:    true,
		Buttons:      GamepadButtonA | GamepadButtonRB | GamepadButtonStart,
		LeftTrigger:  200,
		RightTrigger: 255,
		ThumbLX:      -16384,
		ThumbLY:      32767,
		ThumbRX:      1234,
		ThumbRY:      -32768,
	}

	ev := Event{Kind: KindGamepad, Gamepad: &report}
	if err := ev.Validate(); err != nil {
		t.Fatalf("valid gamepad event failed: %v", err)
	}
	if err := (Event{Kind: KindGamepad}).Validate(); err == nil {
		t.Fatal("expected nil gamepad report to fail Validate()")
	}
	badIdx := report
	badIdx.Index = MaxGamepads
	if err := (Event{Kind: KindGamepad, Gamepad: &badIdx}).Validate(); err == nil {
		t.Fatal("expected out-of-range gamepad index to fail Validate()")
	}

	// Binary 16-byte roundtrip.
	bin, err := report.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	if len(bin) != gamepadReportBinarySize {
		t.Fatalf("MarshalBinary len = %d, want %d", len(bin), gamepadReportBinarySize)
	}
	var fromBin GamepadReport
	if err := fromBin.UnmarshalBinary(bin); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if !reflect.DeepEqual(fromBin, report) {
		t.Fatalf("binary roundtrip = %+v, want %+v", fromBin, report)
	}

	// JSON Event roundtrip.
	rawJSON, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	var decodedEv Event
	if err := json.Unmarshal(rawJSON, &decodedEv); err != nil {
		t.Fatal(err)
	}
	if decodedEv.Gamepad == nil || !reflect.DeepEqual(*decodedEv.Gamepad, report) {
		t.Fatalf("JSON roundtrip = %+v, want %+v", decodedEv.Gamepad, report)
	}

	// MockGamepadBackend lifecycle & error injection.
	backend := NewMockGamepadBackend()
	if backend.Name() != "mock" {
		t.Fatalf("backend.Name = %q, want mock", backend.Name())
	}
	if err := backend.Submit(report); err == nil {
		t.Fatal("expected Submit before Open to fail")
	}
	if err := backend.Open(1); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !backend.IsOpen() || backend.Index() != 1 {
		t.Fatalf("backend open=%v index=%d", backend.IsOpen(), backend.Index())
	}
	if err := backend.Submit(report); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if last, ok := backend.LastReport(); !ok || !reflect.DeepEqual(last, report) {
		t.Fatalf("LastReport = (%+v, %v), want %+v", last, ok, report)
	}
	backend.SetSubmitError(errors.New("vigem disconnected"))
	if err := backend.Submit(report); err == nil {
		t.Fatal("expected injected Submit error")
	}
	if err := backend.Close(); err != nil || backend.IsOpen() {
		t.Fatalf("Close failed: err=%v isOpen=%v", err, backend.IsOpen())
	}

	// MockGamepadReader lifecycle & polling.
	reader := NewMockGamepadReader(report)
	got, err := reader.Poll()
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], report) {
		t.Fatalf("reader.Poll = (%+v, %v)", got, err)
	}
	reader.SetError(errors.New("xinput timeout"))
	if _, err := reader.Poll(); err == nil {
		t.Fatal("expected injected Poll error")
	}
	reader.SetError(nil)
	reader.SetReports()
	if empty, err := reader.Poll(); err != nil || len(empty) != 0 {
		t.Fatalf("empty Poll = (%+v, %v)", empty, err)
	}
	if err := reader.Close(); err != nil || !reader.IsClosed() {
		t.Fatalf("reader.Close failed: err=%v closed=%v", err, reader.IsClosed())
	}

	wantSupported := runtime.GOOS == "windows" || runtime.GOOS == "linux"
	if got := GamepadInjectionSupported(); got != wantSupported {
		t.Fatalf("GamepadInjectionSupported() on %s = %v, want %v", runtime.GOOS, got, wantSupported)
	}
}
