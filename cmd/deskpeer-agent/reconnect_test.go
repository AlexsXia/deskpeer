package main

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestNextSignalBackoff(t *testing.T) {
	short := 5 * time.Second
	stable := 45 * time.Second
	plainErr := errors.New("eof")
	conflictErr := fmt.Errorf("read failed: %w", websocket.CloseError{Code: websocket.StatusPolicyViolation, Reason: "device connected elsewhere"})

	if got, conflict := nextSignalBackoff(time.Second, short, plainErr); conflict || got != 2*time.Second {
		t.Fatalf("short disconnect = (%v, %t), want (2s, false)", got, conflict)
	}
	if got, conflict := nextSignalBackoff(16*time.Second, short, plainErr); conflict || got != 30*time.Second {
		t.Fatalf("capped disconnect = (%v, %t), want (30s, false)", got, conflict)
	}
	if got, conflict := nextSignalBackoff(16*time.Second, stable, plainErr); conflict || got != time.Second {
		t.Fatalf("stable disconnect = (%v, %t), want (1s, false)", got, conflict)
	}

	b := time.Second
	for _, want := range []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second, 60 * time.Second} {
		var conflict bool
		b, conflict = nextSignalBackoff(b, stable, conflictErr)
		if !conflict || b != want {
			t.Fatalf("conflict progression got (%v, %t), want (%v, true)", b, conflict, want)
		}
	}
}
