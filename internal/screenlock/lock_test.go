package screenlock

import "testing"

func TestErrUnsupportedNonNil(t *testing.T) {
	if ErrUnsupported == nil {
		t.Fatal("ErrUnsupported must not be nil")
	}
	// Verify Lock symbol compiles against the platform implementation without
	// invoking an actual OS lock on the developer workstation.
	var fn func() error = Lock
	if fn == nil {
		t.Fatal("Lock function must not be nil")
	}
}
