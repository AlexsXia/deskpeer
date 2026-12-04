//go:build darwin && cgo

package input

import (
	"reflect"
	"testing"
)

func TestDarwinCoreDockSpecAndSymbol(t *testing.T) {
	if !hasDarwinCoreDockSend() {
		t.Fatal("expected CoreDockSendNotification symbol to resolve from ApplicationServices on macOS")
	}

	notif, args, ok := darwinDockSpecForSystemAction(ActionShowAllWindows)
	if !ok || notif != darwinDockNotifyMissionControl || len(args) != 0 {
		t.Fatalf("show_all_windows spec = (%q, %#v, %v)", notif, args, ok)
	}

	notif, args, ok = darwinDockSpecForSystemAction(ActionShowDesktop)
	if !ok || notif != darwinDockNotifyShowDesktop || !reflect.DeepEqual(args, []string{"1"}) {
		t.Fatalf("show_desktop spec = (%q, %#v, %v)", notif, args, ok)
	}

	if _, _, ok := darwinDockSpecForSystemAction("unknown"); ok {
		t.Fatal("expected unknown system action to return ok=false")
	}
}
