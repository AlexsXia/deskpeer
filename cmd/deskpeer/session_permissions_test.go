package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/protocol"
)

func TestControllerInputPermissions(t *testing.T) {
	cs := &controllerSession{permissions: protocol.Permissions{Screen: true, Mouse: false, Keyboard: true}}
	if cs.inputAllowed("mouse") {
		t.Fatal("mouse should be denied")
	}
	if !cs.inputAllowed("key") || !cs.inputAllowed("text") {
		t.Fatal("keyboard and text input should be allowed")
	}
	cs.setPermissions(protocol.Permissions{Screen: true, Mouse: true})
	if !cs.inputAllowed("mouse") || cs.inputAllowed("key") {
		t.Fatal("updated permissions were not applied")
	}
}
