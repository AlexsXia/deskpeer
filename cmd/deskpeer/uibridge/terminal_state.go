package uibridge

type TerminalSessionState struct {
	Active    bool
	Ready     bool
	Shell     string
	Title     string
	Lines     []string
	Draft     string
	Exited    bool
	ExitCode  int
	ErrorText string
}

type TerminalActions struct {
	ChangeDraft func(string)
	SubmitDraft func()
	SendKey     func(string)
	Paste       func()
	Clear       func()
	Restart     func()
}

func (a TerminalActions) Safe() TerminalActions {
	out := a
	if out.ChangeDraft == nil {
		out.ChangeDraft = func(string) {}
	}
	if out.SubmitDraft == nil {
		out.SubmitDraft = func() {}
	}
	if out.SendKey == nil {
		out.SendKey = func(string) {}
	}
	if out.Paste == nil {
		out.Paste = func() {}
	}
	if out.Clear == nil {
		out.Clear = func() {}
	}
	if out.Restart == nil {
		out.Restart = func() {}
	}
	return out
}
