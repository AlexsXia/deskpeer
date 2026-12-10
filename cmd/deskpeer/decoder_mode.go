package main

import "strings"

const (
	desktopDecoderModeAuto     = "auto" // legacy wire/storage alias normalized to hardware
	desktopDecoderModeHardware = "hardware"
	desktopDecoderModeSoftware = "software"
)

// normalizeDesktopDecoderMode normalizes stored or runtime decoder preferences
// to the two concrete user modes: Hardware (default) and Software.
func normalizeDesktopDecoderMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case desktopDecoderModeSoftware:
		return desktopDecoderModeSoftware
	default:
		return desktopDecoderModeHardware
	}
}

// desktopDecoderModeChoices always exposes both Hardware and Software in fixed
// order; unavailable modes are rendered disabled with an explanatory reason
// rather than disappearing from the UI.
func desktopDecoderModeChoices(_ bool) []string {
	return []string{desktopDecoderModeHardware, desktopDecoderModeSoftware}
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

// resolveDesktopDecoderBackend resolves the concrete hardware device (or ""
// for software decode) when the caller has already verified stream compatibility.
func resolveDesktopDecoderBackend(mode string, blocked bool, hardwareDevice string, hardwareAvailable bool) (string, bool) {
	mode = normalizeDesktopDecoderMode(mode)
	hardwareDevice = strings.TrimSpace(hardwareDevice)
	if mode == desktopDecoderModeSoftware {
		return "", true
	}
	if !blocked && hardwareAvailable && hardwareDevice != "" {
		return hardwareDevice, true
	}
	return "", false
}
