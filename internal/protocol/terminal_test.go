package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestTerminalMessageEncodingAndSizeClamping(t *testing.T) {
	c, r := ClampTerminalSize(0, 0)
	if c != TerminalDefaultCols || r != TerminalDefaultRows {
		t.Fatalf("default size = (%d,%d), want (%d,%d)", c, r, TerminalDefaultCols, TerminalDefaultRows)
	}
	c, r = ClampTerminalSize(5, 999)
	if c != TerminalMinCols || r != TerminalMaxRows {
		t.Fatalf("clamped size = (%d,%d), want (%d,%d)", c, r, TerminalMinCols, TerminalMaxRows)
	}

	raw := []byte("\x1b[32mhello\x1b[0m\r\n\x03")
	msg := TerminalMessage{
		Type: TerminalMsgOutput,
		Data: EncodeTerminalData(raw),
	}
	wire, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var decoded TerminalMessage
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	got, err := DecodeTerminalData(decoded.Data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatalf("decoded = %q, want %q", got, raw)
	}

	oversize := EncodeTerminalData(make([]byte, TerminalMaxChunk+10))
	if _, err := DecodeTerminalData(oversize); err == nil {
		t.Fatal("expected error for oversized terminal chunk")
	}
}

func TestSessionAcceptHeadlessOmitemptyBackCompat(t *testing.T) {
	legacy := SessionAcceptPayload{Accepted: true}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("headless")) {
		t.Fatalf("non-headless accept should omit headless field: %s", raw)
	}
	headless := SessionAcceptPayload{Accepted: true, Headless: true}
	raw, err = json.Marshal(headless)
	if err != nil {
		t.Fatal(err)
	}
	var parsed SessionAcceptPayload
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if !parsed.Headless {
		t.Fatalf("expected Headless=true, got %+v", parsed)
	}
}
