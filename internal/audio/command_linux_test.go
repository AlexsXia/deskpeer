package audio

import "testing"

func TestPulseHelpers(t *testing.T) {
	out := "Server Name: PulseAudio\nDefault Sink: alsa_output.pci-0000_00_1f.3.analog-stereo\nDefault Source: input\n"
	if got := parsePactlDefaultSink(out); got != "alsa_output.pci-0000_00_1f.3.analog-stereo" {
		t.Fatalf("sink = %q", got)
	}
	if got := pulseMonitorSource("sink"); got != "sink.monitor" {
		t.Fatalf("monitor = %q", got)
	}
	if got := pulseMonitorSource("sink.monitor"); got != "sink.monitor" {
		t.Fatalf("monitor passthrough = %q", got)
	}
	args := paPlaybackArgs(48000, 2)
	if len(args) != 5 || args[0] != "--raw" || args[1] != "--format=s16le" || args[2] != "--latency-msec=20" || args[3] != "--rate=48000" || args[4] != "--channels=2" {
		t.Fatalf("args = %#v", args)
	}
}
