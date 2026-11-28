package capture

import "testing"

func TestSelectMonitorByID(t *testing.T) {
	monitors := []Monitor{
		{ID: 0, Name: "Primary", Primary: true},
		{ID: 1, Name: "Secondary"},
	}
	monitor, err := SelectMonitor(monitors, 1)
	if err != nil || monitor.Name != "Secondary" {
		t.Fatalf("monitor=%#v err=%v", monitor, err)
	}
	if _, err := SelectMonitor(monitors, 9); err == nil {
		t.Fatal("invalid monitor ID was accepted")
	}
}
