package uibridge

// AgentCLISettingsItem represents one built-in or custom Agent CLI on this host.
type AgentCLISettingsItem struct {
	ID                   string
	Name                 string
	Kind                 string
	BinaryPath           string
	ConfiguredBinaryPath string
	DefaultModel         string
	ExtraArgs            string
	Version              string
	Detected             bool
	Enabled              bool
	Custom               bool
	SupportsStream       bool
	SupportsPty          bool
	Mode                 string
	StatusReason         string
}

// AgentDiscoveredWorkspaceOption represents a native workspace discovered on the host
// (used in both Host Settings and Remote Session Workspace Picker).
type AgentDiscoveredWorkspaceOption struct {
	Path         string
	AgentIDs     []string
	Allowed      bool
	SessionCount int
	LastUsedAt   int64
}

// AgentCLISettingsState holds the host-side Remote Agent CLI policy & discovery UI snapshot.
type AgentCLISettingsState struct {
	Enabled              bool
	AllowExternalGuest   bool
	Detecting            bool
	Agents               []AgentCLISettingsItem
	AllowedRoots         []string
	DiscoveredWorkspaces []AgentDiscoveredWorkspaceOption
	DraftRootPath        string
	AddFormOpen          bool
	DraftName            string
	DraftBinary          string
	DraftMode            int // 0=pty_only, 1=prompt_flag
	DraftPromptArgs      string
	DraftPtyArgs         string
	EditingAgentID       string
	EditCustom           bool
	EditName             string
	EditBinaryPath       string
	EditDefaultModel     string
	EditCustomMode       int // 0=pty_only, 1=prompt_flag
	EditPromptArgs       string
	EditPtyArgs          string
	EditExtraArgs        string
	Status               string
	Error                string
}

// AgentCLISettingsActions exposes callbacks for the host Remote Agent CLI settings card.
type AgentCLISettingsActions struct {
	SetEnabled            func(bool)
	SetAllowExternalGuest func(bool)
	Redetect              func()
	ToggleAgent           func(id string, on bool)
	RemoveCustomAgent     func(id string)
	StartEditAgent        func(id string)
	CancelEditAgent       func()
	SetEditName           func(string)
	SetEditBinaryPath     func(string)
	PickEditBinaryPath    func()
	SetEditDefaultModel   func(string)
	SetEditCustomMode     func(int)
	SetEditPromptArgs     func(string)
	SetEditPtyArgs        func(string)
	SetEditExtraArgs      func(string)
	SaveAgentConfig       func()
	SetAddFormOpen        func(bool)
	SetDraftName          func(string)
	SetDraftBinary        func(string)
	PickDraftBinary       func()
	SetDraftMode          func(int)
	SetDraftPromptArgs    func(string)
	SetDraftPtyArgs       func(string)
	AddCustomAgent        func()
	PickAllowedDir        func()
	SetDraftRootPath      func(string)
	AddDraftRootPath      func()
	AddAllowedDirPath     func(path string)
	RemoveAllowedDir      func(path string)
}

func (a AgentCLISettingsActions) safe() AgentCLISettingsActions {
	out := a
	if out.SetEnabled == nil {
		out.SetEnabled = func(bool) {}
	}
	if out.SetAllowExternalGuest == nil {
		out.SetAllowExternalGuest = func(bool) {}
	}
	if out.Redetect == nil {
		out.Redetect = func() {}
	}
	if out.ToggleAgent == nil {
		out.ToggleAgent = func(string, bool) {}
	}
	if out.RemoveCustomAgent == nil {
		out.RemoveCustomAgent = func(string) {}
	}
	if out.StartEditAgent == nil {
		out.StartEditAgent = func(string) {}
	}
	if out.CancelEditAgent == nil {
		out.CancelEditAgent = func() {}
	}
	if out.SetEditName == nil {
		out.SetEditName = func(string) {}
	}
	if out.SetEditBinaryPath == nil {
		out.SetEditBinaryPath = func(string) {}
	}
	if out.PickEditBinaryPath == nil {
		out.PickEditBinaryPath = func() {}
	}
	if out.SetEditDefaultModel == nil {
		out.SetEditDefaultModel = func(string) {}
	}
	if out.SetEditCustomMode == nil {
		out.SetEditCustomMode = func(int) {}
	}
	if out.SetEditPromptArgs == nil {
		out.SetEditPromptArgs = func(string) {}
	}
	if out.SetEditPtyArgs == nil {
		out.SetEditPtyArgs = func(string) {}
	}
	if out.SetEditExtraArgs == nil {
		out.SetEditExtraArgs = func(string) {}
	}
	if out.SaveAgentConfig == nil {
		out.SaveAgentConfig = func() {}
	}
	if out.SetAddFormOpen == nil {
		out.SetAddFormOpen = func(bool) {}
	}
	if out.SetDraftName == nil {
		out.SetDraftName = func(string) {}
	}
	if out.SetDraftBinary == nil {
		out.SetDraftBinary = func(string) {}
	}
	if out.PickDraftBinary == nil {
		out.PickDraftBinary = func() {}
	}
	if out.SetDraftMode == nil {
		out.SetDraftMode = func(int) {}
	}
	if out.SetDraftPromptArgs == nil {
		out.SetDraftPromptArgs = func(string) {}
	}
	if out.SetDraftPtyArgs == nil {
		out.SetDraftPtyArgs = func(string) {}
	}
	if out.AddCustomAgent == nil {
		out.AddCustomAgent = func() {}
	}
	if out.PickAllowedDir == nil {
		out.PickAllowedDir = func() {}
	}
	if out.SetDraftRootPath == nil {
		out.SetDraftRootPath = func(string) {}
	}
	if out.AddDraftRootPath == nil {
		out.AddDraftRootPath = func() {}
	}
	if out.AddAllowedDirPath == nil {
		out.AddAllowedDirPath = func(string) {}
	}
	if out.RemoveAllowedDir == nil {
		out.RemoveAllowedDir = func(string) {}
	}
	return out
}
