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

func TestEligibleForSilentP2PRetry(t *testing.T) {
	baseApp := func() *app {
		a := &app{}
		a.user.ID = "user-1"
		return a
	}
	cases := []struct {
		name  string
		setup func() *controllerSession
		want  bool
	}{
		{
			name: "trusted_first_attempt_with_answer",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true}
			},
			want: true,
		},
		{
			name: "unattended_first_attempt_with_answer",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeUnattended, remoteDescriptionReady: true}
			},
			want: true,
		},
		{
			name: "second_attempt_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true, p2pRetryAttempt: 1}
			},
			want: false,
		},
		{
			name: "attended_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeAttended, remoteDescriptionReady: true}
			},
			want: false,
		},
		{
			name: "guest_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, guestMode: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true}
			},
			want: false,
		},
		{
			name: "guest_attended_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: &app{}, p2pOnly: true, guestMode: true, requestMode: protocol.SessionModeAttended, remoteDescriptionReady: true}
			},
			want: false,
		},
		{
			name: "guest_unattended_allowed",
			setup: func() *controllerSession {
				return &controllerSession{app: &app{}, p2pOnly: true, guestMode: true, requestMode: protocol.SessionModeUnattended, remoteDescriptionReady: true}
			},
			want: true,
		},
		{
			name: "turn_mode_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: false, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true}
			},
			want: false,
		},
		{
			name: "no_answer_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: false}
			},
			want: false,
		},
		{
			name: "already_connected_blocked",
			setup: func() *controllerSession {
				cs := &controllerSession{app: baseApp(), p2pOnly: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true}
				cs.mediaConnected.Store(true)
				return cs
			},
			want: false,
		},
		{
			name: "unauthenticated_test_app_blocked",
			setup: func() *controllerSession {
				return &controllerSession{app: &app{}, p2pOnly: true, requestMode: protocol.SessionModeTrusted, remoteDescriptionReady: true}
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.setup().eligibleForSilentP2PRetry(); got != tc.want {
				t.Fatalf("eligibleForSilentP2PRetry() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEndActiveSessionWithNoticePreventsSilentDisappear(t *testing.T) {
	originalLocale := appLocale
	appLocale = func() string { return "en" }
	t.Cleanup(func() { appLocale = originalLocale })

	a := &app{}
	cs := &controllerSession{app: a, id: "sess-unexpected-close", done: make(chan struct{})}
	a.session = cs

	cs.endActiveSessionWithNotice("Remote connection closed unexpectedly.", "Connection lost", "Connection lost")
	if a.session != nil {
		t.Fatal("expected session to be closed")
	}
	if a.err != "Remote connection closed unexpectedly." {
		t.Fatalf("app.err = %q, want non-empty disconnect notice", a.err)
	}
	if a.status != "Connection lost" {
		t.Fatalf("app.status = %q, want Connection lost", a.status)
	}

	if got := formatP2PNetDiag("symmetric-random", "cone", 1, 2); got != " [NAT: local=symmetric-random, remote=cone; srflx: local=1, remote=2]" {
		t.Fatalf("formatP2PNetDiag = %q", got)
	}
	if got := formatP2PNetDiag("", "", 0, 0); got != "" {
		t.Fatalf("empty formatP2PNetDiag = %q, want empty", got)
	}
}
