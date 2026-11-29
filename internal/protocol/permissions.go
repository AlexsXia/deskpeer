package protocol

// Permissions is the set of capabilities a host grants to one remote session.
// Screen access is always required for a remote control session.
type Permissions struct {
	Screen         bool `json:"screen"`
	Mouse          bool `json:"mouse"`
	Keyboard       bool `json:"keyboard"`
	Clipboard      bool `json:"clipboard"`
	ClipboardFiles bool `json:"clipboard_files"`
	Files          bool `json:"files"`
	AudioSystem    bool `json:"audio_system"`
	AudioMic       bool `json:"audio_mic"`
}

func AllPermissions() Permissions {
	return Permissions{
		Screen:         true,
		Mouse:          true,
		Keyboard:       true,
		Clipboard:      true,
		ClipboardFiles: true,
		Files:          true,
		AudioSystem:    true,
		AudioMic:       true,
	}
}

func DefaultAttendedPermissions() Permissions {
	return Permissions{
		Screen:         true,
		Mouse:          true,
		Keyboard:       true,
		Clipboard:      true,
		ClipboardFiles: true,
		Files:          true,
		AudioSystem:    true,
	}
}

func (p Permissions) IsZero() bool {
	return p == Permissions{}
}

func (p Permissions) Normalized() Permissions {
	p.Screen = true
	return p
}

func (p Permissions) OrAllWhenEmpty() Permissions {
	if p.IsZero() {
		return AllPermissions()
	}
	return p.Normalized()
}
