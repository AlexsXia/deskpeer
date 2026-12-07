package uibridge

import (
	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/terminal"
)

// ShellOption describes one host-installed shell selectable in Settings or a Remote Shell session.
type ShellOption struct {
	ID        string
	Name      string
	Path      string
	IsDefault bool
}

type TerminalSessionState struct {
	Active          bool
	IsShellSession  bool
	Ready           bool
	Shell           string
	ShellID         string
	DefaultShell    string
	Shells          []ShellOption
	CanManageShells bool
	Title           string
	Lines           []string
	StyledLines     []terminal.StyledLine
	Selection       TerminalSelection
	CurRow          int
	CurCol          int
	Draft           string
	Exited          bool
	ExitCode        int
	ErrorText       string
	StatusBanner    string
	Handle          *ui.Handle
	FocusRequested  bool
	Scroll          *ui.ScrollState
	ScrollFollow    bool
}

type TerminalActions struct {
	ChangeDraft    func(string)
	SubmitDraft    func()
	SendKey        func(string)
	SendInputEvent func(ui.InputEvent) bool
	HandlePointer  func(ev ui.InputEvent, padX, padY, fontSize, lineHeight float32) bool
	Resize         func(cols, rows int)
	Paste          func()
	CopyOutput     func()
	SelectAll      func()
	Clear          func()
	Restart        func()
	SwitchShell    func(id string)
	SetDefault     func(id string)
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
	if out.SendInputEvent == nil {
		out.SendInputEvent = func(ui.InputEvent) bool { return false }
	}
	if out.HandlePointer == nil {
		out.HandlePointer = func(ui.InputEvent, float32, float32, float32, float32) bool { return false }
	}
	if out.Resize == nil {
		out.Resize = func(int, int) {}
	}
	if out.Paste == nil {
		out.Paste = func() {}
	}
	if out.CopyOutput == nil {
		out.CopyOutput = func() {}
	}
	if out.SelectAll == nil {
		out.SelectAll = func() {}
	}
	if out.Clear == nil {
		out.Clear = func() {}
	}
	if out.Restart == nil {
		out.Restart = func() {}
	}
	if out.SwitchShell == nil {
		out.SwitchShell = func(string) {}
	}
	if out.SetDefault == nil {
		out.SetDefault = func(string) {}
	}
	return out
}
