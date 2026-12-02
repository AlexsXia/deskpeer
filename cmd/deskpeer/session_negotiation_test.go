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
		name       string
		hasAnswer  bool
		p2pOnly    bool
		forceRelay bool
	}{
		{name: "no_answer", hasAnswer: false, p2pOnly: true},
		{name: "ice_timeout_p2p", hasAnswer: true, p2pOnly: true},
		{name: "ice_timeout_turn", hasAnswer: true, forceRelay: true},
		{name: "ice_timeout_auto", hasAnswer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			a := &app{}
			cs := &controllerSession{
				app:                    a,
				id:                     "sess-" + tc.name,
				remoteDescriptionReady: tc.hasAnswer,
				p2pOnly:                tc.p2pOnly,
				forceRelay:             tc.forceRelay,
				done:                   make(chan struct{}),
			}
			a.session = cs
			done := make(chan struct{})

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
			want := negotiationTimeoutReason(tc.hasAnswer, tc.p2pOnly, tc.forceRelay)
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

func TestFormatNegotiationTimeoutReasonDiagnostics(t *testing.T) {
	originalLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = originalLocale })

	base := negotiationTimeoutReason(true, true, false)
	if got := formatNegotiationTimeoutReason(true, true, false, "", "", 0, 0); got != base {
		t.Fatalf("empty diagnostics = %q, want %q", got, base)
	}

	withDiag := formatNegotiationTimeoutReason(true, true, false, "cone", "symmetric-random", 1, 1)
	want := base + " [NAT: local=cone, remote=symmetric-random; srflx: local=1, remote=1]"
	if withDiag != want {
		t.Fatalf("with diagnostics = %q, want %q", withDiag, want)
	}
}
