package protocol

import (
	"encoding/json"
	"testing"
)

func TestControlErrorCodeRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:    ControlError,
		Code:    ErrorCodeScreenPermission,
		Message: "permission required",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != ControlError || got.Code != ErrorCodeScreenPermission {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestControlVideoCodecRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:      ControlVideoStatus,
		Transport: "vp8-rtp",
		Codec:     VideoCodecVP8,
		Codecs:    []VideoCodec{VideoCodecVP9, VideoCodecVP8},
		Video:     &VideoSettings{FPS: 60, Width: 1920, Height: 1080, Codec: VideoCodecVP8},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Codec != VideoCodecVP8 || len(got.Codecs) != 2 || got.Video == nil || got.Video.Codec != VideoCodecVP8 {
		t.Fatalf("decoded = %#v", got)
	}
}

func TestControlCursorRoundTrip(t *testing.T) {
	payload, err := json.Marshal(ControlMessage{
		Type:   ControlCursor,
		Cursor: "resize-nwse",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got ControlMessage
	if err := json.Unmarshal(payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != ControlCursor || got.Cursor != "resize-nwse" {
		t.Fatalf("decoded = %#v", got)
	}
}
