package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/input"
	"syngnat.top/deskpeer/internal/protocol"
)

type spySystemActionInjector struct {
	actions []string
	err     error
}

func (s *spySystemActionInjector) Inject(input.Event) error { return nil }

func (s *spySystemActionInjector) PerformSystemAction(action string) error {
	s.actions = append(s.actions, action)
	return s.err
}

func TestLiveSessionHandleSystemActionPermissionsAndPause(t *testing.T) {
	spy := &spySystemActionInjector{}
	a := &agent{injector: spy, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	s := &liveSession{
		agent:       a,
		permissions: protocol.Permissions{Screen: true, Keyboard: false},
		done:        make(chan struct{}),
	}

	sendAction := func(action string) {
		raw, err := json.Marshal(protocol.ControlMessage{
			Type:   protocol.ControlSystemAction,
			Action: action,
		})
		if err != nil {
			t.Fatal(err)
		}
		s.handleControl(raw)
	}

	// Keyboard permission denied -> blocked.
	sendAction(protocol.SystemActionShowAllWindows)
	if len(spy.actions) != 0 {
		t.Fatalf("expected action blocked when keyboard permission is false, got %#v", spy.actions)
	}

	// Grant keyboard permission -> allowed.
	s.permissions.Keyboard = true
	sendAction(protocol.SystemActionShowAllWindows)
	sendAction(protocol.SystemActionShowDesktop)
	if !reflect.DeepEqual(spy.actions, []string{protocol.SystemActionShowAllWindows, protocol.SystemActionShowDesktop}) {
		t.Fatalf("performed actions = %#v, want [show_all_windows show_desktop]", spy.actions)
	}

	// Paused by host -> blocked.
	s.paused.Store(true)
	sendAction(protocol.SystemActionShowDesktop)
	if len(spy.actions) != 2 {
		t.Fatalf("expected paused session to block system action, got %#v", spy.actions)
	}
	s.paused.Store(false)

	// Unknown action -> ignored safely.
	sendAction("reboot_host")
	if len(spy.actions) != 2 {
		t.Fatalf("expected unknown system action ignored, got %#v", spy.actions)
	}

	// Local input preemption -> blocked.
	s.localPriority.Store(true)
	s.localPreemptUntil.Store(time.Now().Add(time.Second).UnixMilli())
	sendAction(protocol.SystemActionShowAllWindows)
	if len(spy.actions) != 2 {
		t.Fatalf("expected local priority preemption to block system action, got %#v", spy.actions)
	}

	// Error returned by injector does not panic when control channel is absent.
	s.localPriority.Store(false)
	spy.err = errors.New("boom")
	sendAction(protocol.SystemActionShowDesktop)
	if len(spy.actions) != 3 {
		t.Fatalf("expected action attempted before error reporting, got %#v", spy.actions)
	}
}

func TestLiveSessionSendPermissionsAdvertisesSystemActions(t *testing.T) {
	dc, msgs := newConnectedControlPair(t)
	s := &liveSession{
		permissions: protocol.AllPermissions(),
		done:        make(chan struct{}),
	}
	s.channels.Control = dc
	s.sendPermissions()

	select {
	case msg := <-msgs:
		if msg.Type != protocol.ControlPermissions {
			t.Fatalf("msg.Type = %q, want %q", msg.Type, protocol.ControlPermissions)
		}
		if !reflect.DeepEqual(msg.SystemActions, protocol.SupportedSystemActions()) {
			t.Fatalf("msg.SystemActions = %#v, want %#v", msg.SystemActions, protocol.SupportedSystemActions())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for permissions control message")
	}
}
