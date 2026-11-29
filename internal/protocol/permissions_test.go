package protocol

import "testing"

func TestPermissionsDefaultsAndNormalization(t *testing.T) {
	attended := DefaultAttendedPermissions()
	if !attended.Screen || !attended.Mouse || !attended.Keyboard || !attended.Clipboard || !attended.ClipboardFiles || !attended.Files || !attended.AudioSystem || attended.AudioMic {
		t.Fatalf("unexpected attended defaults: %#v", attended)
	}

	viewOnly := Permissions{Mouse: false, Keyboard: false}.Normalized()
	if !viewOnly.Screen || viewOnly.Mouse || viewOnly.Keyboard {
		t.Fatalf("unexpected normalized permissions: %#v", viewOnly)
	}

	if got := (Permissions{}).OrAllWhenEmpty(); got != AllPermissions() {
		t.Fatalf("empty permissions = %#v, want all", got)
	}
}
