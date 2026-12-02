package audio

import (
	"strconv"
	"strings"
)

func parsePactlDefaultSink(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if value, ok := strings.CutPrefix(line, "Default Sink:"); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func pulseMonitorSource(sink string) string {
	sink = strings.TrimSpace(sink)
	if sink == "" {
		return ""
	}
	if strings.HasSuffix(sink, ".monitor") {
		return sink
	}
	return sink + ".monitor"
}

func paPlaybackArgs(sampleRate uint32, channels uint8) []string {
	return []string{
		"--raw",
		"--format=s16le",
		"--latency-msec=20",
		"--rate=" + strconv.FormatUint(uint64(sampleRate), 10),
		"--channels=" + strconv.FormatUint(uint64(channels), 10),
	}
}
