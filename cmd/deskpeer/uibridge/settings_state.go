package uibridge

type ShortcutRowState struct {
	ID          string
	Label       string
	Description string
	BindingText string
	Recording   bool
	Custom      bool
}

type MacPermissionItem struct {
	Key     string
	Title   string
	Detail  string
	Granted bool
}

type SettingsState struct {
	Category         int // 0=Appearance, 1=Media, 2=Shortcuts, 3=Network, 4=Security
	ShowMacPermsPage bool
	IsDarwin         bool
	IsWindows        bool
	Fingerprint      string

	// Video & channels
	CodecIdx          int // 0=AUTO, 1=VP8, 2=VP9, 3=AV1
	CodecLabel        string
	BitrateMbps       int
	MinBitrateMbps    int
	MaxBitrateMbps    int
	MidBitrateMbps    int
	LinkSpeedLabel    string
	AllowClipboard    bool
	AllowFileTransfer bool
	AllowAudio        bool
	AllowInput        bool

	// Shortcuts
	ShortcutsEnabled    bool
	CrossOSMappingMode  int
	RecordingShortcutID string
	ShortcutError       string
	Shortcuts           []ShortcutRowState

	// Network & Window
	ServerURLInput string
	DefaultTurn    bool
	CloseBehavior  int // 0=Ask/Tray, 1=Minimize to tray, 2=Quit
	ReleaseChannel string

	// Security & Host
	UnattendedEnabled       bool
	UnattendedAllowExternal bool
	UnattendedPINInput      string
	ShowUnattendedPIN       bool
	AutoLockOnDisconnect    bool
	PrivacyCurtainSupported bool
	PrivacyCurtainDefault   bool
	AutostartEnabled        bool
	AutostartStatusText     string
	WinServiceInstalled     bool
	WinServiceRunning       bool
	WinServiceBusy          bool
	UnlockCredConfigured    bool
	UnlockPasswordInput     string
	ShowUnlockPassword      bool
	UnlockCredError         string
	SettingsStatus          string
	SettingsError           string

	// macOS permissions
	MacPermsBusy   bool
	MacPermsError  string
	MacLaunchHost  string
	MacPermissions []MacPermissionItem
}

type SettingsActions struct {
	SelectCategory            func(int)
	SetShowMacPermsPage       func(bool)
	SetCodecIdx               func(int)
	ChangeBitrate             func(int)
	CommitBitrate             func(int)
	RefreshLinkSpeed          func()
	SetDefaultChannel         func(key string, on bool)
	SetShortcutsEnabled       func(bool)
	SetCrossOSMapping         func(int)
	StartRecordShortcut       func(id string)
	CancelRecordShortcut      func()
	ResetShortcut             func(id string)
	ResetAllShortcuts         func()
	SetServerURLInput         func(string)
	ApplyServerURL            func()
	ResetDefaultServerURL     func()
	SetDefaultTurn            func(bool)
	SetCloseBehavior          func(int)
	SetUnattendedPINInput     func(string)
	SetShowUnattendedPIN      func(bool)
	SaveUnattendedPIN         func()
	DisableUnattended         func()
	SetUnattendedExternal     func(bool)
	SetAutoLockOnDisconnect   func(bool)
	SetPrivacyCurtainDefault  func(bool)
	ToggleAutostart           func(bool)
	InstallWinService         func()
	UninstallWinService       func()
	SetUnlockPasswordInput    func(string)
	SetShowUnlockPassword     func(bool)
	SaveUnlockCredential      func()
	ClearUnlockCredential     func()
	CopyFingerprint           func()
	RefreshMacPermissions     func()
	OpenMacPermissionSettings func(key string)
}

func (a SettingsActions) safe() SettingsActions {
	out := a
	if out.SelectCategory == nil {
		out.SelectCategory = func(int) {}
	}
	if out.SetShowMacPermsPage == nil {
		out.SetShowMacPermsPage = func(bool) {}
	}
	if out.SetCodecIdx == nil {
		out.SetCodecIdx = func(int) {}
	}
	if out.ChangeBitrate == nil {
		out.ChangeBitrate = func(int) {}
	}
	if out.CommitBitrate == nil {
		out.CommitBitrate = func(int) {}
	}
	if out.RefreshLinkSpeed == nil {
		out.RefreshLinkSpeed = func() {}
	}
	if out.SetDefaultChannel == nil {
		out.SetDefaultChannel = func(string, bool) {}
	}
	if out.SetShortcutsEnabled == nil {
		out.SetShortcutsEnabled = func(bool) {}
	}
	if out.SetCrossOSMapping == nil {
		out.SetCrossOSMapping = func(int) {}
	}
	if out.StartRecordShortcut == nil {
		out.StartRecordShortcut = func(string) {}
	}
	if out.CancelRecordShortcut == nil {
		out.CancelRecordShortcut = func() {}
	}
	if out.ResetShortcut == nil {
		out.ResetShortcut = func(string) {}
	}
	if out.ResetAllShortcuts == nil {
		out.ResetAllShortcuts = func() {}
	}
	if out.SetServerURLInput == nil {
		out.SetServerURLInput = func(string) {}
	}
	if out.ApplyServerURL == nil {
		out.ApplyServerURL = func() {}
	}
	if out.ResetDefaultServerURL == nil {
		out.ResetDefaultServerURL = func() {}
	}
	if out.SetDefaultTurn == nil {
		out.SetDefaultTurn = func(bool) {}
	}
	if out.SetCloseBehavior == nil {
		out.SetCloseBehavior = func(int) {}
	}
	if out.SetUnattendedPINInput == nil {
		out.SetUnattendedPINInput = func(string) {}
	}
	if out.SetShowUnattendedPIN == nil {
		out.SetShowUnattendedPIN = func(bool) {}
	}
	if out.SaveUnattendedPIN == nil {
		out.SaveUnattendedPIN = func() {}
	}
	if out.DisableUnattended == nil {
		out.DisableUnattended = func() {}
	}
	if out.SetUnattendedExternal == nil {
		out.SetUnattendedExternal = func(bool) {}
	}
	if out.SetAutoLockOnDisconnect == nil {
		out.SetAutoLockOnDisconnect = func(bool) {}
	}
	if out.SetPrivacyCurtainDefault == nil {
		out.SetPrivacyCurtainDefault = func(bool) {}
	}
	if out.ToggleAutostart == nil {
		out.ToggleAutostart = func(bool) {}
	}
	if out.InstallWinService == nil {
		out.InstallWinService = func() {}
	}
	if out.UninstallWinService == nil {
		out.UninstallWinService = func() {}
	}
	if out.SetUnlockPasswordInput == nil {
		out.SetUnlockPasswordInput = func(string) {}
	}
	if out.SetShowUnlockPassword == nil {
		out.SetShowUnlockPassword = func(bool) {}
	}
	if out.SaveUnlockCredential == nil {
		out.SaveUnlockCredential = func() {}
	}
	if out.ClearUnlockCredential == nil {
		out.ClearUnlockCredential = func() {}
	}
	if out.CopyFingerprint == nil {
		out.CopyFingerprint = func() {}
	}
	if out.RefreshMacPermissions == nil {
		out.RefreshMacPermissions = func() {}
	}
	if out.OpenMacPermissionSettings == nil {
		out.OpenMacPermissionSettings = func(string) {}
	}
	return out
}

