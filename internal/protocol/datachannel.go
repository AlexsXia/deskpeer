package protocol

const (
	DataChannelControl     = "control"
	DataChannelInput       = "input"
	DataChannelPointer     = "pointer"
	DataChannelClipboard   = "clipboard"
	DataChannelFiles       = "files"
	DataChannelFS          = "fs"
	DataChannelAudioSystem = "audio-system"
	DataChannelAudioMic    = "audio-mic"
	DataChannelTerminal    = "terminal"
	DataChannelAgent       = "agent"
)

type ControlType string

type ErrorCode string

const (
	ControlMonitors       ControlType = "monitors"
	ControlSelectMonitor  ControlType = "monitor.select"
	ControlClipboardState ControlType = "clipboard.state"
	ControlAudioSystem    ControlType = "audio.system"
	ControlAudioMic       ControlType = "audio.mic"
	ControlPermissions    ControlType = "permissions"
	ControlVideo          ControlType = "video.settings"
	ControlVideoStatus    ControlType = "video.status"
	ControlVideoFallback  ControlType = "video.fallback"
	ControlVideoStop      ControlType = "video.stop"
	ControlVideoPause     ControlType = "video.pause"
	ControlCursor         ControlType = "cursor.shape"
	ControlFileProgress   ControlType = "file.progress"
	ControlSystemAction   ControlType = "system.action"
	ControlScreenOff      ControlType = "screen.off"
	ControlTerminalMode   ControlType = "terminal.mode"
	ControlAgentMode      ControlType = "agent.mode"
	ControlFilesMode      ControlType = "files.mode"
	ControlError          ControlType = "error"
)

const (
	SystemActionShowAllWindows = "show_all_windows"
	SystemActionShowDesktop    = "show_desktop"

	// Mobile host actions supported by both rootless and privileged hosts.
	SystemActionNavBack          = "nav_back"
	SystemActionNavHome          = "nav_home"
	SystemActionNavRecents       = "nav_recents"
	SystemActionNavNotifications = "nav_notifications"
	SystemActionNavQuickSettings = "nav_quick_settings"
	SystemActionScreenLock       = "screen_lock"
	SystemActionVolumeUp         = "volume_up"
	SystemActionVolumeDown       = "volume_down"

	// Mobile host actions requiring privileged (Shizuku/Root/ADB) access.
	SystemActionPowerToggle  = "power_toggle"
	SystemActionScreenWake   = "screen_wake"
	SystemActionRotateScreen = "rotate_screen"
)

func SupportedSystemActions() []string {
	return []string{
		SystemActionShowAllWindows,
		SystemActionShowDesktop,
	}
}

func SupportedMobileSystemActions(privileged bool) []string {
	actions := []string{
		SystemActionNavBack,
		SystemActionNavHome,
		SystemActionNavRecents,
		SystemActionNavNotifications,
		SystemActionNavQuickSettings,
		SystemActionScreenLock,
		SystemActionVolumeUp,
		SystemActionVolumeDown,
	}
	if privileged {
		actions = append(actions,
			SystemActionPowerToggle,
			SystemActionScreenWake,
			SystemActionRotateScreen,
		)
	}
	return actions
}

func IsValidSystemAction(action string) bool {
	switch action {
	case SystemActionShowAllWindows,
		SystemActionShowDesktop,
		SystemActionNavBack,
		SystemActionNavHome,
		SystemActionNavRecents,
		SystemActionNavNotifications,
		SystemActionNavQuickSettings,
		SystemActionScreenLock,
		SystemActionVolumeUp,
		SystemActionVolumeDown,
		SystemActionPowerToggle,
		SystemActionScreenWake,
		SystemActionRotateScreen:
		return true
	default:
		return false
	}
}

const (
	ErrorCodeScreenPermission        ErrorCode = "screen_permission_required"
	ErrorCodeAccessibilityPermission ErrorCode = "accessibility_permission_required"
	ErrorCodeScreenCapture           ErrorCode = "screen_capture_failed"
	ErrorCodeVideo                   ErrorCode = "video_failed"
	// ErrorCodeDesktopUnavailable reports a transient, recoverable desktop
	// capture interruption (e.g. Windows UAC prompt, lock screen, or
	// Ctrl+Alt+Del secure desktop switch). Controllers must keep the session
	// alive and auto-clear the warning once video frames resume.
	ErrorCodeDesktopUnavailable      ErrorCode = "desktop_unavailable"
	ErrorCodeInput                   ErrorCode = "input_failed"
	ErrorCodeInputPrivilege          ErrorCode = "input_privilege_required"
	// ErrorCodeInputSecureDesktop reports that input injection was blocked by a
	// Windows lock screen or UAC secure desktop because the remote agent is not
	// running under DeskPeer System Service (LocalSystem).
	ErrorCodeInputSecureDesktop ErrorCode = "input_secure_desktop_required"
	// ErrorCodeInputSASService: Ctrl+Alt+Del (SendSAS) only works when the
	// Windows agent runs as LocalSystem under DeskPeer System Service.
	ErrorCodeInputSASService ErrorCode = "input_sas_service_required"
	// ErrorCodePrivacyCurtainUnsupported reports a non-fatal host privacy
	// blackout refusal or safety auto-abort (for example Windows 10 < 2004,
	// non-DXGI gdigrab capture fallback, or DWM/driver black-frame masking).
	ErrorCodePrivacyCurtainUnsupported ErrorCode = "privacy_curtain_unsupported"
	ErrorCodeScreenOffUnsupported      ErrorCode = "screen_off_unsupported"
	ErrorCodeAudioCapture              ErrorCode = "audio_capture_failed"
	ErrorCodeFileTransfer              ErrorCode = "file_transfer_failed"
	ErrorCodeTerminal                  ErrorCode = "terminal_failed"
	ErrorCodeAgentCLI                  ErrorCode = "agent_cli_failed"
)

type MonitorInfo struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	RefreshRate int    `json:"refresh_rate,omitempty"`
	Primary     bool   `json:"primary"`
	Rotation    int    `json:"rotation,omitempty"`
}

type ControlMessage struct {
	Type               ControlType    `json:"type"`
	Monitors           []MonitorInfo  `json:"monitors,omitempty"`
	MonitorID          int            `json:"monitor_id,omitempty"`
	Enabled            *bool          `json:"enabled,omitempty"`
	Video              *VideoSettings `json:"video,omitempty"`
	Transport          string         `json:"transport,omitempty"`
	Relay              bool           `json:"relay,omitempty"`
	Codec              VideoCodec     `json:"codec,omitempty"`
	Codecs             []VideoCodec   `json:"codecs,omitempty"`
	Message            string         `json:"message,omitempty"`
	Code               ErrorCode      `json:"code,omitempty"`
	Cursor             string         `json:"cursor,omitempty"`
	FileID             string         `json:"file_id,omitempty"`
	FileName           string         `json:"file_name,omitempty"`
	FilePath           string         `json:"file_path,omitempty"`
	FileDone           bool           `json:"file_done,omitempty"`
	Sent               int64          `json:"sent,omitempty"`
	Total              int64          `json:"total,omitempty"`
	Permissions        *Permissions   `json:"permissions,omitempty"`
	Action             string         `json:"action,omitempty"`
	SystemActions      []string       `json:"system_actions,omitempty"`
	ScreenOffSupported bool           `json:"screen_off_supported,omitempty"`
	ScreenOffActive    bool           `json:"screen_off_active,omitempty"`
}
