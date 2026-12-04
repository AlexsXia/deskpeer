package input

import (
	"fmt"
	"strings"
)

const (
	ActionShowAllWindows = "show_all_windows"
	ActionShowDesktop    = "show_desktop"
)

// SystemActionPerformer executes high-level OS desktop actions (such as
// showing all open windows or revealing the desktop) directly on the host.
type SystemActionPerformer interface {
	PerformSystemAction(action string) error
}

// PerformSystemAction invokes action on injector if it supports system actions.
func PerformSystemAction(injector Injector, action string) error {
	if injector == nil {
		return ErrUnsupported
	}
	performer, ok := injector.(SystemActionPerformer)
	if !ok {
		return ErrUnsupported
	}
	return performer.PerformSystemAction(action)
}

// SystemActionKeySequence returns the ordered key down/up input events that
// trigger action on the given target platform. Used both by key-based host
// backends (Windows/Linux) and by controllers falling back when connected to
// older agents that do not advertise ControlSystemAction.
func SystemActionKeySequence(platform, action string) ([]Event, bool) {
	normPlatform := strings.ToLower(strings.TrimSpace(platform))
	normAction := strings.ToLower(strings.TrimSpace(action))

	var mods []string
	var key string

	switch normAction {
	case ActionShowAllWindows:
		switch normPlatform {
		case "darwin", "macos":
			mods = []string{"ctrl"}
			key = "up"
		case "linux":
			key = "win"
		default:
			mods = []string{"win"}
			key = "tab"
		}
	case ActionShowDesktop:
		switch normPlatform {
		case "darwin", "macos":
			key = "f11"
		case "linux":
			mods = []string{"win"}
			key = "d"
		default:
			mods = []string{"win"}
			key = "d"
		}
	default:
		return nil, false
	}

	events := make([]Event, 0, len(mods)*2+2)
	for _, mod := range mods {
		events = append(events, Event{Type: "key", Action: "down", Key: mod})
	}
	events = append(events,
		Event{Type: "key", Action: "down", Key: key},
		Event{Type: "key", Action: "up", Key: key},
	)
	for i := len(mods) - 1; i >= 0; i-- {
		events = append(events, Event{Type: "key", Action: "up", Key: mods[i]})
	}
	return events, true
}

func injectSystemActionSequence(inject func(Event) error, platform, action string) error {
	seq, ok := SystemActionKeySequence(platform, action)
	if !ok {
		return fmt.Errorf("unsupported system action %q", action)
	}
	for _, ev := range seq {
		if err := inject(ev); err != nil {
			return err
		}
	}
	return nil
}
