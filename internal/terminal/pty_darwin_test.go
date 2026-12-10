//go:build darwin

package terminal

import (
	"strings"
	"testing"
	"time"
)

// TestDarwinPTYRetainsOutputAcrossMasterPumpStall reproduces the CI failure on
// overloaded macOS runners where Go scheduler contention delays the master PTY
// pump goroutine beyond XNU's ~600ms ptsclose()/ttywait() timeout after a
// short-lived direct command exits.
func TestDarwinPTYRetainsOutputAcrossMasterPumpStall(t *testing.T) {
	prev := testDarwinPumpBeforeReadHook
	testDarwinPumpBeforeReadHook = func() {
		time.Sleep(750 * time.Millisecond)
	}
	defer func() {
		testDarwinPumpBeforeReadHook = prev
	}()

	sess, err := Start(Options{
		Command:              "/usr/bin/printf",
		Args:                 []string{"%s|%s\n", "arg1; echo INJECTED", "$(id)"},
		DisableShellFallback: true,
		Cols:                 80,
		Rows:                 24,
	})
	if err != nil {
		t.Fatalf("Start direct command failed: %v", err)
	}
	defer sess.Close()

	var out strings.Builder
	buf := make([]byte, 1024)
	for {
		n, rerr := sess.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if rerr != nil {
			break
		}
	}
	code, werr := sess.Wait()
	if werr != nil || code != 0 {
		t.Fatalf("Wait() = (%d, %v), want (0, nil)", code, werr)
	}
	got := out.String()
	if !strings.Contains(got, "arg1; echo INJECTED|$(id)") {
		t.Fatalf("expected literal argv output without shell expansion across 750ms pump stall, got %q", got)
	}
}
