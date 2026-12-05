package main

import "strings"

const (
	desktopDecoderModeAuto     = "auto"
	desktopDecoderModeHardware = "hardware"
	desktopDecoderModeSoftware = "software"
)

func normalizeDesktopDecoderMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case desktopDecoderModeHardware:
		return desktopDecoderModeHardware
	case desktopDecoderModeSoftware:
		return desktopDecoderModeSoftware
	default:
		return desktopDecoderModeAuto
	}
}

func desktopDecoderModeChoices(hasHardware bool) []string {
	if hasHardware {
		return []string{desktopDecoderModeAuto, desktopDecoderModeHardware, desktopDecoderModeSoftware}
	}
	return []string{desktopDecoderModeAuto, desktopDecoderModeSoftware}
}

func desktopDecoderModeChoiceIndex(value string, choices []string) int {
	mode := normalizeDesktopDecoderMode(value)
	for index, choice := range choices {
		if choice == mode {
			return index
		}
	}
	return 0
}

// resolveDesktopDecoderBackend turns the user's mode into a concrete FFmpeg
// backend. Hardware mode never silently falls through to CPU decoding.
func resolveDesktopDecoderBackend(mode string, blocked bool, hardwareDevice string, hardwareAvailable bool) (string, bool) {
	mode = normalizeDesktopDecoderMode(mode)
	hardwareDevice = strings.TrimSpace(hardwareDevice)
	if mode == desktopDecoderModeSoftware {
		return "", true
	}
	if !blocked && hardwareAvailable && hardwareDevice != "" {
		return hardwareDevice, true
	}
	if mode == desktopDecoderModeHardware {
		return "", false
	}
	return "", true
}
