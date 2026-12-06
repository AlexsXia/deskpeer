package uibridge

type CustomTURNNodeItem struct {
	Host        string
	Label       string
	URLsText    string
	MaxMbps     int
	AuthType    string // "secret" | "static"
	HasSecret   bool
	Username    string
	HasPassword bool
}

type CustomICEState struct {
	SignedIn      bool
	Mode          int // 0=off, 1=custom_only, 2=merge
	SavedMode     int // last loaded/saved server mode
	STUNInput     string
	Nodes         []CustomTURNNodeItem
	DraftHost     string
	DraftLabel    string
	DraftMaxMbps  string
	DraftAuthType int // 0=secret, 1=static
	DraftSecret   string
	DraftUsername string
	DraftPassword string
	EditingHost   string
	Saving        bool
	Error         string
	Status        string
}

type CustomICEActions struct {
	SetMode          func(int)
	SetSTUNInput     func(string)
	SetDraftHost     func(string)
	SetDraftLabel    func(string)
	SetDraftMaxMbps  func(string)
	SetDraftAuthType func(int)
	SetDraftSecret   func(string)
	SetDraftUsername func(string)
	SetDraftPassword func(string)
	AddOrUpdateNode  func()
	EditNode         func(host string)
	RemoveNode       func(host string)
	SaveAndProbe     func()
	Reset            func()
}

func (a CustomICEActions) safe() CustomICEActions {
	out := a
	if out.SetMode == nil {
		out.SetMode = func(int) {}
	}
	if out.SetSTUNInput == nil {
		out.SetSTUNInput = func(string) {}
	}
	if out.SetDraftHost == nil {
		out.SetDraftHost = func(string) {}
	}
	if out.SetDraftLabel == nil {
		out.SetDraftLabel = func(string) {}
	}
	if out.SetDraftMaxMbps == nil {
		out.SetDraftMaxMbps = func(string) {}
	}
	if out.SetDraftAuthType == nil {
		out.SetDraftAuthType = func(int) {}
	}
	if out.SetDraftSecret == nil {
		out.SetDraftSecret = func(string) {}
	}
	if out.SetDraftUsername == nil {
		out.SetDraftUsername = func(string) {}
	}
	if out.SetDraftPassword == nil {
		out.SetDraftPassword = func(string) {}
	}
	if out.AddOrUpdateNode == nil {
		out.AddOrUpdateNode = func() {}
	}
	if out.EditNode == nil {
		out.EditNode = func(string) {}
	}
	if out.RemoveNode == nil {
		out.RemoveNode = func(string) {}
	}
	if out.SaveAndProbe == nil {
		out.SaveAndProbe = func() {}
	}
	if out.Reset == nil {
		out.Reset = func() {}
	}
	return out
}
