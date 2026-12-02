package main

import (
	"path/filepath"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/hostsession"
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

func TestLivePermissionUpdatesAndIntersect(t *testing.T) {
	req := protocol.Permissions{Mouse: false, Keyboard: true, Files: false, Clipboard: true}
	merged := intersectPermissions(protocol.DefaultAttendedPermissions(), &req)
	if !merged.Screen || merged.Mouse || !merged.Keyboard || merged.Files || !merged.Clipboard {
		t.Fatalf("unexpected intersected permissions: %+v", merged)
	}

	dir := t.TempDir()
	a := &agent{
		hostStatePath: filepath.Join(dir, "host-session.json"),
		pending:       make(map[string]*pendingApproval),
	}
	s := &liveSession{
		agent:       a,
		id:          "sess-live-1",
		permissions: protocol.Permissions{Screen: true},
		done:        make(chan struct{}),
	}
	a.current = s
	a.updateHostPermissions("sess-live-1", protocol.Permissions{Mouse: true, Keyboard: true, Clipboard: true, Files: true})
	if !s.currentPermissions().Mouse || !s.currentPermissions().Clipboard {
		t.Fatalf("live re-grant failed: %+v", s.currentPermissions())
	}
	s.localPriority.Store(true)
	s.localPreemptUntil.Store(time.Now().Add(time.Second).UnixMilli())
	if s.inputAllowed("mouse") || s.inputAllowed("key") {
		t.Fatal("localPriority preemption window should block remote input")
	}

	_ = hostsession.SaveState(a.hostStatePath, hostsession.State{SessionID: "sess-live-1", Active: true})
	a.sessionClosed(s)
}
