package audio

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

func darwinAudioInputSpec(source Source) (string, error) {
	value := ""
	if source == SourceSystem {
		value = strings.TrimSpace(os.Getenv("DESKPEER_DARWIN_SYSTEM_AUDIO_INPUT"))
		if value == "" {
			return "", errors.New("macOS system audio needs DESKPEER_DARWIN_SYSTEM_AUDIO_INPUT set to an AVFoundation audio device index")
		}
	} else {
		value = strings.TrimSpace(os.Getenv("DESKPEER_DARWIN_MIC_INPUT"))
		if value == "" {
			value = "0"
		}
	}
	if !strings.HasPrefix(value, ":") {
		value = ":" + value
	}
	return value, nil
}

func darwinFFmpegCaptureArgs(inputSpec string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-fflags", "nobuffer",
		"-f", "avfoundation", "-i", inputSpec,
		"-vn", "-ac", "2", "-ar", "48000", "-flush_packets", "1", "-f", "s16le", "-",
	}
}

func darwinFFplayArgs(sampleRate uint32, channels uint8) []string {
	layout := "mono"
	if channels == 2 {
		layout = "stereo"
	}
	return []string{
		"-hide_banner", "-loglevel", "error", "-nodisp", "-autoexit",
		"-fflags", "nobuffer", "-flags", "low_delay", "-probesize", "32", "-analyzeduration", "0",
		"-f", "s16le", "-ar", strconv.FormatUint(uint64(sampleRate), 10),
		"-ch_layout", layout, "-i", "pipe:0",
	}
}
