package session

import (
	"bytes"
	"testing"
	"time"
)

func TestScreenFrameRoundTrip(t *testing.T) {
	payload := []byte{0xff, 0xd8, 0xff, 0xd9}
	now := time.UnixMilli(1795859000123)
	packet := EncodeScreenFrame(7, now, 2, 2560, 1440, payload)
	header, decoded, err := DecodeScreenFrame(packet)
	if err != nil {
		t.Fatal(err)
	}
	if header.Sequence != 7 || header.CapturedMS != 1795859000123 || header.Width != 2560 || header.Height != 1440 || header.MonitorID != 2 {
		t.Fatalf("unexpected header: %#v", header)
	}
	if !bytes.Equal(decoded, payload) {
		t.Fatalf("payload = %v", decoded)
	}
}

func TestScreenFrameRejectsInvalid(t *testing.T) {
	if _, _, err := DecodeScreenFrame([]byte("short")); err == nil {
		t.Fatal("expected short frame error")
	}
	packet := EncodeScreenFrame(1, time.Now(), 0, 1, 1, []byte{1})
	packet[0] = 'X'
	if _, _, err := DecodeScreenFrame(packet); err == nil {
		t.Fatal("expected magic error")
	}
}
