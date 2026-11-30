package main

import (
	"sync"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/client"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
)

func TestNegotiationTimeoutDistinguishesAnswerVsICE(t *testing.T) {
	originalLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = originalLocale })

	for _, tc := range []struct {
		name      string
		hasAnswer bool
	}{
		{name: "no_answer", hasAnswer: false},
		{name: "ice_timeout", hasAnswer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			a := &app{}
			cs := &controllerSession{app: a, id: "sess-" + tc.name, remoteDescriptionReady: tc.hasAnswer, done: make(chan struct{})}
			a.session = cs
			done := make(chan struct{})
			origTimer := time.AfterFunc
			_ = origTimer

			cs.mu.Lock()
			cs.negotiationTimer = time.AfterFunc(15*time.Millisecond, func() {
				mu.Lock()
				defer mu.Unlock()
				cs.handleNegotiationTimeout()
				close(done)
			})
			cs.mu.Unlock()

			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for negotiation timeout handler")
			}

			mu.Lock()
			gotErr := a.err
			gotSession := a.session
			mu.Unlock()
			want := negotiationTimeoutReason(tc.hasAnswer)
			if gotErr != want {
				t.Fatalf("timeout err = %q, want %q", gotErr, want)
			}
			if gotSession != nil {
				t.Fatal("session was not closed on timeout")
			}
		})
	}
}

func TestHandleSignalAnswerReturnsErrorOnInvalidSDP(t *testing.T) {
	peer, err := session.New(client.ICECredentials{})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	cs := &controllerSession{peer: peer, id: "sess-bad-sdp"}
	env, err := protocol.NewEnvelope(protocol.TypeSignalAnswer, "sess-bad-sdp", "target-1", "controller-1", protocol.SignalPayload{
		Type: "answer",
		SDP:  "not-a-valid-sdp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.handleSignalAnswer(env); err == nil {
		t.Fatal("expected handleSignalAnswer to return an error on invalid SDP")
	}
}
