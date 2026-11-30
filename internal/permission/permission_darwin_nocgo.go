//go:build darwin && !cgo

package permission

func Check() Snapshot {
	return Snapshot{
		ScreenRecording: StatusUnsupported,
		Accessibility:   StatusUnsupported,
		Microphone:      StatusUnsupported,
	}
}

func RequestScreenRecording() Status { return StatusUnsupported }
func RequestAccessibility() Status   { return StatusUnsupported }
func RequestMicrophone() Status      { return StatusUnsupported }

func openSettings(Kind) error { return ErrSettingsUnavailable }
