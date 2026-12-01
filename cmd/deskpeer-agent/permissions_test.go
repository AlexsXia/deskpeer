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
	s.paused.Store(true)
	if s.inputAllowed("key") {
		t.Fatal("paused session must block keyboard input")
	}
	s.paused.Store(false)
	if !s.inputAllowed("key") {
		t.Fatal("resumed session should allow keyboard input again")
	}
}
