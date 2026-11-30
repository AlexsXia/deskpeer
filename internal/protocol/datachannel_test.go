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
