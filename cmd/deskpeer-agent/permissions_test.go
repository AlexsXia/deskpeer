package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestLiveSessionInputPermissions(t *testing.T) {
	s := &liveSession{permissions: protocol.Permissions{Screen: true, Keyboard: true}}
	if s.inputAllowed("mouse") {
		t.Fatal("mouse should be denied")
	}
	if !s.inputAllowed("key") || !s.inputAllowed("text") {
		t.Fatal("keyboard and text input should be allowed")
	}
	if !s.inputAllowed("unknown") {
		t.Fatal("unknown event types should remain handled elsewhere")
	}
}
