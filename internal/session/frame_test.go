package session

import "testing"

func TestFrameRoundTrip(t *testing.T) {
	payload := []byte("input-data")
	frame := EncodeFrame(FrameInput, payload)
	kind, decoded, err := DecodeFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	if kind != FrameInput || string(decoded) != string(payload) {
		t.Fatalf("kind=%d payload=%q", kind, decoded)
	}
	if _, _, err := DecodeFrame([]byte{1, 2}); err == nil {
		t.Fatal("expected short frame error")
	}
}