type HostPermissionToggle struct {
	Key     string
	Label   string
	Enabled bool
	Locked  bool
}

type HostState struct {
	Active              bool
	ControllerName      string
	ControllerOS        string
	ControllerEmail     string
	SessionID           string
	ElapsedLabel        string
	TransportLabel      string
	RTTMs               float64
	Paused              bool
	Disconnecting       bool
	DisconnectLabel     string
	ShieldExpanded      bool
	PrivacyCurtain      bool
	PrivacySupported    bool
	LocalInputPriority  bool
	ApprovalOpen        bool
	ApprovalSubmitting  bool
	ApprovalError       string
	ApprovalExpiresSec  int
	ApprovalTrustDevice bool
	ApprovalPerms       []HostPermissionToggle
}

type HostActions struct {
	TogglePause         func()
	SendFile            func()
	ToggleShieldExpand  func()
	TogglePrivacy       func(bool)
	ToggleLocalPriority func(bool)
	Disconnect          func()
	ToggleApprovalPerm  func(key string, on bool)
	SetApprovalTrust    func(bool)
	ApproveFull         func()
	ApproveViewOnly     func()
	RejectApproval      func()
}

func (a HostActions) safe() HostActions {
	out := a
	if out.TogglePause == nil {
		out.TogglePause = func() {}
	}
	if out.SendFile == nil {
		out.SendFile = func() {}
	}
	if out.ToggleShieldExpand == nil {
		out.ToggleShieldExpand = func() {}
	}
	if out.TogglePrivacy == nil {
		out.TogglePrivacy = func(bool) {}
	}
	if out.ToggleLocalPriority == nil {
		out.ToggleLocalPriority = func(bool) {}
	}
	if out.Disconnect == nil {
		out.Disconnect = func() {}
	}
	if out.ToggleApprovalPerm == nil {
		out.ToggleApprovalPerm = func(string, bool) {}
	}
	if out.SetApprovalTrust == nil {
		out.SetApprovalTrust = func(bool) {}
	}
	if out.ApproveFull == nil {
		out.ApproveFull = func() {}
	}
	if out.ApproveViewOnly == nil {
		out.ApproveViewOnly = func() {}
	}
	if out.RejectApproval == nil {
		out.RejectApproval = func() {}
	}
	return out
}

type UpdatePhase uint8

const (
	UpdatePhaseUpToDate UpdatePhase = iota
	UpdatePhaseChecking
	UpdatePhaseAvailable
	UpdatePhaseDownloading
	UpdatePhaseReady
	UpdatePhaseError
	UpdatePhaseDisabled
)

type UpdateState struct {
	Open             bool
	HasUpdate        bool
	Phase            UpdatePhase
	CurrentVersion   string
	AvailableVersion string
	ReleaseNotes     string
	Progress         float64
	ProgressDetail   string
	ErrorText        string
	DisabledReason   string
	Channel          string
}

type UpdateActions struct {
	Open      func()
	Close     func()
	CheckNow  func()
	Download  func()
	Install   func()
	OpenURL   func()
	SetChannel func(string)
}

func (a UpdateActions) safe() UpdateActions {
	out := a
	if out.Open == nil {
		out.Open = func() {}
	}
	if out.Close == nil {
		out.Close = func() {}
	}
	if out.CheckNow == nil {
		out.CheckNow = func() {}
	}
	if out.Download == nil {
		out.Download = func() {}
	}
	if out.Install == nil {
		out.Install = func() {}
	}
	if out.OpenURL == nil {
		out.OpenURL = func() {}
	}
	if out.SetChannel == nil {
		out.SetChannel = func(string) {}
	}
	return out
}

type MacInstallState struct {
	Open   bool
	Busy   bool
	Detail string
	Error  string
}

type MacInstallActions struct {
	Close   func()
	Install func()
}

func (a MacInstallActions) safe() MacInstallActions {
	out := a
	if out.Close == nil {
		out.Close = func() {}
	}
	if out.Install == nil {
		out.Install = func() {}
	}
	return out
}
