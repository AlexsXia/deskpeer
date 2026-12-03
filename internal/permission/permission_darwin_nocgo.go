//go:build darwin && !cgo

package permission

func Check() Snapshot {
	return Snapshot{
		ScreenRecording: StatusUnsupported,
		Accessibility:   StatusUnsupported,
		Microphone:      StatusUnsupported,
		InputMonitoring: StatusUnsupported,
		FullDiskAccess:  StatusUnsupported,
	}
}

func RequestScreenRecording() Status { return StatusUnsupported }
func RequestAccessibility() Status   { return StatusUnsupported }
func RequestInputMonitoring() Status { return StatusUnsupported }
func RequestMicrophone() Status      { return StatusUnsupported }

func bundleIdentifier() string { return "" }
func ResetAccess(Kind) error   { return ErrPermissionRepairUnavailable }

func openSettings(Kind) error { return ErrSettingsUnavailable }
