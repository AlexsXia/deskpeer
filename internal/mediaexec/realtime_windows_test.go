//go:build windows

package mediaexec

import (
	"os/exec"
	"testing"
)

// TestSetProcessInformationPowerThrottlingOnRealProcesses exercises the real
// Win32 call on this process and on a started child, which is what the agent
// encoder and controller decoder ffmpeg.exe children receive.
func TestSetProcessInformationPowerThrottlingOnRealProcesses(t *testing.T) {
	if err := applyStates(realtimeOptOutStates(), setCurrentProcessPowerThrottling); err != nil {
		t.Fatalf("current process opt-out failed: %v", err)
	}
	if err := setCurrentProcessPowerThrottling(realtimeReleaseState()); err != nil {
		t.Fatalf("current process release failed: %v", err)
	}
	cmd := exec.Command("cmd.exe", "/c", "ping", "-n", "3", "127.0.0.1")
	ConfigureProcess(cmd)
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper child: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if err := MarkRealtimeChild(cmd); err != nil {
		t.Fatalf("child opt-out failed: %v", err)
	}
}
