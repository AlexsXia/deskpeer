package input

import (
	"errors"
	"reflect"
	"testing"
)

func TestSystemActionKeySequenceByPlatform(t *testing.T) {
	cases := []struct {
		name     string
		platform string
		action   string
		want     []Event
	}{
		{
			name:     "windows show all windows",
			platform: "windows",
			action:   ActionShowAllWindows,
			want: []Event{
				{Type: "key", Action: "down", Key: "win"},
				{Type: "key", Action: "down", Key: "tab"},
				{Type: "key", Action: "up", Key: "tab"},
				{Type: "key", Action: "up", Key: "win"},
			},
		},
		{
			name:     "windows show desktop",
			platform: "windows",
			action:   ActionShowDesktop,
			want: []Event{
				{Type: "key", Action: "down", Key: "win"},
				{Type: "key", Action: "down", Key: "d"},
				{Type: "key", Action: "up", Key: "d"},
				{Type: "key", Action: "up", Key: "win"},
			},
		},
		{
			name:     "macos show all windows",
			platform: "darwin",
			action:   ActionShowAllWindows,
			want: []Event{
				{Type: "key", Action: "down", Key: "ctrl"},
				{Type: "key", Action: "down", Key: "up"},
				{Type: "key", Action: "up", Key: "up"},
				{Type: "key", Action: "up", Key: "ctrl"},
			},
		},
		{
			name:     "macos alias show desktop",
			platform: "macos",
			action:   ActionShowDesktop,
			want: []Event{
				{Type: "key", Action: "down", Key: "f11"},
				{Type: "key", Action: "up", Key: "f11"},
			},
		},
		{
			name:     "linux show all windows",
			platform: "linux",
			action:   ActionShowAllWindows,
			want: []Event{
				{Type: "key", Action: "down", Key: "win"},
				{Type: "key", Action: "up", Key: "win"},
			},
		},
		{
			name:     "linux show desktop",
			platform: "linux",
			action:   ActionShowDesktop,
			want: []Event{
				{Type: "key", Action: "down", Key: "win"},
				{Type: "key", Action: "down", Key: "d"},
				{Type: "key", Action: "up", Key: "d"},
				{Type: "key", Action: "up", Key: "win"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SystemActionKeySequence(tc.platform, tc.action)
			if !ok {
				t.Fatalf("SystemActionKeySequence(%q, %q) returned ok=false", tc.platform, tc.action)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SystemActionKeySequence(%q, %q) = %#v, want %#v", tc.platform, tc.action, got, tc.want)
			}
			for _, ev := range got {
				if err := Validate(ev); err != nil {
					t.Fatalf("generated event %#v failed Validate: %v", ev, err)
				}
			}
		})
	}

	if _, ok := SystemActionKeySequence("windows", "unknown"); ok {
		t.Fatal("expected unknown system action to return ok=false")
	}
}

type fakeSystemActionInjector struct {
	actions []string
	err     error
}

func (f *fakeSystemActionInjector) Inject(Event) error { return nil }

func (f *fakeSystemActionInjector) PerformSystemAction(action string) error {
	f.actions = append(f.actions, action)
	return f.err
}

type plainInjector struct{}

func (plainInjector) Inject(Event) error { return nil }

func TestPerformSystemActionDispatch(t *testing.T) {
	if err := PerformSystemAction(nil, ActionShowDesktop); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("PerformSystemAction(nil) = %v, want ErrUnsupported", err)
	}
	if err := PerformSystemAction(plainInjector{}, ActionShowDesktop); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("PerformSystemAction(plainInjector) = %v, want ErrUnsupported", err)
	}
	fake := &fakeSystemActionInjector{}
	if err := PerformSystemAction(fake, ActionShowAllWindows); err != nil {
		t.Fatalf("PerformSystemAction(fake) error = %v", err)
	}
	if !reflect.DeepEqual(fake.actions, []string{ActionShowAllWindows}) {
		t.Fatalf("recorded actions = %#v, want [%q]", fake.actions, ActionShowAllWindows)
	}
}
