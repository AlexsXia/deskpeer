package mediaexec

import (
	"errors"
	"os/exec"
	"testing"
	"unsafe"
)

// TestRealtimeOptOutStateMatchesWin32Contract pins the PROCESS_POWER_THROTTLING_STATE
// layout and the documented opt-out encoding: the flag set in ControlMask and
// cleared in StateMask means "never throttle" (HighQoS / always honor timer
// resolution), while ControlMask 0 hands control back to the system.
func TestRealtimeOptOutStateMatchesWin32Contract(t *testing.T) {
	if got := unsafe.Sizeof(powerThrottlingState{}); got != processPowerThrottlingStateStructBytes {
		t.Fatalf("PROCESS_POWER_THROTTLING_STATE size = %d, want %d", got, processPowerThrottlingStateStructBytes)
	}
	states := realtimeOptOutStates()
	if len(states) != 2 {
		t.Fatalf("opt-out states = %d, want Windows 11 + Windows 10 fallback", len(states))
	}
	if states[0].Version != 1 || states[0].ControlMask != 0x5 || states[0].StateMask != 0 {
		t.Fatalf("Windows 11 opt-out state = %+v, want {1 0x5 0} (EXECUTION_SPEED|IGNORE_TIMER_RESOLUTION off)", states[0])
	}
	if states[1].Version != 1 || states[1].ControlMask != 0x1 || states[1].StateMask != 0 {
		t.Fatalf("Windows 10 fallback state = %+v, want {1 0x1 0}", states[1])
	}
	if rel := realtimeReleaseState(); rel.ControlMask != 0 || rel.StateMask != 0 || rel.Version != 1 {
		t.Fatalf("release state = %+v, want system-managed {1 0 0}", rel)
	}
}

func TestApplyStatesFallsBackWhenWindows11FlagRejected(t *testing.T) {
	var tried []uint32
	err := applyStates(realtimeOptOutStates(), func(st powerThrottlingState) error {
		tried = append(tried, st.ControlMask)
		if st.ControlMask&processPowerThrottlingIgnoreTimerRes != 0 {
			return errors.New("ERROR_INVALID_PARAMETER")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("applyStates returned %v, want EcoQoS-only fallback to succeed", err)
	}
	if len(tried) != 2 || tried[0] != 0x5 || tried[1] != 0x1 {
		t.Fatalf("tried control masks %v, want [0x5 0x1]", tried)
	}
	allFail := applyStates(realtimeOptOutStates(), func(powerThrottlingState) error { return errors.New("denied") })
	if allFail == nil {
		t.Fatal("applyStates must surface an error when every state is rejected")
	}
}

// TestRealtimeRefcountOptsOutOnceAndReleasesAfterLastLoop proves overlapping
// encoder/decoder loops keep the process opted out until the last one ends and
// that double release never underflows (which would re-enable throttling while
// another session still streams).
func TestRealtimeRefcountOptsOutOnceAndReleasesAfterLastLoop(t *testing.T) {
	var calls []powerThrottlingState
	r := &realtimeRefcount{set: func(st powerThrottlingState) error {
		calls = append(calls, st)
		return nil
	}}
	releaseA := r.begin()
	releaseB := r.begin()
	if len(calls) != 1 || calls[0].ControlMask != realtimeOptOutControlMask {
		t.Fatalf("calls after two begins = %+v, want a single opt-out", calls)
	}
	releaseA()
	releaseA()
	if len(calls) != 1 {
		t.Fatalf("released while another loop is active: %+v", calls)
	}
	releaseB()
	if len(calls) != 2 || calls[1] != realtimeReleaseState() {
		t.Fatalf("calls after last release = %+v, want trailing system-managed release", calls)
	}
	releaseB()
	if len(calls) != 2 {
		t.Fatalf("idempotent release issued extra calls: %+v", calls)
	}
	again := r.begin()
	if len(calls) != 3 || calls[2].ControlMask != realtimeOptOutControlMask {
		t.Fatalf("new session after release did not opt out again: %+v", calls)
	}
	again()
}

func TestMarkRealtimeChildIgnoresUnstartedCommands(t *testing.T) {
	if err := MarkRealtimeChild(nil); err != nil {
		t.Fatalf("nil cmd: %v", err)
	}
	if err := MarkRealtimeChild(exec.Command("ffmpeg")); err != nil {
		t.Fatalf("unstarted cmd: %v", err)
	}
	release := BeginRealtimeMedia()
	release()
	release()
}
